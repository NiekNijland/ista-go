package ista_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	ista "github.com/NiekNijland/ista-go"
	"github.com/NiekNijland/ista-go/data"
	"github.com/NiekNijland/ista-go/istatest"
)

func day(year int, month time.Month, dayOfMonth int) time.Time {
	return time.Date(year, month, dayOfMonth, 0, 0, 0, 0, time.UTC)
}

func apiBody(t *testing.T, transport *istatest.FakeTransport, index int) map[string]any {
	t.Helper()

	body, ok := transport.Requests()[index].JSONBody()
	if !ok {
		t.Fatalf("request %d has no JSON object body", index)
	}

	return body
}

func monthValues(t *testing.T, hasMonths *int) *ista.Response {
	t.Helper()

	var content map[string]any
	noError(t, json.Unmarshal([]byte(fixture(t, "month-values.json")), &content))

	if hasMonths != nil {
		content["hs"] = *hasMonths
	}

	encoded, err := json.Marshal(content)
	noError(t, err)

	return ok(string(encoded))
}

func intPtr(value int) *int {
	return &value
}

func notReady(retryAfter string) *ista.Response {
	response := ista.NewResponse(425, `{"status":425}`)
	if retryAfter != "" {
		response.WithHeader("Retry-After", retryAfter)
	}

	return response
}

func averagesFor(client *ista.Client) (data.ConsumptionAverageResult, error) {
	return client.GetConsumptionAverages(
		context.Background(), "CUST-12345", day(2026, time.January, 1), day(2026, time.December, 31), "nl")
}

func TestGetUserValuesReturnsCorrectData(t *testing.T) {
	t.Parallel()

	transport := newTransport(queued(successfulLogin(t), []*ista.Response{userValuesResponse(t)})...)

	result, err := quickClient(t, transport, nil).GetUserValues(context.Background())
	noError(t, err)

	equal(t, len(result.Customers), 1)
	equal(t, result.Customers[0].Cuid, "CUST-12345")
	equal(t, len(result.Customers[0].Consumption.Services), 1)
	equal(t, result.Customers[0].Consumption.Services[0].TotalNow, 250)
	equal(t, result.Customers[0].Consumption.Services[0].TotalPrevious, 230)
	equal(t, len(result.Customers[0].Consumption.Services[0].CurrentMeters), 2)
}

func TestGetConsumptionAveragesSendsTheCorrectPayload(t *testing.T) {
	t.Parallel()

	transport := newTransport(queued(successfulLogin(t), []*ista.Response{ok(fixture(t, "consumption-averages.json"))})...)

	result, err := quickClient(t, transport, nil).GetConsumptionAverages(
		context.Background(), "CUST-12345", day(2024, time.January, 1), day(2024, time.December, 31), "nl")
	noError(t, err)

	value, found := result.NormalizedValue(1)
	isTrue(t, found, "second entry has a value")
	equal(t, value, 915)
	equal(t, len(transport.Requests()), 5)
	deepEqual(t, apiBody(t, transport, 4), map[string]any{
		"LANG": "nl",
		"Cuid": "CUST-12345",
		"PAR":  map[string]any{"start": "2024-01-01", "end": "2024-12-31", "cuid": "CUST-12345"},
	})
	equal(t, transport.Requests()[4].Body,
		`{"LANG":"nl","Cuid":"CUST-12345","PAR":{"start":"2024-01-01","end":"2024-12-31","cuid":"CUST-12345"}}`)
}

func TestTransportFailureIsAnErrorNamingTheStep(t *testing.T) {
	t.Parallel()

	transport := newTransport(successfulLogin(t)...)
	transport.PushError(errors.New("Connection refused"))

	_, err := quickClient(t, transport, nil).GetUserValues(context.Background())
	failure := asError(t, err)

	equal(t, failure.Kind, ista.KindTransport)
	contains(t, failure.Message, "Ista UserValues request failed")
}

func TestInvalidJSONIsAnError(t *testing.T) {
	t.Parallel()

	for name, body := range map[string]string{"garbage": "not-json", "trailing data": `{} {}`} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			transport := newTransport(queued(successfulLogin(t), []*ista.Response{ok(body)})...)

			_, err := quickClient(t, transport, nil).GetUserValues(context.Background())

			contains(t, asError(t, err).Message, "Failed to decode API response")
		})
	}
}

