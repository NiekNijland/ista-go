package ista

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/NiekNijland/ista-go/internal/cookies"
	"github.com/NiekNijland/ista-go/internal/httpdate"
	"github.com/NiekNijland/ista-go/internal/sanitize"
)

const (
	maxRedirects      = 5
	maxRetryAfter     = 60 * time.Second
	maxBackoffShift   = 30
	jitterDivisor     = 4
	maxWholeSeconds   = math.MaxInt64 / int64(time.Second)
	requestLimitError = "Ista request window limit exceeded; call ResetStats() before sending more requests."
)

type engineSettings struct {
	MaxRetries           int
	RetryDelay           time.Duration
	DefaultHeaders       map[string]string
	RequestDelay         time.Duration
	RequestDelayJitter   time.Duration
	MaxRequestsPerWindow int
}

type outcomeKind int

const (
	outcomeDone outcomeKind = iota + 1
	outcomeRedirect
	outcomeRetry
)

type outcome struct {
	kind       outcomeKind
	response   engineResponse
	err        error
	next       engineRequest
	retryAfter time.Duration
}

type sanitizedError struct {
	message string
	cause   error
}

func (e *sanitizedError) Error() string {
	return e.message
}

func (e *sanitizedError) Unwrap() error {
	return e.cause
}

// engine is the shared transport logic. Every request of the client goes through it.
//
// It owns the browser headers, the inter-operation delay, retry with exponential backoff,
// Retry-After handling, manual redirects, per-host session cookies, the request window and the
// stats.
type engine struct {
	transport Transport
	clock     Clock
	random    Rand
	settings  engineSettings

	mu             sync.Mutex
	operationCount int
	stats          Stats
	jar            cookies.Jar
}

func newEngine(transport Transport, clock Clock, random Rand, settings engineSettings) *engine {
	return &engine{transport: transport, clock: clock, random: random, settings: settings}
}

// Stats returns a copy of the request statistics.
func (e *engine) Stats() Stats {
	e.mu.Lock()
	defer e.mu.Unlock()

	return e.stats
}

// ResetStats zeroes the stats, which also reopens the request window.
func (e *engine) ResetStats() {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.operationCount = 0
	e.stats = Stats{}
}

// ResetSession clears the session cookies and counts a session reset.
func (e *engine) ResetSession() {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.jar.Clear()
	e.stats.SessionResets++
}

// RecordRetry counts a retry that happened above the engine, such as the single re-login after
// an expired session.
func (e *engine) RecordRetry() {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.stats.Retries++
}

// Now returns the current time according to the clock.
func (e *engine) Now() time.Time {
	return e.clock.Now()
}

// ExportCookies returns the cookie jar as {host: {name: {value, path}}}.
func (e *engine) ExportCookies() map[string]any {
	e.mu.Lock()
	defer e.mu.Unlock()

	return e.jar.ToValue()
}

// ImportCookies replaces the cookie jar with an export; it returns false when the shape is
// invalid.
func (e *engine) ImportCookies(value any) bool {
	e.mu.Lock()
	defer e.mu.Unlock()

	return e.jar.ReplaceWith(value)
}

// Sleep sleeps through the clock and adds to the total sleep of the stats.
func (e *engine) Sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}

	if err := e.clock.Sleep(ctx, d); err != nil {
		return fmt.Errorf("ista sleep interrupted: %w", err)
	}

	e.mu.Lock()
	e.stats.TotalSleep += d
	e.mu.Unlock()

	return nil
}

// Send sends a request, following redirects (at most 5) and retrying as configured.
func (e *engine) Send(ctx context.Context, request engineRequest) (engineResponse, error) {
	if err := e.applyRequestDelay(ctx); err != nil {
		return engineResponse{}, err
	}

	e.mu.Lock()
	e.operationCount++
	e.mu.Unlock()

	attempt := 0
	redirectCount := 0

	for {
		attempt++

		if err := e.trackRequestAttempt(); err != nil {
			return engineResponse{}, err
		}

		result := e.perform(ctx, request, redirectCount, attempt)

		switch result.kind {
		case outcomeRedirect:
			request = result.next
			redirectCount++
			attempt = 0
		case outcomeRetry:
			if err := e.applyRetryDelay(ctx, attempt, result.retryAfter); err != nil {
				return engineResponse{}, err
			}
		case outcomeDone:
			return result.response, result.err
		}
	}
}

