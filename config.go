package ista

import (
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Config holds the options of a Client. Override the defaults with the With options of New.
type Config struct {
	// CacheTTL is the time to live of cached entries and of the cached session.
	CacheTTL time.Duration
	// RequestTimeout is the timeout of a single HTTP request, it must be greater than zero.
	RequestTimeout time.Duration
	// MaxRetries is the number of retries on transport failures and HTTP 403, 429 and 5xx
	// responses.
	MaxRetries int
	// RetryDelay is the base delay between retries, doubled per attempt with 25% jitter. Zero
	// disables the backoff; a Retry-After header is still honoured.
	RetryDelay time.Duration
	// DefaultHeaders are merged over the browser headers, names compared case insensitively.
	DefaultHeaders map[string]string
	// RequestDelay is the fixed delay between operations, none before the first operation.
	RequestDelay time.Duration
	// RequestDelayJitter is a random extra delay (zero to this value) added to RequestDelay.
	RequestDelayJitter time.Duration
	// MaxRequestsPerWindow is the maximum number of HTTP attempts until ResetStats is called,
	// zero for unlimited.
	MaxRequestsPerWindow int
	// ProxyURL is an optional proxy URL with a scheme and a host.
	ProxyURL string
	// MonthlyMaxAttempts is how often GetMonthlyConsumption polls while the server is still
	// preparing the data.
	MonthlyMaxAttempts int
}

const (
	defaultCacheTTL           = time.Hour
	defaultRequestTimeout     = 10 * time.Second
	defaultRetryDelay         = 200 * time.Millisecond
	defaultMonthlyMaxAttempts = 10
)

// DefaultConfig returns the default options, the same as the PHP and Rust packages.
func DefaultConfig() Config {
	return Config{
		CacheTTL:           defaultCacheTTL,
		RequestTimeout:     defaultRequestTimeout,
		RetryDelay:         defaultRetryDelay,
		MonthlyMaxAttempts: defaultMonthlyMaxAttempts,
	}
}

// String hides header values and the proxy URL, which can hold credentials.
func (c Config) String() string {
	names := make([]string, 0, len(c.DefaultHeaders))
	for name := range c.DefaultHeaders {
		names = append(names, name)
	}

	sort.Strings(names)

	proxy := "none"
	if c.ProxyURL != "" {
		proxy = "[set]"
	}

	return "ista.Config{CacheTTL: " + c.CacheTTL.String() +
		", RequestTimeout: " + c.RequestTimeout.String() +
		", MaxRetries: " + strconv.Itoa(c.MaxRetries) +
		", RetryDelay: " + c.RetryDelay.String() +
		", DefaultHeaders: [" + strings.Join(names, " ") + "]" +
		", RequestDelay: " + c.RequestDelay.String() +
		", RequestDelayJitter: " + c.RequestDelayJitter.String() +
		", MaxRequestsPerWindow: " + strconv.Itoa(c.MaxRequestsPerWindow) +
		", ProxyURL: " + proxy +
		", MonthlyMaxAttempts: " + strconv.Itoa(c.MonthlyMaxAttempts) + "}"
}

// GoString is the same as String.
func (c Config) GoString() string {
	return c.String()
}

// Validate checks the options and returns an error matching ErrInvalidConfig when one is
// invalid.
func (c Config) Validate() error {
	checks := []struct {
		invalid bool
		message string
	}{
		{c.RequestTimeout <= 0, "requestTimeoutSeconds must be greater than 0"},
		{c.MaxRetries < 0, "maxRetries must be 0 or greater"},
		{c.RetryDelay < 0, "retryDelayMilliseconds must be 0 or greater"},
		{c.RequestDelay < 0, "requestDelayMilliseconds must be 0 or greater"},
		{c.RequestDelayJitter < 0, "requestDelayJitterMilliseconds must be 0 or greater"},
		{c.MaxRequestsPerWindow < 0, "maxRequestsPerWindow must be 0 or greater"},
		{c.MonthlyMaxAttempts < 1, "monthlyMaxAttempts must be 1 or greater"},
		{c.CacheTTL < 0, "cacheTtl must be 0 or greater"},
	}

	for _, check := range checks {
		if check.invalid {
			return configError(check.message)
		}
	}

	if c.ProxyURL != "" {
		parsed, err := url.Parse(c.ProxyURL)
		if err != nil || parsed.Scheme == "" || parsed.Hostname() == "" {
			return configError("proxyUrl must be a valid URL with a scheme and host")
		}
	}

	return nil
}

type options struct {
	config    Config
	transport Transport
	clock     Clock
	cache     Cache
	random    Rand
}

// Option configures a Client.
type Option func(*options)

// WithCacheTTL sets the time to live of cached entries and of the cached session.
func WithCacheTTL(ttl time.Duration) Option {
	return func(o *options) { o.config.CacheTTL = ttl }
}

// WithRequestTimeout sets the timeout of a single HTTP request.
func WithRequestTimeout(timeout time.Duration) Option {
	return func(o *options) { o.config.RequestTimeout = timeout }
}

// WithMaxRetries sets the maximum number of retries.
func WithMaxRetries(retries int) Option {
	return func(o *options) { o.config.MaxRetries = retries }
}

// WithRetryDelay sets the base retry delay.
func WithRetryDelay(delay time.Duration) Option {
	return func(o *options) { o.config.RetryDelay = delay }
}

// WithDefaultHeaders sets headers merged over the browser headers.
func WithDefaultHeaders(headers map[string]string) Option {
	return func(o *options) {
		copied := make(map[string]string, len(headers))
		for name, value := range headers {
			copied[name] = value
		}

		o.config.DefaultHeaders = copied
	}
}

// WithRequestDelay sets the delay between operations.
func WithRequestDelay(delay time.Duration) Option {
	return func(o *options) { o.config.RequestDelay = delay }
}

// WithRequestDelayJitter sets the random jitter added to the request delay.
func WithRequestDelayJitter(jitter time.Duration) Option {
	return func(o *options) { o.config.RequestDelayJitter = jitter }
}

// WithMaxRequestsPerWindow sets the maximum number of HTTP attempts per window, zero for
// unlimited.
func WithMaxRequestsPerWindow(requests int) Option {
	return func(o *options) { o.config.MaxRequestsPerWindow = requests }
}

// WithProxyURL sets the proxy URL (http, https or socks5).
func WithProxyURL(proxyURL string) Option {
	return func(o *options) { o.config.ProxyURL = proxyURL }
}

// WithMonthlyMaxAttempts sets the number of MonthValues polls.
func WithMonthlyMaxAttempts(attempts int) Option {
	return func(o *options) { o.config.MonthlyMaxAttempts = attempts }
}

// WithConfig replaces the whole configuration; later options still apply on top of it.
func WithConfig(config Config) Option {
	return func(o *options) { o.config = config }
}

// WithTransport replaces the default net/http transport.
func WithTransport(transport Transport) Option {
	return func(o *options) { o.transport = transport }
}

// WithClock replaces the clock used for delays, backoff and polling.
func WithClock(clock Clock) Option {
	return func(o *options) { o.clock = clock }
}

// WithCache enables caching of responses and of the session (cookies and CSRF token).
func WithCache(cache Cache) Option {
	return func(o *options) { o.cache = cache }
}

// WithRand replaces the source of randomness used for backoff and request jitter.
func WithRand(random Rand) Option {
	return func(o *options) { o.random = random }
}
