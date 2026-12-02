package ista_test

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	ista "github.com/NiekNijland/ista-go"
	"github.com/NiekNijland/ista-go/istatest"
)

func setupEngine(
	responses []*ista.Response, settings ista.EngineSettings,
) (*istatest.FakeTransport, *istatest.FakeClock, *ista.Engine) {
	transport := newTransport(responses...)
	clock := istatest.NewFakeClock()

	return transport, clock, ista.NewEngine(transport, clock, settings)
}

func retrying(maxRetries int) ista.EngineSettings {
	return ista.EngineSettings{MaxRetries: maxRetries}
}

func get(url string) ista.EngineRequest {
	return ista.NavigateRequest(url, "test page", "")
}

func redirect(status int, location string) *ista.Response {
	return ista.NewResponse(status, "").WithHeader("Location", location)
}

func TestRedirectWithoutLocationIsAnError(t *testing.T) {
	t.Parallel()

	_, _, engine := setupEngine([]*ista.Response{ista.NewResponse(302, "")}, ista.EngineSettings{})

	_, err := engine.Send(context.Background(), get("https://a.example/x"))

	equal(t, asError(t, err).Message,
		"Ista test page request was redirected (HTTP 302) without a Location header.")
	equal(t, engine.Stats().Failures, 1)
}

func TestAtMostFiveRedirectsAreFollowed(t *testing.T) {
	t.Parallel()

	responses := make([]*ista.Response, 0, 6)
	for _, location := range []string{"/r0", "/r1", "/r2", "/r3", "/r4", "/r5"} {
		responses = append(responses, redirect(302, location))
	}

	transport, _, engine := setupEngine(responses, ista.EngineSettings{})

	_, err := engine.Send(context.Background(), get("https://a.example/x"))

	equal(t, asError(t, err).Message, "Ista test page request exceeded the redirect limit of 5.")
	equal(t, len(transport.Requests()), 6)
}

func TestRedirectsResolveRelativeLocationsAndReturnTheFinalURL(t *testing.T) {
	t.Parallel()

	transport, _, engine := setupEngine([]*ista.Response{
		redirect(301, "/b/c"),
		redirect(302, "https://other.example/d"),
		ista.NewResponse(200, "done"),
	}, ista.EngineSettings{})

	response, err := engine.Send(context.Background(), get("https://a.example/x/y"))
	noError(t, err)

	equal(t, response.Body(), "done")
	equal(t, response.URL(), "https://other.example/d")
	equal(t, transport.Requests()[1].URL, "https://a.example/b/c")
	equal(t, engine.Stats().Successes, 1)
	equal(t, engine.Stats().Requests, 3)
}

func Test307ReplaysThePostBodyAnd302TurnsItIntoAGet(t *testing.T) {
	t.Parallel()

	transport, _, engine := setupEngine([]*ista.Response{
		redirect(307, "/again"),
		redirect(302, "/final"),
		ista.NewResponse(200, ""),
	}, ista.EngineSettings{})
	request := ista.SubmitFormRequest("https://a.example/post", "form",
		[]ista.FormField{{Name: "a", Value: "b c"}, {Name: "d", Value: "&="}}, "https://a.example/page", true)

	_, err := engine.Send(context.Background(), request)
	noError(t, err)

	requests := transport.Requests()
	equal(t, requests[1].Method, ista.MethodPost)
	equal(t, requests[1].Body, "a=b+c&d=%26%3D")
	deepEqual(t, requests[1].FormFields(),
		[]ista.FormField{{Name: "a", Value: "b c"}, {Name: "d", Value: "&="}})
	equal(t, requests[2].Method, ista.MethodGet)
	equal(t, requests[2].Body, "")
	equal(t, requests[2].Header("Content-Type"), "")
}

func TestStatusCodesMapToErrorKinds(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		status int
		kind   ista.Kind
	}{
		{"not found", 404, ista.KindNotFound},
		{"gone", 410, ista.KindGone},
		{"teapot", 418, ista.KindHTTP},
		{"not modified", 304, ista.KindHTTP},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			_, _, engine := setupEngine(
				[]*ista.Response{ista.NewResponse(testCase.status, "body")}, ista.EngineSettings{})

			_, err := engine.Send(context.Background(), get("https://a.example/"))
			failure := asError(t, err)

			equal(t, failure.Kind, testCase.kind)
			equal(t, failure.Status, testCase.status)
			equal(t, failure.Step, "test page")
			notContains(t, failure.Message, "body")
			equal(t, engine.Stats().ContentFailures, 1)
		})
	}
}