func TestAJSONScalarIsNotAValidResponse(t *testing.T) {
	t.Parallel()

	transport := newTransport(queued(successfulLogin(t), []*ista.Response{ok("42")})...)

	_, err := quickClient(t, transport, nil).GetUserValues(context.Background())

	equal(t, asError(t, err).Message, "API did not return a valid response.")
}

func TestAJSONListIsTreatedAsAnEmptyObject(t *testing.T) {
	t.Parallel()

	transport := newTransport(queued(successfulLogin(t), []*ista.Response{ok("[1, 2]")})...)

	result, err := quickClient(t, transport, nil).GetUserValues(context.Background())
	noError(t, err)

	equal(t, len(result.Customers), 0)
}

func TestUnparsableCustomerDatesAreAnError(t *testing.T) {
	t.Parallel()

	body := `{"Cus": [{"Cuid": "c", "curConsumption": {"CurStart": "yesterday", "CurEnd": "31-12-2024"}}]}`
	transport := newTransport(queued(successfulLogin(t), []*ista.Response{ok(body)})...)

	_, err := quickClient(t, transport, nil).GetUserValues(context.Background())
	failure := asError(t, err)

	equal(t, failure.Message, "Failed to parse date 'yesterday'. Expected format: dd-mm-YYYY.")
	equal(t, failure.Kind, ista.KindClient)

	var dateError *data.ParseDateError
	isTrue(t, errors.As(err, &dateError), "the date error is the cause")
}

func TestNoContentResponseReturnsAnEmptyResult(t *testing.T) {
	t.Parallel()

	transport := newTransport(queued(successfulLogin(t), []*ista.Response{status(204)})...)

	result, err := quickClient(t, transport, nil).GetConsumptionAverages(
		context.Background(), "CUST-12345", day(2024, time.January, 1), day(2024, time.December, 31), "nl")
	noError(t, err)

	equal(t, len(result.Averages), 0)

	_, found := result.NormalizedValue(1)
	isTrue(t, !found, "no value in an empty result")
}

func TestResponsesAreCached(t *testing.T) {
	t.Parallel()

	cache := ista.NewMemoryCache()
	transport := newTransport(queued(successfulLogin(t), []*ista.Response{userValuesResponse(t)})...)
	client := build(t, transport, nil, cache)

	first, err := client.GetUserValues(context.Background())
	noError(t, err)

	second, err := client.GetUserValues(context.Background())
	noError(t, err)

	deepEqual(t, first, second)
	equal(t, len(transport.Requests()), 5)
	isTrue(t, cache.Has(context.Background(), "ista:user-values"), "result is cached")
}

func TestTheSessionIsReusedAcrossCalls(t *testing.T) {
	t.Parallel()

	transport := newTransport(queued(successfulLogin(t),
		[]*ista.Response{userValuesResponse(t), ok(fixture(t, "consumption-averages.json"))})...)
	client := quickClient(t, transport, nil)

	_, err := client.GetUserValues(context.Background())
	noError(t, err)

	_, err = client.GetConsumptionAverages(
		context.Background(), "CUST-12345", day(2024, time.January, 1), day(2024, time.December, 31), "nl")
	noError(t, err)

	equal(t, len(transport.Requests()), 6)
}

func TestGetMonthlyConsumptionReturnsCorrectData(t *testing.T) {
	t.Parallel()

	transport := newTransport(queued(successfulLogin(t), []*ista.Response{ok(fixture(t, "month-values.json"))})...)

	result, err := quickClient(t, transport, nil).GetMonthlyConsumption(context.Background(), "CUST-12345")
	noError(t, err)

	equal(t, result.Cuid, "CUST-12345")
	equal(t, result.ShowMonths, 36)
	equal(t, len(result.Months), 2)
	equal(t, result.Months[0].Year, 2026)
	equal(t, result.Months[0].Month, 3)
	equal(t, len(result.Months[0].ServiceConsumptions), 1)
	deepEqual(t, apiBody(t, transport, 4), map[string]any{"Cuid": "CUST-12345"})
}

func TestMonthlyConsumptionIsCached(t *testing.T) {
	t.Parallel()

	cache := ista.NewMemoryCache()
	transport := newTransport(queued(successfulLogin(t), []*ista.Response{ok(fixture(t, "month-values.json"))})...)
	client := build(t, transport, nil, cache)

	first, err := client.GetMonthlyConsumption(context.Background(), "CUST-12345")
	noError(t, err)

	second, err := client.GetMonthlyConsumption(context.Background(), "CUST-12345")
	noError(t, err)

	deepEqual(t, first.ToValue(), second.ToValue())
	equal(t, len(transport.Requests()), 5)
}

