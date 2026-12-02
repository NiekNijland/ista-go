package ista

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/NiekNijland/ista-go/data"
	"github.com/NiekNijland/ista-go/parser"
)

const (
	baseURL                = "https://mijn.ista.nl"
	userValuesURL          = baseURL + "/api/Values/UserValues"
	consumptionAveragesURL = baseURL + "/api/Values/ConsumptionAverages"
	consumptionValuesURL   = baseURL + "/api/Values/ConsumptionValues"
	monthValuesURL         = baseURL + "/api/Consumption/MonthValues"
	refreshURL             = baseURL + "/api/Authorization/RefreshToken"
	profileURL             = baseURL + "/profile"
	settingsURL            = baseURL + "/Settings"
	portalHost             = "mijn.ista.nl"

	refreshInterval         = 10 * time.Minute
	monthValuesInitialDelay = 2 * time.Second
	monthValuesMaxDelay     = 15 * time.Second
	isoDateLayout           = "2006-01-02"
	stepAPI                 = "API"
)

// Ista is the set of operations of an Ista client. It is implemented by *Client and by
// istatest.FakeClient, so application code can depend on this interface and swap in the fake.
type Ista interface {
	// GetUserValues returns the customers (dwellings), billing services, billing periods, the
	// current and comparison period with all meters, temperatures and the user key.
	GetUserValues(ctx context.Context) (data.UserValuesResult, error)

	// GetConsumptionAverages returns the normalised building average ("gebouw gemiddelde") per
	// billing service. language is the portal language code, "nl" by default in the portal.
	GetConsumptionAverages(
		ctx context.Context, cuid string, start, end time.Time, language string,
	) (data.ConsumptionAverageResult, error)

	// GetMonthlyConsumption returns the month-by-month history with per-room device readings
	// and the building average. It polls while the server answers HTTP 425.
	GetMonthlyConsumption(ctx context.Context, cuid string) (data.MonthlyConsumptionResult, error)

	// GetConsumptionValues returns the consumption of one billing period; use the values of
	// ConsumptionPeriod.BillingPeriods for year, start and end.
	GetConsumptionValues(
		ctx context.Context, cuid string, year int64, start, end string,
	) (data.ConsumptionValuesResult, error)

	// GetProfile reads the account profile (name, username, e-mail, phone). It is read-only;
	// the password is never returned.
	GetProfile(ctx context.Context) (data.Profile, error)

	// GetSettings reads the server-side settings (display language and the available
	// languages). It is read-only.
	GetSettings(ctx context.Context) (data.Settings, error)

	// RefreshSession extends the session, as the portal does every ten minutes. The client
	// also does this on its own.
	RefreshSession(ctx context.Context) error

	// Stats returns the request statistics since creation or the last ResetStats.
	Stats() Stats

	// ResetStats zeroes the statistics, which also reopens the request window.
	ResetStats()

	// ResetSession clears the session cookies held by the client and the cached session.
	ResetSession(ctx context.Context)
}

var _ Ista = (*Client)(nil)

type clientState struct {
	session       session
	hasSession    bool
	fromCache     bool
	lastRefreshAt time.Time
}

// Client is the client for the Ista portal at mijn.ista.nl. It is safe for concurrent use, but
// the session handling does not coordinate concurrent re-logins, so make calls one at a time
// when the session may expire.
//
// The login chain is unverified against the live site, see the README.
type Client struct {
	config Config
	engine *engine
	cache  cacheStore
	auth   *authenticator

	mu    sync.Mutex
	state clientState
}

