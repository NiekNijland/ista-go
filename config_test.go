package ista_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	ista "github.com/NiekNijland/ista-go"
	"github.com/NiekNijland/ista-go/istatest"
)

func TestDefaultsMatchThePHPAndRustPackages(t *testing.T) {
	t.Parallel()

	config := ista.DefaultConfig()

	equal(t, config.CacheTTL, time.Hour)
	equal(t, config.RequestTimeout, 10*time.Second)
	equal(t, config.MaxRetries, 0)
	equal(t, config.RetryDelay, 200*time.Millisecond)
	equal(t, config.RequestDelay, time.Duration(0))
	equal(t, config.RequestDelayJitter, time.Duration(0))
	equal(t, config.MaxRequestsPerWindow, 0)
	equal(t, config.MonthlyMaxAttempts, 10)
	equal(t, config.ProxyURL, "")
	equal(t, len(config.DefaultHeaders), 0)
	noError(t, config.Validate())
}

func TestOptionsSetEveryConfigValue(t *testing.T) {
	t.Parallel()

	client, err := ista.New("a", "b",
		ista.WithCacheTTL(5*time.Second),
		ista.WithRequestTimeout(2500*time.Millisecond),
		ista.WithMaxRetries(3),
		ista.WithRetryDelay(7*time.Millisecond),
		ista.WithDefaultHeaders(map[string]string{"A": "b"}),
		ista.WithRequestDelay(8*time.Millisecond),
		ista.WithRequestDelayJitter(9*time.Millisecond),
		ista.WithMaxRequestsPerWindow(10),
		ista.WithProxyURL("http://127.0.0.1:8080"),
		ista.WithMonthlyMaxAttempts(4),
		ista.WithRand(rand0{}),
	)
	noError(t, err)

	config := client.Config()
	equal(t, config.CacheTTL, 5*time.Second)
	equal(t, config.RequestTimeout, 2500*time.Millisecond)
	equal(t, config.MaxRetries, 3)
	equal(t, config.RetryDelay, 7*time.Millisecond)
	equal(t, config.DefaultHeaders["A"], "b")
	equal(t, config.RequestDelay, 8*time.Millisecond)
	equal(t, config.RequestDelayJitter, 9*time.Millisecond)
	equal(t, config.MaxRequestsPerWindow, 10)
	equal(t, config.ProxyURL, "http://127.0.0.1:8080")
	equal(t, config.MonthlyMaxAttempts, 4)
}

type rand0 struct{}

func (rand0) Int64N(int64) int64 { return 0 }

func TestInjectedRandMakesJitterDeterministic(t *testing.T) {
	t.Parallel()

	clock := istatest.NewFakeClock()
	transport := newTransport(queued(successfulLogin(t), []*ista.Response{userValuesResponse(t)})...)
	client := build(t, transport, clock, nil,
		ista.WithRequestDelay(100*time.Millisecond), ista.WithRequestDelayJitter(50*time.Millisecond),
		ista.WithRand(rand0{}))

	_, err := client.GetUserValues(context.Background())
	noError(t, err)

	for _, slept := range clock.Sleeps() {
		equal(t, slept, 100*time.Millisecond)
	}
}

func TestWithConfigReplacesTheWholeConfiguration(t *testing.T) {
	t.Parallel()

	config := ista.DefaultConfig()
	config.MaxRetries = 6

	client, err := ista.New("a", "b", ista.WithConfig(config), ista.WithMonthlyMaxAttempts(2))
	noError(t, err)

	equal(t, client.Config().MaxRetries, 6)
	equal(t, client.Config().MonthlyMaxAttempts, 2)
}

func TestInvalidOptionsAreRejected(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		option  ista.Option
		message string
	}{
		"zero timeout":       {ista.WithRequestTimeout(0), "requestTimeoutSeconds must be greater than 0"},
		"negative timeout":   {ista.WithRequestTimeout(-time.Second), "requestTimeoutSeconds must be greater than 0"},
		"negative retries":   {ista.WithMaxRetries(-1), "maxRetries must be 0 or greater"},
		"negative delay":     {ista.WithRetryDelay(-1), "retryDelayMilliseconds must be 0 or greater"},
		"negative request":   {ista.WithRequestDelay(-1), "requestDelayMilliseconds must be 0 or greater"},
		"negative jitter":    {ista.WithRequestDelayJitter(-1), "requestDelayJitterMilliseconds must be 0 or greater"},
		"negative window":    {ista.WithMaxRequestsPerWindow(-1), "maxRequestsPerWindow must be 0 or greater"},
		"zero polls":         {ista.WithMonthlyMaxAttempts(0), "monthlyMaxAttempts must be 1 or greater"},
		"negative ttl":       {ista.WithCacheTTL(-1), "cacheTtl must be 0 or greater"},
		"proxy not a url":    {ista.WithProxyURL("not a url"), "proxyUrl must be a valid URL with a scheme and host"},
		"proxy without host": {ista.WithProxyURL("http://"), "proxyUrl must be a valid URL with a scheme and host"},
		"proxy bad syntax":   {ista.WithProxyURL("::not a proxy::"), "proxyUrl must be a valid URL with a scheme and host"},
	}

	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := ista.New("a", "b", testCase.option)

			isTrue(t, errors.Is(err, ista.ErrInvalidConfig), "invalid config error")
			equal(t, asError(t, err).Message, testCase.message)
		})
	}
}