func TestGetConsumptionValuesReturnsCorrectDataAndSendsThePayload(t *testing.T) {
	t.Parallel()

	transport := newTransport(queued(successfulLogin(t), []*ista.Response{ok(fixture(t, "consumption-values.json"))})...)

	result, err := quickClient(t, transport, nil).GetConsumptionValues(
		context.Background(), "CUST-12345", 2025, "2025-01-01T00:00:00", "2025-12-31T00:00:00")
	noError(t, err)

	equal(t, result.CurStart, "01-01-2025")
	equal(t, result.CurEnd, "31-12-2025")
	equal(t, len(result.Services), 1)
	equal(t, result.Services[0].ID, 1)
	equal(t, transport.Requests()[4].Body,
		`{"Cuid":"CUST-12345","Billingperiod":{"y":2025,"s":"2025-01-01T00:00:00","e":"2025-12-31T00:00:00"}}`)
}

func TestConsumptionValuesAreCached(t *testing.T) {
	t.Parallel()

	cache := ista.NewMemoryCache()
	transport := newTransport(queued(successfulLogin(t), []*ista.Response{ok(fixture(t, "consumption-values.json"))})...)
	client := build(t, transport, nil, cache)

	first, err := client.GetConsumptionValues(
		context.Background(), "CUST-12345", 2025, "2025-01-01T00:00:00", "2025-12-31T00:00:00")
	noError(t, err)

	second, err := client.GetConsumptionValues(
		context.Background(), "CUST-12345", 2025, "2025-01-01T00:00:00", "2025-12-31T00:00:00")
	noError(t, err)

	deepEqual(t, first.ToValue(), second.ToValue())
	isTrue(t,
		cache.Has(context.Background(),
			"ista:consumption-values:CUST-12345:2025:2025-01-01T00:00:00:2025-12-31T00:00:00"),
		"result is cached under the period key")
}

func TestConsumptionAveragesAreCachedUnderTheDateKey(t *testing.T) {
	t.Parallel()

	cache := ista.NewMemoryCache()
	transport := newTransport(queued(successfulLogin(t), []*ista.Response{ok(fixture(t, "consumption-averages.json"))})...)

	_, err := build(t, transport, nil, cache).GetConsumptionAverages(
		context.Background(), "c", day(2025, time.January, 1), day(2025, time.December, 31), "nl")
	noError(t, err)

	isTrue(t, cache.Has(context.Background(), "ista:consumption-averages:c:2025-01-01:2025-12-31"),
		"result is cached under the date key")
}

func TestAPICallsCarryThePortalHeadersCookiesAndCSRFToken(t *testing.T) {
	t.Parallel()

	transport := newTransport(queued(successfulLogin(t), []*ista.Response{userValuesResponse(t)})...)

	_, err := quickClient(t, transport, nil).GetUserValues(context.Background())
	noError(t, err)

	request := transport.Requests()[4]

	equal(t, request.Method, ista.MethodPost)
	equal(t, request.URL, "https://mijn.ista.nl/api/Values/UserValues")
	equal(t, request.Header("Authorization"), ista.APIAuthorization)
	equal(t, request.Header("X-CSRF-TOKEN-ista-NL_TP"), csrf)
	equal(t, request.Header("Content-Type"), "application/json")
	equal(t, request.Header("Sec-Fetch-Mode"), "cors")
	equal(t, request.Header("Sec-Fetch-Site"), "same-origin")
	equal(t, request.Body, "{}")
	contains(t, request.Header("Cookie"), ".AspNetCore.Cookies=PLACEHOLDER")
	notContains(t, request.Header("Cookie"), "AUTH_SESSION_ID")
}

func TestExpiredSessionTriggersExactlyOneReloginCountedAsRetry(t *testing.T) {
	t.Parallel()

	transport := newTransport(queued(
		successfulLogin(t), []*ista.Response{status(401)},
		successfulLogin(t), []*ista.Response{userValuesResponse(t)})...)
	client := quickClient(t, transport, nil)

	result, err := client.GetUserValues(context.Background())
	noError(t, err)

	stats := client.Stats()
	equal(t, result.Customers[0].Cuid, "CUST-12345")
	equal(t, len(transport.Requests()), 10)
	equal(t, stats.Requests, 10)
	equal(t, stats.Retries, 1)
	equal(t, stats.ContentFailures, 1)
	equal(t, stats.Successes, 7)
	equal(t, stats.SessionResets, 2)
}