// New validates the options and creates a client for the account. It returns an error matching
// ErrInvalidConfig when an option is invalid or the HTTP transport cannot be built.
func New(username, password string, opts ...Option) (*Client, error) {
	settings := options{config: DefaultConfig()}
	for _, apply := range opts {
		apply(&settings)
	}

	config := settings.config
	if err := config.Validate(); err != nil {
		return nil, err
	}

	transport := settings.transport
	if transport == nil {
		built, err := NewHTTPTransport(config.RequestTimeout, config.ProxyURL)
		if err != nil {
			return nil, err
		}

		transport = built
	}

	clock := settings.clock
	if clock == nil {
		clock = SystemClock{}
	}

	random := settings.random
	if random == nil {
		random = systemRand{}
	}

	eng := newEngine(transport, clock, random, engineSettings{
		MaxRetries:           config.MaxRetries,
		RetryDelay:           config.RetryDelay,
		DefaultHeaders:       config.DefaultHeaders,
		RequestDelay:         config.RequestDelay,
		RequestDelayJitter:   config.RequestDelayJitter,
		MaxRequestsPerWindow: config.MaxRequestsPerWindow,
	})
	store := cacheStore{cache: settings.cache, ttl: config.CacheTTL}

	return &Client{
		config: config,
		engine: eng,
		cache:  store,
		auth:   newAuthenticator(eng, store, username, password),
	}, nil
}

// Config returns the configuration of the client.
func (c *Client) Config() Config {
	return c.config
}

// String describes the client without its credentials.
func (c *Client) String() string {
	return "ista.Client{config: " + c.config.String() + "}"
}

// GoString is the same as String.
func (c *Client) GoString() string {
	return c.String()
}

func (c *Client) installSession(s session, fromCache bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.state.session = s
	c.state.hasSession = true
	c.state.fromCache = fromCache
	c.state.lastRefreshAt = s.createdAt
}

func (c *Client) clearSession() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.state.session = session{}
	c.state.hasSession = false
	c.state.fromCache = false
}

func (c *Client) sessionFromCache() bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.state.fromCache
}

func (c *Client) currentSession(ctx context.Context) (session, error) {
	c.mu.Lock()
	existing, has := c.state.session, c.state.hasSession
	c.mu.Unlock()

	if has {
		return existing, nil
	}

	restored, fromCache := c.auth.RestoreCachedSession(ctx)
	if !fromCache {
		var err error

		restored, err = c.auth.Login(ctx)
		if err != nil {
			return session{}, err
		}
	}

	c.installSession(restored, fromCache)

	return restored, nil
}

func (c *Client) freshSession(ctx context.Context) (session, error) {
	current, err := c.currentSession(ctx)
	if err != nil {
		return session{}, err
	}

	c.mu.Lock()
	lastRefreshAt := c.state.lastRefreshAt
	c.mu.Unlock()

	if c.engine.Now().Sub(lastRefreshAt) < refreshInterval {
		return current, nil
	}

	_, err = c.engine.Send(ctx, apiGetRequest(refreshURL, "RefreshToken"))

	var failure *Error

	switch {
	case err == nil:
		c.auth.RememberSession(ctx, current)
	case errors.As(err, &failure) && (failure.Kind.isA(KindHTTP) || failure.Kind == KindTransport):
	default:
		return session{}, err
	}

	c.mu.Lock()
	c.state.lastRefreshAt = c.engine.Now()
	c.mu.Unlock()

	return current, nil
}

func isUnauthorized(err error) (*Error, bool) {
	var failure *Error
	if errors.As(err, &failure) && failure.Kind == KindHTTP && failure.Status == http.StatusUnauthorized {
		return failure, true
	}

	return nil, false
}

func withSession[T any](ctx context.Context, c *Client, operation func(session) (T, error)) (T, error) {
	var zero T

	current, err := c.freshSession(ctx)
	if err != nil {
		return zero, err
	}

	result, err := operation(current)
	if _, unauthorized := isUnauthorized(err); !unauthorized {
		return result, err
	}

	c.engine.RecordRetry()
	c.clearSession()
	c.auth.ForgetCachedSession(ctx)

	relogged, err := c.auth.Login(ctx)
	if err != nil {
		return zero, err
	}

	c.installSession(relogged, false)

	result, err = operation(relogged)
	if failure, unauthorized := isUnauthorized(err); unauthorized {
		step := failure.Step
		if step == "" {
			step = stepAPI
		}

		return zero, &Error{
			Kind: KindAuthentication,
			Message: "Ista authentication failed: the " + step +
				" request was rejected with HTTP 401 right after a fresh login.",
			AuthStep: StepSession,
			Status:   http.StatusUnauthorized,
			Cause:    failure,
		}
	}

	return result, err
}