func TestTheDefaultClientBuildsAndHidesCredentialsWhenPrinted(t *testing.T) {
	t.Parallel()

	client, err := ista.New("user@example.invalid", "s3cret-value")
	noError(t, err)

	for _, printed := range []string{
		fmt.Sprintf("%+v", client), fmt.Sprintf("%+v", client), fmt.Sprintf("%#v", client), client.String(),
	} {
		notContains(t, printed, "s3cret-value")
		notContains(t, printed, "user@example.invalid")
	}

	deepEqual(t, client.Config(), ista.DefaultConfig())
}

func TestNewHTTPTransportAcceptsProxiesAndRejectsGarbage(t *testing.T) {
	t.Parallel()

	for _, proxy := range []string{"", "socks5://127.0.0.1:9050", "http://127.0.0.1:8080", "https://proxy.example:8443"} {
		_, err := ista.NewHTTPTransport(5*time.Second, proxy)
		noError(t, err)
	}

	for _, proxy := range []string{"::not a proxy::", "http://", "ftp://proxy.example"} {
		_, err := ista.NewHTTPTransport(5*time.Second, proxy)

		isTrue(t, errors.Is(err, ista.ErrInvalidConfig), "proxy "+proxy+" is refused")
	}
}

func TestHTTPTransportSendsRequestsWithoutFollowingRedirectsOrKeepingCookies(t *testing.T) {
	t.Parallel()

	var seen []string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Method+" "+r.URL.Path+" cookie="+r.Header.Get("Cookie")+" x="+r.Header.Get("X-Test"))

		switch r.URL.Path {
		case "/redirect":
			http.SetCookie(w, &http.Cookie{Name: "a", Value: "1", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode})
			http.SetCookie(w, &http.Cookie{Name: "b", Value: "2", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode})
			http.Redirect(w, r, "/target", http.StatusFound)
		default:
			_, _ = w.Write([]byte("body \xff"))
		}
	}))
	t.Cleanup(server.Close)

	transport, err := ista.NewHTTPTransport(5*time.Second, "")
	noError(t, err)

	redirected, err := transport.Do(context.Background(), &ista.Request{
		Method: ista.MethodPost, URL: server.URL + "/redirect", Body: "a=b",
		Headers: []ista.Header{{Name: "X-Test", Value: "yes"}},
	})
	noError(t, err)

	equal(t, redirected.Status, 302)
	equal(t, redirected.Header("location"), "/target")
	equal(t, len(redirected.HeaderAll("Set-Cookie")), 2)

	next, err := transport.Do(context.Background(), &ista.Request{Method: ista.MethodGet, URL: server.URL + "/next"})
	noError(t, err)

	equal(t, next.Body, "body �")
	deepEqual(t, seen, []string{"POST /redirect cookie= x=yes", "GET /next cookie= x="})
}

func TestHTTPTransportReportsFailuresAndHonoursTheTimeout(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))

	t.Cleanup(func() {
		close(release)
		server.Close()
	})

	transport, err := ista.NewHTTPTransport(50*time.Millisecond, "")
	noError(t, err)

	_, err = transport.Do(context.Background(), &ista.Request{Method: ista.MethodGet, URL: server.URL})
	isTrue(t, errors.Is(err, context.DeadlineExceeded), "timeout surfaces as a deadline error")

	_, err = transport.Do(context.Background(), &ista.Request{Method: "BAD METHOD", URL: server.URL})
	isTrue(t, err != nil, "invalid method fails")

	_, err = transport.Do(context.Background(), &ista.Request{Method: ista.MethodGet, URL: "http://127.0.0.1:1/"})
	isTrue(t, err != nil, "refused connection fails")
	notContains(t, transport.String(), "127.0.0.1")
}