func TestSecond401AfterAFreshLoginIsAnAuthenticationFailureNotALoop(t *testing.T) {
	t.Parallel()

	transport := newTransport(queued(
		successfulLogin(t), []*ista.Response{status(401)},
		successfulLogin(t), []*ista.Response{status(401)})...)

	_, err := quickClient(t, transport, nil).GetUserValues(context.Background())
	failure := asError(t, err)

	equal(t, failure.Kind, ista.KindAuthentication)
	equal(t, failure.AuthStep, ista.StepSession)
	equal(t, failure.Status, 401)
	contains(t, failure.Message, "right after a fresh login")
	notContains(t, failure.Message, password)
	equal(t, len(transport.Requests()), 10)
	equal(t, transport.Remaining(), 0)
}

func TestNon401ErrorsDoNotTriggerARelogin(t *testing.T) {
	t.Parallel()

	transport := newTransport(queued(successfulLogin(t), []*ista.Response{status(500)})...)
	client := quickClient(t, transport, nil)

	_, err := client.GetUserValues(context.Background())
	failure := asError(t, err)

	equal(t, failure.Status, 500)
	equal(t, failure.Message, "Ista UserValues request failed with HTTP 500.")
	equal(t, len(transport.Requests()), 5)
	equal(t, client.Stats().Retries, 0)
}

func TestCachedSessionIsReusedWithoutLoginAndCookiesAreRestored(t *testing.T) {
	t.Parallel()

	cache := ista.NewMemoryCache()
	first := newTransport(queued(successfulLogin(t), []*ista.Response{userValuesResponse(t)})...)
	_, err := build(t, first, nil, cache).GetUserValues(context.Background())
	noError(t, err)

	cache.Delete(context.Background(), "ista:user-values")

	second := newTransport(ok(fixture(t, "consumption-averages.json")))
	_, err = averagesFor(build(t, second, nil, cache))
	noError(t, err)

	requests := second.Requests()
	equal(t, len(requests), 1)
	contains(t, requests[0].Header("Cookie"), ".AspNetCore.Cookies=PLACEHOLDER")
	equal(t, requests[0].Header("X-CSRF-TOKEN-ista-NL_TP"), csrf)
}

func TestCachedSessionThatYieldsNoCustomersTriggersARelogin(t *testing.T) {
	t.Parallel()

	cache := ista.NewMemoryCache()
	seeding := newTransport(queued(successfulLogin(t), []*ista.Response{userValuesResponse(t)})...)
	_, err := averagesFor(build(t, seeding, nil, cache))
	noError(t, err)

	second := newTransport(queued(
		[]*ista.Response{ok(`{"Cus":[]}`)}, successfulLogin(t), []*ista.Response{userValuesResponse(t)})...)

	result, err := build(t, second, nil, cache).GetUserValues(context.Background())
	noError(t, err)

	equal(t, len(result.Customers), 1)
	equal(t, len(second.Requests()), 6)
}

func TestFreshLoginThatYieldsNoCustomersIsAccepted(t *testing.T) {
	t.Parallel()

	transport := newTransport(queued(successfulLogin(t), []*ista.Response{ok(`{"Cus":[]}`)})...)

	result, err := quickClient(t, transport, nil).GetUserValues(context.Background())
	noError(t, err)

	equal(t, len(result.Customers), 0)
}

func TestSessionIsRefreshedWhenItIsOlderThanTenMinutes(t *testing.T) {
	t.Parallel()

	clock := istatest.NewFakeClockAt(time.Unix(1000, 0))
	transport := newTransport(queued(successfulLogin(t), []*ista.Response{
		userValuesResponse(t), ok(""), ok(fixture(t, "consumption-averages.json")),
	})...)
	client := quickClient(t, transport, clock)

	_, err := client.GetUserValues(context.Background())
	noError(t, err)

	clock.SetNow(time.Unix(1000+601, 0))

	_, err = averagesFor(client)
	noError(t, err)

	requests := transport.Requests()
	equal(t, len(requests), 7)
	equal(t, requests[5].Method, ista.MethodGet)
	equal(t, requests[5].URL, "https://mijn.ista.nl/api/Authorization/RefreshToken")
	equal(t, requests[5].Header("Authorization"), ista.APIAuthorization)
	equal(t, requests[5].Header("X-CSRF-TOKEN-ista-NL_TP"), "")
}