func (c *Client) getPage(ctx context.Context, step, pageURL string) (string, error) {
	response, err := c.engine.Send(ctx, pageRequest(pageURL, step, baseURL+"/Home"))
	if err != nil {
		return "", err
	}

	parsed, err := url.Parse(response.url)
	if err != nil || parsed.Hostname() != portalHost {
		return "", httpError(
			"Ista "+step+" request was sent to the login page: the session is not valid.",
			http.StatusUnauthorized, step)
	}

	return response.body, nil
}

func (c *Client) postJSON(
	ctx context.Context, s session, step, endpoint string, payload any,
) (map[string]any, error) {
	response, err := c.engine.Send(ctx, apiRequest(endpoint, step, payload, s.csrfToken))
	if err != nil {
		return nil, err
	}

	if response.status == http.StatusNoContent || strings.TrimSpace(response.body) == "" {
		return map[string]any{}, nil
	}

	decoder := json.NewDecoder(strings.NewReader(response.body))
	decoder.UseNumber()

	var decoded any
	if err := decoder.Decode(&decoded); err != nil {
		return nil, clientErrorWithCause("Failed to decode API response: "+err.Error(), err)
	}

	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, clientError("Failed to decode API response: unexpected data after the JSON value")
	}

	switch typed := decoded.(type) {
	case map[string]any:
		return typed, nil
	case []any:
		return map[string]any{}, nil
	default:
		return nil, clientError("API did not return a valid response.")
	}
}

func clientErrorWithCause(message string, cause error) *Error {
	return &Error{Kind: KindClient, Message: message, Cause: cause}
}

func hydrationError(err error) error {
	var failure *Error
	if errors.As(err, &failure) {
		return err
	}

	return clientErrorWithCause(err.Error(), err)
}

type averagesRange struct {
	Start string `json:"start"`
	End   string `json:"end"`
	Cuid  string `json:"cuid"`
}

type averagesPayload struct {
	Lang string        `json:"LANG"`
	Cuid string        `json:"Cuid"`
	Par  averagesRange `json:"PAR"`
}

type billingPeriodPayload struct {
	Year  int64  `json:"y"`
	Start string `json:"s"`
	End   string `json:"e"`
}

type valuesPayload struct {
	Cuid          string               `json:"Cuid"`
	BillingPeriod billingPeriodPayload `json:"Billingperiod"`
}

type cuidPayload struct {
	Cuid string `json:"Cuid"`
}

// GetUserValues returns the customers, billing services and periods, meters and temperatures.
func (c *Client) GetUserValues(ctx context.Context) (data.UserValuesResult, error) {
	const key = "ista:user-values"

	if cached, ok := fetchCached(ctx, c.cache, key, func(value map[string]any) (data.UserValuesResult, bool) {
		result, err := data.UserValuesResultFromValue(value)

		return result, err == nil
	}); ok {
		return cached, nil
	}

	body, err := withSession(ctx, c, func(s session) (map[string]any, error) {
		response, postErr := c.postJSON(ctx, s, "UserValues", userValuesURL, map[string]any{})
		if postErr != nil {
			return nil, postErr
		}

		customers, _ := response["Cus"].([]any)
		if len(customers) == 0 && c.sessionFromCache() {
			return nil, httpError(
				"Ista UserValues request returned no customers for a cached session.",
				http.StatusUnauthorized, "UserValues")
		}

		return response, nil
	})
	if err != nil {
		return data.UserValuesResult{}, err
	}

	result, err := data.UserValuesResultFromValue(body)
	if err != nil {
		return data.UserValuesResult{}, hydrationError(err)
	}

	c.cache.store(ctx, key, result.ToValue())

	return result, nil
}