func TestErrorHierarchy(t *testing.T) {
	t.Parallel()

	gone := &ista.Error{Kind: ista.KindGone}
	notFound := &ista.Error{Kind: ista.KindNotFound}
	rateLimit := &ista.Error{Kind: ista.KindRateLimit}

	isTrue(t, errors.Is(gone, ista.ErrNotFound), "gone is not found")
	isTrue(t, errors.Is(gone, ista.ErrClient), "gone is client")
	isTrue(t, errors.Is(notFound, ista.ErrClient), "not found is client")
	isTrue(t, errors.Is(notFound, ista.ErrHTTP), "not found is http")
	isTrue(t, !errors.Is(notFound, ista.ErrGone), "not found is not gone")
	isTrue(t, errors.Is(rateLimit, ista.ErrHTTP), "rate limit is http")
	isTrue(t, !errors.Is(rateLimit, ista.ErrClient), "rate limit is not client")
	isTrue(t, ista.IsGone(gone) && ista.IsNotFound(gone) && !ista.IsGone(notFound), "helpers")
	isTrue(t, !errors.Is(gone, errors.New("other")), "foreign errors never match")
	equal(t, ista.KindClient.String(), "client")
	equal(t, ista.Kind(99).String(), "unknown(99)")
}

func TestServerErrorsCountAsFailures(t *testing.T) {
	t.Parallel()

	_, _, engine := setupEngine([]*ista.Response{ista.NewResponse(502, "")}, ista.EngineSettings{})

	_, err := engine.Send(context.Background(), get("https://a.example/"))

	isTrue(t, err != nil, "502 is an error")
	equal(t, engine.Stats().Failures, 1)
	equal(t, engine.Stats().ContentFailures, 0)
}

func TestRetriesUseExponentialBackoffWithinTheJitterWindow(t *testing.T) {
	t.Parallel()

	transport, clock, engine := setupEngine([]*ista.Response{
		ista.NewResponse(500, ""), ista.NewResponse(500, ""), ista.NewResponse(200, ""),
	}, ista.EngineSettings{MaxRetries: 2, RetryDelay: time.Second})

	_, err := engine.Send(context.Background(), get("https://a.example/"))
	noError(t, err)

	slept := clock.Sleeps()
	equal(t, len(slept), 2)
	isTrue(t, slept[0] >= 750*time.Millisecond && slept[0] <= 1250*time.Millisecond, "first backoff")
	isTrue(t, slept[1] >= 1500*time.Millisecond && slept[1] <= 2500*time.Millisecond, "second backoff")
	equal(t, len(transport.Requests()), 3)
	equal(t, engine.Stats().Retries, 2)
}

func TestRetryAfterSecondsAndDatesWinOverASmallerBackoff(t *testing.T) {
	t.Parallel()

	_, clock, engine := setupEngine([]*ista.Response{
		ista.NewResponse(429, "").WithHeader("Retry-After", "7"),
		ista.NewResponse(503, "").WithHeader("Retry-After", "Thu, 01 Jan 1970 00:00:20 GMT"),
		ista.NewResponse(429, "").WithHeader("Retry-After", "600"),
		ista.NewResponse(429, "").WithHeader("Retry-After", "soon"),
		ista.NewResponse(200, ""),
	}, retrying(4))

	_, err := engine.Send(context.Background(), get("https://a.example/"))
	noError(t, err)

	deepEqual(t, clock.Sleeps(), sleeps(7000, 13_000, 60_000))
}

func TestRetryAfterIsOnlyReadFor429And503(t *testing.T) {
	t.Parallel()

	_, clock, engine := setupEngine([]*ista.Response{
		ista.NewResponse(500, "").WithHeader("Retry-After", "30"), ista.NewResponse(200, ""),
	}, retrying(1))

	_, err := engine.Send(context.Background(), get("https://a.example/"))
	noError(t, err)

	equal(t, len(clock.Sleeps()), 0)
}

func TestA403ClearsTheCookiesBeforeTheRetry(t *testing.T) {
	t.Parallel()

	transport, _, engine := setupEngine([]*ista.Response{
		ista.NewResponse(200, "").WithHeader("Set-Cookie", "sid=1; Path=/"),
		ista.NewResponse(403, ""),
		ista.NewResponse(200, ""),
	}, retrying(1))

	_, err := engine.Send(context.Background(), get("https://a.example/"))
	noError(t, err)

	_, err = engine.Send(context.Background(), get("https://a.example/"))
	noError(t, err)

	requests := transport.Requests()
	equal(t, requests[1].Header("Cookie"), "sid=1")
	equal(t, requests[2].Header("Cookie"), "")
	equal(t, engine.Stats().SessionResets, 1)
}