func TestSessionIsNotRefreshedWithinTenMinutes(t *testing.T) {
	t.Parallel()

	clock := istatest.NewFakeClockAt(time.Unix(1000, 0))
	transport := newTransport(queued(successfulLogin(t), []*ista.Response{
		userValuesResponse(t), ok(fixture(t, "consumption-averages.json")),
	})...)
	client := quickClient(t, transport, clock)

	_, err := client.GetUserValues(context.Background())
	noError(t, err)

	clock.SetNow(time.Unix(1000+599, 0))

	_, err = averagesFor(client)
	noError(t, err)

	equal(t, len(transport.Requests()), 6)
}

func TestFailedRefreshDoesNotFailTheCall(t *testing.T) {
	t.Parallel()

	clock := istatest.NewFakeClockAt(time.Unix(1000, 0))
	transport := newTransport(queued(successfulLogin(t), []*ista.Response{
		userValuesResponse(t), status(500), ok(fixture(t, "consumption-averages.json")),
	})...)
	client := quickClient(t, transport, clock)

	_, err := client.GetUserValues(context.Background())
	noError(t, err)

	clock.SetNow(time.Unix(2000, 0))

	result, err := averagesFor(client)
	noError(t, err)

	equal(t, result.CurStart, "01-01-2026")
}

func TestRefreshThatHitsTheRequestWindowFailsTheCall(t *testing.T) {
	t.Parallel()

	clock := istatest.NewFakeClockAt(time.Unix(1000, 0))
	transport := newTransport(queued(successfulLogin(t), []*ista.Response{userValuesResponse(t), ok("")})...)
	client := build(t, transport, clock, nil, ista.WithMaxRequestsPerWindow(5))

	_, err := client.GetUserValues(context.Background())
	noError(t, err)

	clock.SetNow(time.Unix(5000, 0))

	_, err = averagesFor(client)

	isTrue(t, errors.Is(err, ista.ErrRequestLimit), "window limit error")
}

func TestRefreshSessionCallsTheRefreshEndpoint(t *testing.T) {
	t.Parallel()

	transport := newTransport(queued(successfulLogin(t), []*ista.Response{ok("")})...)

	noError(t, quickClient(t, transport, nil).RefreshSession(context.Background()))

	requests := transport.Requests()
	equal(t, len(requests), 5)
	equal(t, requests[4].URL, "https://mijn.ista.nl/api/Authorization/RefreshToken")
}

func TestRefreshSessionFailsOnHTTPErrors(t *testing.T) {
	t.Parallel()

	transport := newTransport(queued(successfulLogin(t), []*ista.Response{status(500)})...)

	err := quickClient(t, transport, nil).RefreshSession(context.Background())

	equal(t, asError(t, err).Status, 500)
}

func TestRefreshSessionFailsWhenTheLoginFails(t *testing.T) {
	t.Parallel()

	err := quickClient(t, newTransport(status(401)), nil).RefreshSession(context.Background())

	isTrue(t, ista.IsAuthentication(err), "login failure is reported")
}

func TestRefreshSessionStoresTheSessionInTheCache(t *testing.T) {
	t.Parallel()

	cache := ista.NewMemoryCache()
	transport := newTransport(queued(successfulLogin(t), []*ista.Response{ok("")})...)

	noError(t, build(t, transport, nil, cache).RefreshSession(context.Background()))

	cached, _ := cache.Get(context.Background(), "ista:session")
	entry, _ := cached.(map[string]any)

	equal(t, entry["csrf"], any(csrf))
}

func TestMonthValuesPollsThrough425WithThePortalBackoff(t *testing.T) {
	t.Parallel()

	clock := istatest.NewFakeClock()
	transport := newTransport(queued(successfulLogin(t),
		[]*ista.Response{notReady(""), notReady(""), notReady(""), monthValues(t, nil)})...)
	client := quickClient(t, transport, clock)

	result, err := client.GetMonthlyConsumption(context.Background(), "CUST-12345")
	noError(t, err)

	equal(t, result.Cuid, "CUST-12345")
	deepEqual(t, clock.Sleeps(), sleeps(2000, 4000, 8000))
	equal(t, client.Stats().TotalSleep, 14*time.Second)
	equal(t, client.Stats().ContentFailures, 3)
}