func (e *engine) perform(ctx context.Context, request engineRequest, redirectCount, attempt int) outcome {
	built, err := e.buildRequest(request)
	if err != nil {
		return outcome{kind: outcomeDone, err: err}
	}

	response, err := e.transport.Do(ctx, built)
	if err != nil {
		return e.evaluateTransportError(ctx, request, attempt, err)
	}

	e.captureCookies(request.URL, response)

	return e.evaluateResponse(request, redirectCount, attempt, response)
}

func (e *engine) captureCookies(rawURL string, response *Response) {
	now := e.clock.Now()

	e.mu.Lock()
	defer e.mu.Unlock()

	e.jar.Capture(rawURL, response.HeaderAll("Set-Cookie"), now)
}

func (e *engine) evaluateTransportError(
	ctx context.Context,
	request engineRequest,
	attempt int,
	cause error,
) outcome {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return outcome{
			kind: outcomeDone,
			err:  fmt.Errorf("ista %s request interrupted: %w", request.Step, ctxErr),
		}
	}

	if request.Retry && attempt <= e.settings.MaxRetries {
		e.RecordRetry()

		return outcome{kind: outcomeRetry}
	}

	e.mu.Lock()
	e.stats.Failures++
	e.mu.Unlock()

	message := "Ista " + request.Step + " request failed: " + sanitize.StripURLQueries(cause.Error())

	return outcome{kind: outcomeDone, err: &Error{
		Kind:    KindTransport,
		Message: message,
		Step:    request.Step,
		Cause:   &sanitizedError{message: message, cause: cause},
	}}
}

func shouldRetryStatus(status int) bool {
	return status == http.StatusForbidden || status == http.StatusTooManyRequests || status >= http.StatusInternalServerError
}

func isRedirect(status int) bool {
	switch status {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther,
		http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		return true
	default:
		return false
	}
}

func (e *engine) evaluateResponse(
	request engineRequest,
	redirectCount, attempt int,
	response *Response,
) outcome {
	status := response.Status

	if isRedirect(status) {
		return e.evaluateRedirect(request, redirectCount, response)
	}

	if request.Retry && shouldRetryStatus(status) && attempt <= e.settings.MaxRetries {
		if status == http.StatusForbidden {
			e.ResetSession()
		}

		e.RecordRetry()

		return outcome{kind: outcomeRetry, retryAfter: e.retryAfterBackoff(status, response)}
	}

	if status >= http.StatusOK && status < http.StatusMultipleChoices {
		e.mu.Lock()
		e.stats.Successes++
		e.mu.Unlock()

		return outcome{
			kind:     outcomeDone,
			response: engineResponse{status: status, body: response.Body, url: request.URL},
		}
	}

	e.mu.Lock()
	if status >= http.StatusInternalServerError {
		e.stats.Failures++
	} else {
		e.stats.ContentFailures++
	}
	e.mu.Unlock()

	return outcome{kind: outcomeDone, err: e.statusError(request, status, response)}
}

func (e *engine) evaluateRedirect(request engineRequest, redirectCount int, response *Response) outcome {
	status := response.Status
	location := strings.TrimSpace(response.Header("Location"))

	if location == "" {
		return e.redirectFailure(request, status, fmt.Sprintf(
			"Ista %s request was redirected (HTTP %d) without a Location header.", request.Step, status))
	}

	if redirectCount >= maxRedirects {
		return e.redirectFailure(request, status, fmt.Sprintf(
			"Ista %s request exceeded the redirect limit of %d.", request.Step, maxRedirects))
	}

	return outcome{kind: outcomeRedirect, next: request.redirectedTo(resolveURL(request.URL, location), status)}
}

func (e *engine) redirectFailure(request engineRequest, status int, message string) outcome {
	e.mu.Lock()
	e.stats.Failures++
	e.mu.Unlock()

	return outcome{kind: outcomeDone, err: httpError(message, status, request.Step)}
}

func resolveURL(base, ref string) string {
	baseURL, err := url.Parse(base)
	if err != nil {
		return ref
	}

	resolved, err := baseURL.Parse(ref)
	if err != nil {
		return ref
	}

	if resolved.Host != "" && resolved.Path == "" && (resolved.Scheme == schemeHTTP || resolved.Scheme == schemeHTTPS) {
		resolved.Path = "/"
	}

	return resolved.String()
}