func TestTransportErrorsAreRetriedAndThenReportedWithoutQueryStrings(t *testing.T) {
	t.Parallel()

	transport := istatest.NewFakeTransport().
		PushError(errors.New("down https://a.example/x?token=SECRET")).
		PushError(errors.New("down https://a.example/x?token=SECRET"))
	engine := ista.NewEngine(transport, istatest.NewFakeClock(), retrying(1))

	_, err := engine.Send(context.Background(), get("https://a.example/x"))
	failure := asError(t, err)

	equal(t, failure.Kind, ista.KindTransport)
	equal(t, failure.Message, "Ista test page request failed: down https://a.example/x")
	notContains(t, failure.Cause.Error(), "SECRET")
	equal(t, engine.Stats().Retries, 1)
	equal(t, engine.Stats().Failures, 1)
}

func TestNonRetryableRequestsFailOnTheFirstError(t *testing.T) {
	t.Parallel()

	transport, _, engine := setupEngine([]*ista.Response{ista.NewResponse(500, "")}, retrying(3))
	request := get("https://a.example/")
	request.Retry = false

	_, err := engine.Send(context.Background(), request)

	isTrue(t, err != nil, "500 is an error")
	equal(t, len(transport.Requests()), 1)
}

func TestTheRequestDelayAppliesBetweenOperationsOnly(t *testing.T) {
	t.Parallel()

	_, clock, engine := setupEngine([]*ista.Response{
		ista.NewResponse(200, ""), ista.NewResponse(200, ""), ista.NewResponse(200, ""),
	}, ista.EngineSettings{RequestDelay: 100 * time.Millisecond, RequestDelayJitter: 50 * time.Millisecond})

	for range 3 {
		_, err := engine.Send(context.Background(), get("https://a.example/"))
		noError(t, err)
	}

	slept := clock.Sleeps()
	equal(t, len(slept), 2)

	for _, sleep := range slept {
		isTrue(t, sleep >= 100*time.Millisecond && sleep <= 150*time.Millisecond, "delay within jitter")
	}

	isTrue(t, engine.Stats().TotalSleep >= 200*time.Millisecond, "total sleep is tracked")
}

func TestTheRequestWindowBlocksUntilTheStatsAreReset(t *testing.T) {
	t.Parallel()

	_, _, engine := setupEngine([]*ista.Response{ista.NewResponse(200, ""), ista.NewResponse(200, "")},
		ista.EngineSettings{MaxRequestsPerWindow: 1})

	_, err := engine.Send(context.Background(), get("https://a.example/"))
	noError(t, err)

	_, blocked := engine.Send(context.Background(), get("https://a.example/"))
	engine.ResetStats()
	_, err = engine.Send(context.Background(), get("https://a.example/"))
	noError(t, err)

	isTrue(t, errors.Is(blocked, ista.ErrRequestLimit), "window limit error")
}

func TestDefaultHeadersOverrideBrowserHeadersCaseInsensitively(t *testing.T) {
	t.Parallel()

	transport, _, engine := setupEngine([]*ista.Response{ista.NewResponse(200, "")}, ista.EngineSettings{
		DefaultHeaders: map[string]string{"user-agent": "custom-agent", "X-Extra": "1"},
	})

	_, err := engine.Send(context.Background(), get("https://a.example/"))
	noError(t, err)

	request := transport.Requests()[0]
	equal(t, request.Header("User-Agent"), "custom-agent")
	equal(t, request.Header("X-Extra"), "1")

	count := 0

	for _, header := range request.Headers {
		if header.Name == "User-Agent" || header.Name == "user-agent" {
			count++
		}
	}

	equal(t, count, 1)
}

func TestAPIRequestsSendJSONBodies(t *testing.T) {
	t.Parallel()

	transport, _, engine := setupEngine([]*ista.Response{ista.NewResponse(200, "{}")}, ista.EngineSettings{})

	_, err := engine.Send(context.Background(),
		ista.APIRequest("https://mijn.ista.nl/api/x", "X", map[string]int{"a": 1}, "tok"))
	noError(t, err)

	request := transport.Requests()[0]
	equal(t, request.Body, `{"a":1}`)
	equal(t, request.Header(ista.CSRFHeader), "tok")
	equal(t, request.Header("Authorization"), ista.APIAuthorization)

	body, ok := request.JSONBody()
	isTrue(t, ok, "body is a JSON object")
	deepEqual(t, body, map[string]any{"a": float64(1)})
}