func TestMonthValuesBackoffIsCappedAndHonoursRetryAfter(t *testing.T) {
	t.Parallel()

	clock := istatest.NewFakeClock()
	transport := newTransport(queued(successfulLogin(t), []*ista.Response{
		notReady("9"), notReady(""), notReady(""), notReady(""), notReady("120"), monthValues(t, nil),
	})...)

	_, err := quickClient(t, transport, clock).GetMonthlyConsumption(context.Background(), "CUST-12345")
	noError(t, err)

	deepEqual(t, clock.Sleeps(), sleeps(9000, 4000, 8000, 15_000, 15_000))
}

func TestMonthValuesGivesUpWithNotReadyWhenNothingArrives(t *testing.T) {
	t.Parallel()

	clock := istatest.NewFakeClock()
	transport := newTransport(queued(successfulLogin(t),
		[]*ista.Response{notReady("3"), notReady("3"), notReady("3")})...)
	client := build(t, transport, clock, nil, ista.WithMonthlyMaxAttempts(3))

	_, err := client.GetMonthlyConsumption(context.Background(), "CUST-12345")
	failure := asError(t, err)

	equal(t, failure.Kind, ista.KindNotReady)
	isTrue(t, failure.HasRetryAfter, "retry after is set")
	equal(t, failure.RetryAfter, 3*time.Second)
	equal(t, failure.Status, 425)
	isTrue(t, ista.IsNotReady(err), "not ready helper")
	deepEqual(t, clock.Sleeps(), sleeps(3000, 4000))
}

func TestMonthValuesReturnsPartialDataWhenOnlyOneAttemptIsAllowed(t *testing.T) {
	t.Parallel()

	transport := newTransport(queued(successfulLogin(t), []*ista.Response{monthValues(t, intPtr(1))})...)

	result, err := build(t, transport, nil, nil, ista.WithMonthlyMaxAttempts(1)).
		GetMonthlyConsumption(context.Background(), "CUST-12345")
	noError(t, err)

	equal(t, result.HasMonths, 1)
}

func TestMonthValuesReturnsThePartialResultWhenALaterPollIsNotReady(t *testing.T) {
	t.Parallel()

	transport := newTransport(queued(successfulLogin(t), []*ista.Response{monthValues(t, intPtr(1)), notReady("")})...)
	client := build(t, transport, nil, nil, ista.WithMonthlyMaxAttempts(2))

	result, err := client.GetMonthlyConsumption(context.Background(), "CUST-12345")
	noError(t, err)

	equal(t, result.HasMonths, 1)
}

func TestMonthValuesReturnsPartialDataWhenAttemptsRunOutAndDoesNotCacheIt(t *testing.T) {
	t.Parallel()

	cache := ista.NewMemoryCache()
	transport := newTransport(queued(successfulLogin(t),
		[]*ista.Response{monthValues(t, intPtr(1)), monthValues(t, intPtr(1))})...)
	client := build(t, transport, nil, cache, ista.WithMonthlyMaxAttempts(2))

	result, err := client.GetMonthlyConsumption(context.Background(), "CUST-12345")
	noError(t, err)

	equal(t, result.HasMonths, 1)
	isTrue(t, result.HasMonths < result.ShowMonths, "partial")
	isTrue(t, !result.IsComplete(), "not complete")
	isTrue(t, !cache.Has(context.Background(), "ista:monthly-consumption:CUST-12345"), "partial is not cached")
}

func TestMonthValuesPollsUntilCompleteAndCachesTheCompleteResult(t *testing.T) {
	t.Parallel()

	cache := ista.NewMemoryCache()
	clock := istatest.NewFakeClock()
	transport := newTransport(queued(successfulLogin(t), []*ista.Response{monthValues(t, intPtr(1)), monthValues(t, nil)})...)

	result, err := build(t, transport, clock, cache).GetMonthlyConsumption(context.Background(), "CUST-12345")
	noError(t, err)

	isTrue(t, result.HasMonths >= result.ShowMonths, "complete")
	deepEqual(t, clock.Sleeps(), sleeps(2000))
	isTrue(t, cache.Has(context.Background(), "ista:monthly-consumption:CUST-12345"), "complete result is cached")
}