func TestClientWorksOverTheDefaultTransportAgainstALocalServer(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(server.Close)

	transport, err := ista.NewHTTPTransport(time.Second, "")
	noError(t, err)

	response, err := transport.Do(context.Background(), &ista.Request{Method: ista.MethodGet, URL: server.URL})
	noError(t, err)

	equal(t, response.Status, 401)
	isTrue(t, strings.Contains(response.String(), "401"), "response prints its status")
}

func TestRequestAndResponseHideSecretsWhenPrinted(t *testing.T) {
	t.Parallel()

	request := &ista.Request{
		Method:  ista.MethodPost,
		URL:     "https://a.example/",
		Headers: []ista.Header{{Name: "Cookie", Value: "sid=SECRET"}},
		Body:    "password=SECRET",
	}
	response := ista.NewResponse(200, "csrf SECRET").WithHeader("Set-Cookie", "sid=SECRET")
	cache := ista.NewMemoryCache()
	cache.Set(context.Background(), "ista:session", map[string]any{"csrf": "SECRET"}, time.Minute)

	config := ista.DefaultConfig()
	config.ProxyURL = "http://user:SECRET@proxy.example:8080"
	config.DefaultHeaders = map[string]string{"Authorization": "SECRET"}

	for _, printed := range []string{
		fmt.Sprintf("%+v", request), fmt.Sprintf("%#v", request),
		fmt.Sprintf("%+v", response), fmt.Sprintf("%#v", response),
		fmt.Sprintf("%+v", cache), fmt.Sprintf("%#v", cache),
		fmt.Sprintf("%+v", config), fmt.Sprintf("%#v", config),
		fmt.Sprintf("%+v", ista.NewSession("SECRET", "SECRET")), fmt.Sprintf("%#v", ista.NewSession("SECRET", "SECRET")),
		fmt.Sprintf("%+v", ista.NewAuthenticator(
			ista.NewEngine(istatest.NewFakeTransport(), istatest.NewFakeClock(), ista.EngineSettings{}), nil, "SECRET", "SECRET")),
	} {
		notContains(t, printed, "SECRET")
	}

	contains(t, fmt.Sprintf("%+v", request), "Cookie")
	contains(t, fmt.Sprintf("%+v", config), "Authorization")
}

func TestMemoryCacheHonoursTheTimeToLive(t *testing.T) {
	t.Parallel()

	clock := istatest.NewFakeClock()
	cache := ista.NewMemoryCacheWithClock(clock)
	ctx := context.Background()

	cache.Set(ctx, "key", map[string]any{"a": 1}, time.Minute)
	isTrue(t, cache.Has(ctx, "key"), "fresh entry is found")
	equal(t, cache.Len(), 1)

	clock.SetNow(time.Unix(61, 0))

	isTrue(t, !cache.Has(ctx, "key"), "expired entry is gone")
	equal(t, cache.Len(), 0)

	cache.Set(ctx, "other", "x", time.Minute)
	cache.Delete(ctx, "other")
	isTrue(t, !cache.Has(ctx, "other"), "deleted entry is gone")
}

func TestErrorHelpersExposeKindStatusStepAndCause(t *testing.T) {
	t.Parallel()

	cause := errors.New("cause")
	failure := &ista.Error{Kind: ista.KindNotReady, Message: "m", Status: 425, Step: "MonthValues", Cause: cause}

	equal(t, failure.Error(), "m")
	isTrue(t, errors.Is(failure, cause), "the cause is reachable")
	isTrue(t, errors.Is(failure, ista.ErrNotReady) && !errors.Is(failure, ista.ErrRateLimit), "kind matching")
	isTrue(t, ista.IsNotReady(failure) && !ista.IsGone(failure) && !ista.IsRateLimit(failure), "helpers")
	isTrue(t, !ista.IsAuthentication(failure) && !ista.IsNotFound(failure), "helpers")

	for kind := ista.KindClient; kind <= ista.KindInvalidConfig; kind++ {
		isTrue(t, !strings.HasPrefix(kind.String(), "unknown"), "every kind has a name")
	}
}

func TestSystemClockSleepsAndHonoursCancellation(t *testing.T) {
	t.Parallel()

	var clock ista.SystemClock

	noError(t, clock.Sleep(context.Background(), 0))
	noError(t, clock.Sleep(context.Background(), time.Millisecond))
	isTrue(t, time.Since(clock.Now()) < time.Minute, "now is current")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	isTrue(t, errors.Is(clock.Sleep(ctx, time.Hour), context.Canceled), "cancelled sleep returns the context error")
}