func TestUnencodablePayloadsFailBeforeSending(t *testing.T) {
	t.Parallel()

	transport, _, engine := setupEngine(nil, ista.EngineSettings{})

	_, err := engine.Send(context.Background(),
		ista.APIRequest("https://mijn.ista.nl/api/x", "X", make(chan int), "tok"))

	contains(t, asError(t, err).Message, "Failed to encode the request payload")
	equal(t, len(transport.Requests()), 0)
}

func TestCookiesCanBeExportedAndImported(t *testing.T) {
	t.Parallel()

	_, _, source := setupEngine([]*ista.Response{
		ista.NewResponse(200, "").WithHeader("Set-Cookie", "sid=1; Path=/"),
	}, ista.EngineSettings{})

	_, err := source.Send(context.Background(), get("https://a.example/"))
	noError(t, err)

	exported := source.ExportCookies()
	transport, _, target := setupEngine([]*ista.Response{ista.NewResponse(200, "")}, ista.EngineSettings{})

	isTrue(t, target.ImportCookies(exported), "valid export is imported")
	isTrue(t, !target.ImportCookies("nope"), "invalid export is refused")

	_, err = target.Send(context.Background(), get("https://a.example/"))
	noError(t, err)

	equal(t, transport.Requests()[0].Header("Cookie"), "sid=1")
}

func TestRecordRetryNowAndSleepAreExposed(t *testing.T) {
	t.Parallel()

	_, clock, engine := setupEngine(nil, ista.EngineSettings{})
	clock.SetNow(time.Unix(10, 0))

	engine.RecordRetry()
	noError(t, engine.Sleep(context.Background(), 0))
	noError(t, engine.Sleep(context.Background(), 250*time.Millisecond))

	equal(t, engine.Stats().Retries, 1)
	equal(t, engine.Now(), time.Unix(10, 250_000_000))
	equal(t, engine.Stats().TotalSleep, 250*time.Millisecond)
	deepEqual(t, clock.Sleeps(), sleeps(250))
}

func TestStatsTrackTheLastRequest(t *testing.T) {
	t.Parallel()

	_, clock, engine := setupEngine([]*ista.Response{ista.NewResponse(200, "")}, ista.EngineSettings{})
	clock.SetNow(time.Unix(5, 0))

	_, err := engine.Send(context.Background(), get("https://a.example/"))
	noError(t, err)

	equal(t, engine.Stats().LastRequestAt, time.Unix(5, 0))
}

func TestRequestConstructorsSetKindAndBody(t *testing.T) {
	t.Parallel()

	apiGet := ista.APIGetRequest("https://a.example/", "x")
	page := ista.PageRequest("https://a.example/", "x", "https://a.example/Home")

	equal(t, apiGet.Kind(), "api")
	isTrue(t, !apiGet.HasBody(), "GET has no body")
	equal(t, page.Kind(), "navigation")
	equal(t, page.Referer, "https://a.example/Home")
	contains(t, page.String(), "engineRequest")
}

func TestCancelledContextsAbortWithTheContextError(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	transport := istatest.NewFakeTransport().PushResponder(
		func(*ista.Request) (*ista.Response, error) { return nil, ctx.Err() })
	engine := ista.NewEngine(transport, istatest.NewFakeClock(), retrying(3))

	_, err := engine.Send(ctx, get("https://a.example/"))

	isTrue(t, errors.Is(err, context.Canceled), "context error is wrapped")
	equal(t, len(transport.Requests()), 1)
}

func TestCancelledContextsInterruptSleeps(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, _, engine := setupEngine([]*ista.Response{ista.NewResponse(500, ""), ista.NewResponse(200, "")},
		ista.EngineSettings{MaxRetries: 1, RetryDelay: time.Second})

	_, err := engine.Send(ctx, get("https://a.example/"))

	isTrue(t, errors.Is(err, context.Canceled), "sleep returns the context error")
}

func TestRetryAfterHeaderSaturatesHugeValues(t *testing.T) {
	t.Parallel()

	_, _, engine := setupEngine([]*ista.Response{
		ista.NewResponse(429, "").WithHeader("Retry-After", "99999999999999999999999"),
	}, ista.EngineSettings{})

	_, err := engine.Send(context.Background(), get("https://a.example/"))
	failure := asError(t, err)

	equal(t, failure.Kind, ista.KindRateLimit)
	equal(t, failure.Status, http.StatusTooManyRequests)
	isTrue(t, failure.HasRetryAfter && failure.RetryAfter > 100*365*24*time.Hour, "huge value is kept saturated")
}