func TestMonthValuesStopsPollingOnOtherErrors(t *testing.T) {
	t.Parallel()

	transport := newTransport(queued(successfulLogin(t), []*ista.Response{status(500)})...)

	_, err := quickClient(t, transport, nil).GetMonthlyConsumption(context.Background(), "CUST-12345")

	equal(t, asError(t, err).Status, 500)
}

func TestMonthValuesStopsSleepingWhenTheContextIsCancelled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	transport := newTransport(queued(successfulLogin(t), []*ista.Response{notReady("")})...)
	client := quickClient(t, transport, cancellingClock{cancel: cancel})

	_, err := client.GetMonthlyConsumption(ctx, "CUST-12345")

	isTrue(t, errors.Is(err, context.Canceled), "cancellation aborts the polling")
}

type cancellingClock struct {
	cancel context.CancelFunc
}

func (c cancellingClock) Sleep(ctx context.Context, _ time.Duration) error {
	c.cancel()

	return ctx.Err()
}

func (cancellingClock) Now() time.Time { return time.Unix(0, 0) }

func TestConsumptionAveragesUseThePortalPayload(t *testing.T) {
	t.Parallel()

	transport := newTransport(queued(successfulLogin(t), []*ista.Response{ok(fixture(t, "consumption-averages.json"))})...)

	result, err := quickClient(t, transport, nil).GetConsumptionAverages(
		context.Background(), "CUST-12345", day(2025, time.January, 1), day(2025, time.December, 31), "en")
	noError(t, err)

	deepEqual(t, apiBody(t, transport, 4), map[string]any{
		"LANG": "en", "Cuid": "CUST-12345",
		"PAR": map[string]any{"start": "2025-01-01", "end": "2025-12-31", "cuid": "CUST-12345"},
	})

	value, found := result.NormalizedValueForService(1)
	isTrue(t, found, "service 1 has a value")
	equal(t, value, 915.0)

	_, found = result.NormalizedValueForService(99)
	isTrue(t, !found, "service 99 has no value")
}

func TestGetProfileReadsTheProfileFragment(t *testing.T) {
	t.Parallel()

	transport := newTransport(queued(successfulLogin(t), []*ista.Response{ok(fixture(t, "profile.html"))})...)

	profile, err := quickClient(t, transport, nil).GetProfile(context.Background())
	noError(t, err)

	request := transport.Requests()[4]
	equal(t, request.Method, ista.MethodGet)
	equal(t, request.URL, "https://mijn.ista.nl/profile")
	equal(t, request.Header("Referer"), "https://mijn.ista.nl/Home")
	equal(t, profile.GivenName, "Jan")
	equal(t, profile.FamilyName, "Jansen")
	equal(t, profile.Username, "jan.jansen")
	equal(t, profile.Email, "jan.jansen@example.invalid")
	equal(t, profile.Phone, "0612345678")
	equal(t, profile.PreviousVisit, "01-01-2026 12:00")
	equal(t, profile.AccountLastChanged, "01-01-2025 12:00")
	isTrue(t, profile.MultiFactorEnabled, "MFA is enabled")
}

func TestGetProfileFailsWhenTheFieldsAreMissing(t *testing.T) {
	t.Parallel()

	transport := newTransport(queued(successfulLogin(t), []*ista.Response{ok("<html></html>")})...)

	_, err := quickClient(t, transport, nil).GetProfile(context.Background())

	contains(t, asError(t, err).Message, "Profile fields not found")
}

func TestGetSettingsReadsTheSelectedCultureAndOptions(t *testing.T) {
	t.Parallel()

	transport := newTransport(queued(successfulLogin(t), []*ista.Response{ok(fixture(t, "settings.html"))})...)

	settings, err := quickClient(t, transport, nil).GetSettings(context.Background())
	noError(t, err)

	equal(t, settings.Culture, "nl-NL")
	equal(t, len(settings.AvailableCultures), 3)
	equal(t, settings.AvailableCultures[2].Code, "fr-FR")
	equal(t, settings.AvailableCultures[2].Name, "français (France) (fr-FR)")
}

func TestGetSettingsFailsWhenTheSelectorIsMissing(t *testing.T) {
	t.Parallel()

	transport := newTransport(queued(successfulLogin(t), []*ista.Response{ok("<html></html>")})...)

	_, err := quickClient(t, transport, nil).GetSettings(context.Background())

	contains(t, asError(t, err).Message, "Culture selector not found")
}