// GetConsumptionAverages returns the normalised building average per billing service.
func (c *Client) GetConsumptionAverages(
	ctx context.Context, cuid string, start, end time.Time, language string,
) (data.ConsumptionAverageResult, error) {
	startText := start.Format(isoDateLayout)
	endText := end.Format(isoDateLayout)
	key := "ista:consumption-averages:" + cuid + ":" + startText + ":" + endText

	if cached, ok := fetchCached(ctx, c.cache, key, func(value map[string]any) (data.ConsumptionAverageResult, bool) {
		return data.ConsumptionAverageResultFromValue(value), true
	}); ok {
		return cached, nil
	}

	payload := averagesPayload{
		Lang: language,
		Cuid: cuid,
		Par:  averagesRange{Start: startText, End: endText, Cuid: cuid},
	}

	body, err := withSession(ctx, c, func(s session) (map[string]any, error) {
		return c.postJSON(ctx, s, "ConsumptionAverages", consumptionAveragesURL, payload)
	})
	if err != nil {
		return data.ConsumptionAverageResult{}, err
	}

	result := data.ConsumptionAverageResultFromValue(body)
	c.cache.store(ctx, key, result.ToValue())

	return result, nil
}

// GetMonthlyConsumption returns the month-by-month history. It polls while the server answers
// HTTP 425, 2 s doubling to 15 s, with Retry-After winning, at most MonthlyMaxAttempts times. A
// partial answer is returned when the attempts run out and is not cached; when nothing arrived
// at all the error matches ErrNotReady.
func (c *Client) GetMonthlyConsumption(ctx context.Context, cuid string) (data.MonthlyConsumptionResult, error) {
	key := "ista:monthly-consumption:" + cuid

	if cached, ok := fetchCached(ctx, c.cache, key, func(value map[string]any) (data.MonthlyConsumptionResult, bool) {
		return data.MonthlyConsumptionResultFromValue(value), true
	}); ok {
		return cached, nil
	}

	result, err := c.pollMonthValues(ctx, cuid)
	if err != nil {
		return data.MonthlyConsumptionResult{}, err
	}

	if result.IsComplete() {
		c.cache.store(ctx, key, result.ToValue())
	}

	return result, nil
}

// GetConsumptionValues returns the consumption of one billing period.
func (c *Client) GetConsumptionValues(
	ctx context.Context, cuid string, year int64, start, end string,
) (data.ConsumptionValuesResult, error) {
	key := fmt.Sprintf("ista:consumption-values:%s:%d:%s:%s", cuid, year, start, end)

	if cached, ok := fetchCached(ctx, c.cache, key, func(value map[string]any) (data.ConsumptionValuesResult, bool) {
		return data.ConsumptionValuesResultFromValue(value), true
	}); ok {
		return cached, nil
	}

	payload := valuesPayload{
		Cuid:          cuid,
		BillingPeriod: billingPeriodPayload{Year: year, Start: start, End: end},
	}

	body, err := withSession(ctx, c, func(s session) (map[string]any, error) {
		return c.postJSON(ctx, s, "ConsumptionValues", consumptionValuesURL, payload)
	})
	if err != nil {
		return data.ConsumptionValuesResult{}, err
	}

	result := data.ConsumptionValuesResultFromValue(body)
	c.cache.store(ctx, key, result.ToValue())

	return result, nil
}

type monthStep int

const (
	monthComplete monthStep = iota + 1
	monthPartial
	monthNotReady
)