func (e *engine) statusError(request engineRequest, status int, response *Response) *Error {
	message := fmt.Sprintf("Ista %s request failed with HTTP %d.", request.Step, status)
	retryAfter, hasRetryAfter := e.retryAfter(response)

	switch status {
	case http.StatusTooEarly:
		return newRetryAfterError(KindNotReady, message, request.Step, retryAfter, hasRetryAfter)
	case http.StatusTooManyRequests:
		return newRetryAfterError(KindRateLimit, message, request.Step, retryAfter, hasRetryAfter)
	case http.StatusGone:
		return &Error{Kind: KindGone, Message: message, Status: status, Step: request.Step}
	case http.StatusNotFound:
		return &Error{Kind: KindNotFound, Message: message, Status: status, Step: request.Step}
	default:
		return httpError(message, status, request.Step)
	}
}

func (e *engine) buildRequest(request engineRequest) (*Request, error) {
	headers := browserHeaders(request, e.settings.DefaultHeaders)

	e.mu.Lock()
	cookieHeader, hasCookies := e.jar.HeaderFor(request.URL)
	e.mu.Unlock()

	if hasCookies {
		headers = setHeader(headers, "Cookie", cookieHeader)
	}

	body := ""

	switch {
	case request.kind == kindFormSubmission:
		headers = setHeader(headers, "Content-Type", "application/x-www-form-urlencoded")
		body = encodeForm(request.form)
	case request.hasPayload:
		encoded, err := encodeJSON(request.payload)
		if err != nil {
			return nil, clientError("Failed to encode the request payload: " + err.Error())
		}

		body = encoded
	}

	return &Request{Method: request.Method, URL: request.URL, Headers: headers, Body: body}, nil
}

func encodeJSON(value any) (string, error) {
	var buffer bytes.Buffer

	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)

	if err := encoder.Encode(value); err != nil {
		return "", fmt.Errorf("encoding JSON: %w", err)
	}

	return strings.TrimRight(buffer.String(), "\n"), nil
}

func (e *engine) trackRequestAttempt() error {
	now := e.clock.Now()
	limit := e.settings.MaxRequestsPerWindow

	e.mu.Lock()
	defer e.mu.Unlock()

	e.stats.Requests++
	e.stats.LastRequestAt = now

	if limit > 0 && e.stats.Requests > limit {
		e.stats.Failures++

		return &Error{Kind: KindRequestLimit, Message: requestLimitError}
	}

	return nil
}

func (e *engine) applyRequestDelay(ctx context.Context) error {
	e.mu.Lock()
	first := e.operationCount == 0
	e.mu.Unlock()

	if first || e.settings.RequestDelay == 0 {
		return nil
	}

	jitter := time.Duration(randomInt(e.random, 0, int64(e.settings.RequestDelayJitter)))

	return e.Sleep(ctx, e.settings.RequestDelay+jitter)
}

func (e *engine) applyRetryDelay(ctx context.Context, attempt int, retryAfter time.Duration) error {
	var backoff time.Duration

	if e.settings.RetryDelay > 0 {
		shift := min(max(attempt-1, 0), maxBackoffShift)
		base := e.settings.RetryDelay
		factor := int64(1) << shift

		if int64(base) > math.MaxInt64/factor {
			base = time.Duration(math.MaxInt64)
		} else {
			base *= time.Duration(factor)
		}

		jitter := int64(base) / jitterDivisor
		backoff = max(time.Duration(int64(base)+randomInt(e.random, -jitter, jitter)), 0)
	}

	return e.Sleep(ctx, max(backoff, retryAfter))
}

func (e *engine) retryAfterBackoff(status int, response *Response) time.Duration {
	if status != http.StatusTooManyRequests && status != http.StatusServiceUnavailable {
		return 0
	}

	retryAfter, ok := e.retryAfter(response)
	if !ok {
		return 0
	}

	return min(retryAfter, maxRetryAfter)
}

func (e *engine) retryAfter(response *Response) (time.Duration, bool) {
	value := strings.TrimSpace(response.Header("Retry-After"))
	if value == "" {
		return 0, false
	}

	if isDigits(value) {
		seconds, err := strconv.ParseInt(value, 10, 64)
		if err != nil || seconds > maxWholeSeconds {
			return time.Duration(math.MaxInt64), true
		}

		return time.Duration(seconds) * time.Second, true
	}

	timestamp, ok := httpdate.Parse(value)
	if !ok {
		return 0, false
	}

	ahead := math.Ceil(time.Unix(timestamp, 0).Sub(e.clock.Now()).Seconds())
	if ahead < 0 {
		ahead = 0
	}

	if ahead > float64(maxWholeSeconds) {
		return time.Duration(math.MaxInt64), true
	}

	return time.Duration(ahead) * time.Second, true
}

func isDigits(value string) bool {
	for index := range len(value) {
		if value[index] < '0' || value[index] > '9' {
			return false
		}
	}

	return value != ""
}
