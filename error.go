package ista

import (
	"errors"
	"net/http"
	"strconv"
	"time"
)

// Kind classifies an Error.
type Kind int

// The kinds of Error. HTTP flavoured kinds carry the failing step and the HTTP status.
const (
	// KindClient is any other failure: an undecodable response, a changed HTML structure or an
	// unparsable date.
	KindClient Kind = iota + 1
	// KindAuthentication means the login flow of mijn.ista.nl failed.
	KindAuthentication
	// KindHTTP means the server answered with a non-success HTTP status.
	KindHTTP
	// KindNotFound is HTTP 404.
	KindNotFound
	// KindGone is HTTP 410.
	KindGone
	// KindRateLimit is HTTP 429.
	KindRateLimit
	// KindNotReady is HTTP 425: the server is still preparing the data. MonthValues does this
	// for minutes after a first request.
	KindNotReady
	// KindTransport means the request never produced an HTTP response (DNS, connect, TLS,
	// timeout).
	KindTransport
	// KindRequestLimit means MaxRequestsPerWindow was exceeded; call ResetStats before sending
	// more requests.
	KindRequestLimit
	// KindInvalidConfig means an option has an invalid value.
	KindInvalidConfig
)

// String returns the name of the kind.
func (k Kind) String() string {
	switch k {
	case KindClient:
		return "client"
	case KindAuthentication:
		return "authentication"
	case KindHTTP:
		return schemeHTTP
	case KindNotFound:
		return "not found"
	case KindGone:
		return "gone"
	case KindRateLimit:
		return "rate limit"
	case KindNotReady:
		return "not ready"
	case KindTransport:
		return "transport"
	case KindRequestLimit:
		return "request limit"
	case KindInvalidConfig:
		return "invalid config"
	default:
		return "unknown(" + strconv.Itoa(int(k)) + ")"
	}
}

// AuthenticationStep is the step of the login flow an authentication Error refers to.
type AuthenticationStep int

// The steps of the login flow.
const (
	// StepLoginPage is fetching the Keycloak login page through /home/login.
	StepLoginPage AuthenticationStep = iota + 1
	// StepCredentials is posting the credentials.
	StepCredentials
	// StepOIDCCallback is posting the form_post fields to /signin-oidc.
	StepOIDCCallback
	// StepSession is reading the CSRF token from the authenticated page.
	StepSession
)

// String returns the label used in error messages, for example "login page".
func (s AuthenticationStep) String() string {
	switch s {
	case StepLoginPage:
		return "login page"
	case StepCredentials:
		return "credential submission"
	case StepOIDCCallback:
		return "OIDC callback"
	case StepSession:
		return "session establishment"
	default:
		return "unknown step " + strconv.Itoa(int(s))
	}
}

// Error is the error type of this package. Messages state the step and the HTTP status and never
// contain credentials, cookies, CSRF tokens, response bodies or URL query strings.
//
// Use errors.Is with the sentinels (ErrNotFound, ErrGone and so on) to test the kind. The
// hierarchy is: ErrGone is ErrNotFound, ErrNotFound is ErrClient, and ErrNotFound, ErrGone,
// ErrRateLimit and ErrNotReady are ErrHTTP.
type Error struct {
	// Kind classifies the error.
	Kind Kind
	// Message is the human readable message.
	Message string
	// Status is the HTTP status of the failing response, 0 when there was none.
	Status int
	// Step is the label of the failing request, for example UserValues.
	Step string
	// AuthStep is the failing step of the login flow, set for KindAuthentication.
	AuthStep AuthenticationStep
	// RetryAfter is the Retry-After value of a 425 or 429 answer; see HasRetryAfter.
	RetryAfter time.Duration
	// HasRetryAfter reports whether the answer carried a Retry-After value.
	HasRetryAfter bool
	// Cause is the underlying error, when there is one.
	Cause error
}