func TestPageThatLandsOnTheLoginHostTriggersOneRelogin(t *testing.T) {
	t.Parallel()

	transport := newTransport(queued(
		successfulLogin(t),
		[]*ista.Response{ista.NewResponse(302, "").WithHeader("Location", authURL), loginPage(t)},
		successfulLogin(t),
		[]*ista.Response{ok(fixture(t, "profile.html"))})...)

	profile, err := quickClient(t, transport, nil).GetProfile(context.Background())
	noError(t, err)

	equal(t, profile.GivenName, "Jan")
	equal(t, len(transport.Requests()), 11)
}

func TestResetSessionForgetsCookiesAndCachedSessionAndCounts(t *testing.T) {
	t.Parallel()

	cache := ista.NewMemoryCache()
	transport := newTransport(queued(successfulLogin(t), []*ista.Response{userValuesResponse(t)})...)
	client := build(t, transport, nil, cache)

	_, err := client.GetUserValues(context.Background())
	noError(t, err)

	before := client.Stats().SessionResets

	client.ResetSession(context.Background())

	equal(t, client.Stats().SessionResets, before+1)
	isTrue(t, !cache.Has(context.Background(), "ista:session"), "cached session is removed")
}

func TestAfterResetSessionTheNextCallLogsInAgain(t *testing.T) {
	t.Parallel()

	transport := newTransport(queued(
		successfulLogin(t), []*ista.Response{userValuesResponse(t)},
		successfulLogin(t), []*ista.Response{userValuesResponse(t)})...)
	client := quickClient(t, transport, nil)

	_, err := client.GetUserValues(context.Background())
	noError(t, err)

	client.ResetSession(context.Background())

	_, err = client.GetUserValues(context.Background())
	noError(t, err)

	equal(t, len(transport.Requests()), 10)
}

func TestResetStatsZeroesEverything(t *testing.T) {
	t.Parallel()

	transport := newTransport(queued(successfulLogin(t), []*ista.Response{userValuesResponse(t)})...)
	client := quickClient(t, transport, nil)

	_, err := client.GetUserValues(context.Background())
	noError(t, err)

	client.ResetStats()

	deepEqual(t, client.Stats(), ista.Stats{})
}

func TestTransportErrorsAreRetriedDuringAPICalls(t *testing.T) {
	t.Parallel()

	clock := istatest.NewFakeClock()
	transport := newTransport(successfulLogin(t)...)
	transport.PushError(errors.New("boom"))
	transport.PushResponse(ista.NewResponse(503, "").WithHeader("Retry-After", "2"))
	transport.PushResponse(userValuesResponse(t))
	client := build(t, transport, clock, nil, ista.WithMaxRetries(3), ista.WithRetryDelay(0))

	_, err := client.GetUserValues(context.Background())
	noError(t, err)

	equal(t, client.Stats().Retries, 2)
	deepEqual(t, clock.Sleeps(), sleeps(2000))
}

func TestRateLimitAfterExhaustedRetriesExposesRetryAfter(t *testing.T) {
	t.Parallel()

	transport := newTransport(queued(successfulLogin(t),
		[]*ista.Response{ista.NewResponse(429, "").WithHeader("Retry-After", "30")})...)

	_, err := quickClient(t, transport, nil).GetUserValues(context.Background())
	failure := asError(t, err)

	equal(t, failure.Kind, ista.KindRateLimit)
	equal(t, failure.RetryAfter, 30*time.Second)
	isTrue(t, ista.IsRateLimit(err), "rate limit helper")
}

func TestRequestWindowLimitStopsFurtherRequests(t *testing.T) {
	t.Parallel()

	transport := newTransport(successfulLogin(t)...)
	client := build(t, transport, nil, nil, ista.WithMaxRequestsPerWindow(3))

	_, err := client.GetUserValues(context.Background())
	failure := asError(t, err)

	equal(t, failure.Kind, ista.KindRequestLimit)
	contains(t, failure.Message, "request window limit exceeded")
	equal(t, client.Stats().Failures, 1)
}

func TestClientImplementsTheInterface(t *testing.T) {
	t.Parallel()

	var _ ista.Ista = (*ista.Client)(nil)

	var _ ista.Ista = istatest.NewFakeClient()
}