func classifyMonthValues(
	body map[string]any, err error, lastAttempt, hasPartial bool,
) (monthStep, data.MonthlyConsumptionResult, time.Duration, error) {
	if err == nil {
		result := data.MonthlyConsumptionResultFromValue(body)
		if result.IsComplete() {
			return monthComplete, result, 0, nil
		}

		return monthPartial, result, 0, nil
	}

	var failure *Error
	if (hasPartial || !lastAttempt) && errors.As(err, &failure) && failure.Kind == KindNotReady {
		return monthNotReady, data.MonthlyConsumptionResult{}, failure.RetryAfter, nil
	}

	return 0, data.MonthlyConsumptionResult{}, 0, err
}

func (c *Client) pollMonthValues(ctx context.Context, cuid string) (data.MonthlyConsumptionResult, error) {
	maxAttempts := c.config.MonthlyMaxAttempts
	payload := cuidPayload{Cuid: cuid}
	delay := monthValuesInitialDelay

	var latest data.MonthlyConsumptionResult

	hasLatest := false

	for attempt := 1; attempt <= maxAttempts; attempt++ {
		body, err := withSession(ctx, c, func(s session) (map[string]any, error) {
			return c.postJSON(ctx, s, "MonthValues", monthValuesURL, payload)
		})

		step, result, retryAfter, err := classifyMonthValues(body, err, attempt == maxAttempts, hasLatest)
		if err != nil {
			return data.MonthlyConsumptionResult{}, err
		}

		switch step {
		case monthComplete:
			return result, nil
		case monthPartial:
			latest, hasLatest = result, true
			retryAfter = 0
		case monthNotReady:
		}

		if attempt < maxAttempts {
			if err := c.engine.Sleep(ctx, max(delay, min(retryAfter, monthValuesMaxDelay))); err != nil {
				return data.MonthlyConsumptionResult{}, err
			}

			delay = min(delay+delay, monthValuesMaxDelay)
		}
	}

	if hasLatest {
		return latest, nil
	}

	return data.MonthlyConsumptionResult{}, &Error{
		Kind:    KindNotReady,
		Message: "Ista MonthValues request did not deliver data within the allowed attempts.",
		Status:  http.StatusTooEarly,
		Step:    "MonthValues",
	}
}

// GetProfile reads the account profile.
func (c *Client) GetProfile(ctx context.Context) (data.Profile, error) {
	page, err := withSession(ctx, c, func(session) (string, error) {
		return c.getPage(ctx, "profile", profileURL)
	})
	if err != nil {
		return data.Profile{}, err
	}

	profile, err := parser.Profile(page)
	if err != nil {
		return data.Profile{}, hydrationError(err)
	}

	return profile, nil
}

// GetSettings reads the server-side settings.
func (c *Client) GetSettings(ctx context.Context) (data.Settings, error) {
	page, err := withSession(ctx, c, func(session) (string, error) {
		return c.getPage(ctx, "settings", settingsURL)
	})
	if err != nil {
		return data.Settings{}, err
	}

	settings, err := parser.Settings(page)
	if err != nil {
		return data.Settings{}, hydrationError(err)
	}

	return settings, nil
}

// RefreshSession extends the session, as the portal does every ten minutes.
func (c *Client) RefreshSession(ctx context.Context) error {
	current, err := c.currentSession(ctx)
	if err != nil {
		return err
	}

	if _, err := c.engine.Send(ctx, apiGetRequest(refreshURL, "RefreshToken")); err != nil {
		return err
	}

	c.mu.Lock()
	c.state.lastRefreshAt = c.engine.Now()
	c.mu.Unlock()
	c.auth.RememberSession(ctx, current)

	return nil
}

// Stats returns the request statistics since creation or the last ResetStats.
func (c *Client) Stats() Stats {
	return c.engine.Stats()
}

// ResetStats zeroes the statistics, which also reopens the request window.
func (c *Client) ResetStats() {
	c.engine.ResetStats()
}

// ResetSession clears the session cookies held by the client and the cached session.
func (c *Client) ResetSession(ctx context.Context) {
	c.engine.ResetSession()
	c.clearSession()
	c.auth.ForgetCachedSession(ctx)
}