// Sentinels for errors.Is.
var (
	// ErrClient matches client errors, including ErrNotFound and ErrGone.
	ErrClient = &Error{Kind: KindClient, Message: "client error"}
	// ErrAuthentication matches failures of the login flow.
	ErrAuthentication = &Error{Kind: KindAuthentication, Message: "authentication error"}
	// ErrHTTP matches every error that carries the status of a server response.
	ErrHTTP = &Error{Kind: KindHTTP, Message: "http error"}
	// ErrNotFound matches HTTP 404 and HTTP 410.
	ErrNotFound = &Error{Kind: KindNotFound, Message: "not found"}
	// ErrGone matches HTTP 410.
	ErrGone = &Error{Kind: KindGone, Message: "gone"}
	// ErrRateLimit matches HTTP 429.
	ErrRateLimit = &Error{Kind: KindRateLimit, Message: "rate limit"}
	// ErrNotReady matches HTTP 425.
	ErrNotReady = &Error{Kind: KindNotReady, Message: "not ready"}
	// ErrTransport matches requests that produced no HTTP response.
	ErrTransport = &Error{Kind: KindTransport, Message: "transport error"}
	// ErrRequestLimit matches an exhausted request window.
	ErrRequestLimit = &Error{Kind: KindRequestLimit, Message: "request limit"}
	// ErrInvalidConfig matches invalid options.
	ErrInvalidConfig = &Error{Kind: KindInvalidConfig, Message: "invalid config"}
)

// Error returns the message.
func (e *Error) Error() string {
	return e.Message
}

// Unwrap returns the cause.
func (e *Error) Unwrap() error {
	return e.Cause
}

func (k Kind) isA(target Kind) bool {
	switch target {
	case KindClient:
		return k == KindClient || k == KindNotFound || k == KindGone
	case KindHTTP:
		return k == KindHTTP || k == KindNotFound || k == KindGone || k == KindRateLimit || k == KindNotReady
	case KindNotFound:
		return k == KindNotFound || k == KindGone
	default:
		return k == target
	}
}

// Is implements the kind hierarchy for errors.Is.
func (e *Error) Is(target error) bool {
	other, ok := target.(*Error)
	if !ok {
		return false
	}

	return e.Kind.isA(other.Kind)
}

// IsNotFound reports whether err is a 404 or 410 answer.
func IsNotFound(err error) bool {
	return errors.Is(err, ErrNotFound)
}

// IsGone reports whether err is a 410 answer.
func IsGone(err error) bool {
	return errors.Is(err, ErrGone)
}

// IsNotReady reports whether err is a 425 answer.
func IsNotReady(err error) bool {
	return errors.Is(err, ErrNotReady)
}

// IsRateLimit reports whether err is a 429 answer.
func IsRateLimit(err error) bool {
	return errors.Is(err, ErrRateLimit)
}

// IsAuthentication reports whether err is a failure of the login flow.
func IsAuthentication(err error) bool {
	return errors.Is(err, ErrAuthentication)
}

func clientError(message string) *Error {
	return &Error{Kind: KindClient, Message: message}
}

func configError(message string) *Error {
	return &Error{Kind: KindInvalidConfig, Message: message}
}

func httpError(message string, status int, step string) *Error {
	return &Error{Kind: KindHTTP, Message: message, Status: status, Step: step}
}

func authenticationError(message string, step AuthenticationStep, status int) *Error {
	return &Error{Kind: KindAuthentication, Message: message, AuthStep: step, Status: status}
}

func newRetryAfterError(kind Kind, message, step string, retryAfter time.Duration, has bool) *Error {
	return &Error{
		Kind:          kind,
		Message:       message,
		Status:        statusOfKind(kind),
		Step:          step,
		RetryAfter:    retryAfter,
		HasRetryAfter: has,
	}
}

func statusOfKind(kind Kind) int {
	switch kind {
	case KindRateLimit:
		return http.StatusTooManyRequests
	case KindNotReady:
		return http.StatusTooEarly
	default:
		return 0
	}
}
