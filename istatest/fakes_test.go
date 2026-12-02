package istatest_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	ista "github.com/NiekNijland/ista-go"
	"github.com/NiekNijland/ista-go/data"
	"github.com/NiekNijland/ista-go/istatest"
)

func equal[T comparable](t *testing.T, got, want T) {
	t.Helper()

	if got != want {
		t.Errorf("got %v, want %v", got, want)
	}
}

func deepEqual(t *testing.T, got, want any) {
	t.Helper()

	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v, want %#v", got, want)
	}
}

func noError(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

type recorder struct {
	testing.TB

	failures []string
}

func (r *recorder) Helper() {}

func (r *recorder) Errorf(format string, args ...any) {
	r.failures = append(r.failures, fmt.Sprintf(format, args...))
}

func request(url string) *ista.Request {
	return &ista.Request{Method: ista.MethodGet, URL: url, Headers: []ista.Header{{Name: "X-A", Value: "1"}}}
}

func TestFakeClientReturnsSeededResultsInFIFOOrder(t *testing.T) {
	t.Parallel()

	second := istatest.UserValuesResult()
	second.DisplayName = "second"

	fake := istatest.NewFakeClient().
		SeedUserValuesResult(istatest.UserValuesResult()).
		SeedUserValuesResult(second)

	first, err := fake.GetUserValues(context.Background())
	noError(t, err)

	equal(t, first.DisplayName, "John Doe")

	next, err := fake.GetUserValues(context.Background())
	noError(t, err)

	equal(t, next.DisplayName, "second")

	_, err = fake.GetUserValues(context.Background())
	equal(t, err.Error(), "No UserValuesResult seeded in FakeIsta")
	equal(t, errors.Is(err, ista.ErrClient), true)
}

func TestFakeClientServesEveryOperation(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	start := time.Date(2024, time.January, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2024, time.December, 31, 0, 0, 0, 0, time.UTC)
	fake := istatest.NewFakeClient().
		SeedConsumptionAverageResult(istatest.ConsumptionAverageResult()).
		SeedMonthlyConsumptionResult(istatest.MonthlyConsumptionResult()).
		SeedConsumptionValuesResult(istatest.ConsumptionValuesResult()).
		SeedProfile(istatest.Profile()).
		SeedSettings(istatest.Settings())

	_, err := fake.GetConsumptionAverages(ctx, "c", start, end, "nl")
	noError(t, err)

	_, err = fake.GetMonthlyConsumption(ctx, "c")
	noError(t, err)

	_, err = fake.GetConsumptionValues(ctx, "c", 2024, "s", "e")
	noError(t, err)

	profile, err := fake.GetProfile(ctx)
	noError(t, err)

	equal(t, profile.GivenName, "Jan")

	settings, err := fake.GetSettings(ctx)
	noError(t, err)

	equal(t, settings.Culture, "nl-NL")
	noError(t, fake.RefreshSession(ctx))

	calls := fake.RecordedCalls()
	equal(t, len(calls), 6)
	equal(t, calls[0].Method, "GetConsumptionAverages")
	deepEqual(t, calls[0].Arguments, []any{"c", start, end, "nl"})
	equal(t, calls[2].Arguments[1], any(int64(2024)))
}

func TestFakeClientReportsMissingSeedsPerOperation(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	fake := istatest.NewFakeClient()
	date := time.Time{}

	_, errAverages := fake.GetConsumptionAverages(ctx, "c", date, date, "nl")
	_, errMonthly := fake.GetMonthlyConsumption(ctx, "c")
	_, errValues := fake.GetConsumptionValues(ctx, "c", 1, "s", "e")
	_, errProfile := fake.GetProfile(ctx)
	_, errSettings := fake.GetSettings(ctx)

	for err, expected := range map[error]string{
		errAverages: "No ConsumptionAverageResult seeded in FakeIsta",
		errMonthly:  "No MonthlyConsumptionResult seeded in FakeIsta",
		errValues:   "No ConsumptionValuesResult seeded in FakeIsta",
		errProfile:  "No Profile seeded in FakeIsta",
		errSettings: "No Settings seeded in FakeIsta",
	} {
		equal(t, err.Error(), expected)
	}
}

func TestFakeClientShouldFailFailsEveryCallAndStillRecords(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	failure := &ista.Error{Kind: ista.KindRateLimit, Message: "slow down", Step: "X", RetryAfter: 3 * time.Second, HasRetryAfter: true}
	fake := istatest.NewFakeClient().SeedProfile(istatest.Profile()).ShouldFail(failure)

	_, err := fake.GetProfile(ctx)

	equal(t, errors.Is(err, ista.ErrRateLimit), true)
	equal(t, fake.RefreshSession(ctx) != nil, true)
	fake.AssertCalledTimes(t, "GetProfile", 1)
	fake.AssertCalled(t, "RefreshSession")
}

func TestFakeClientTracksStatsAndSessions(t *testing.T) {
	t.Parallel()

	fake := istatest.NewFakeClient().SeedStats(ista.Stats{Requests: 5})

	equal(t, fake.Stats().Requests, 5)
	fake.ResetSession(context.Background())
	equal(t, fake.Stats().SessionResets, 1)
	fake.ResetStats()
	deepEqual(t, fake.Stats(), ista.Stats{})
	fake.AssertCalledTimes(t, "Stats", 3)
	fake.AssertCalled(t, "ResetStats")
	fake.AssertCalled(t, "ResetSession")
	fake.AssertNotCalled(t, "GetProfile")
}

func TestAssertionsFailTheTestWhenTheyDoNotHold(t *testing.T) {
	t.Parallel()

	fake := istatest.NewFakeClient()
	fake.Stats()

	recording := &recorder{}
	fake.AssertCalled(recording, "GetProfile")
	fake.AssertNotCalled(recording, "Stats")
	fake.AssertCalledTimes(recording, "Stats", 2)

	equal(t, len(recording.failures), 3)
	equal(t, recording.failures[0], "Expected method [GetProfile] to have been called, but it was not.")
	equal(t, strings.HasSuffix(recording.failures[1], "to not have been called, but it was."), true)
	equal(t, strings.HasSuffix(recording.failures[2], "called 1 time(s)."), true)
}

func TestFakeTransportReplaysRepliesAndRecordsRequests(t *testing.T) {
	t.Parallel()

	boom := errors.New("boom")
	transport := istatest.NewFakeTransport().
		PushResponse(ista.NewResponse(200, "one").WithHeader("A", "1").WithHeader("a", "2")).
		PushError(boom).
		PushResponder(func(req *ista.Request) (*ista.Response, error) {
			return ista.NewResponse(201, req.URL), nil
		})

	first, err := transport.Do(context.Background(), request("https://a.example/1"))
	noError(t, err)

	_, secondErr := transport.Do(context.Background(), request("https://a.example/2"))
	third, err := transport.Do(context.Background(), request("https://a.example/3"))
	noError(t, err)

	_, fourthErr := transport.Do(context.Background(), request("https://a.example/4"))

	equal(t, first.Header("a"), "1")
	deepEqual(t, first.HeaderAll("A"), []string{"1", "2"})
	equal(t, secondErr, boom)
	equal(t, third.Body, "https://a.example/3")
	equal(t, fourthErr, istatest.ErrNoQueuedResponse)
	equal(t, len(transport.Requests()), 4)
	equal(t, transport.Requests()[0].Header("x-a"), "1")
	equal(t, transport.Remaining(), 0)
}

func TestFakeClockRecordsSleepsAndAdvancesTime(t *testing.T) {
	t.Parallel()

	clock := istatest.NewFakeClockAt(time.Unix(100, 0))

	noError(t, clock.Sleep(context.Background(), 1500*time.Millisecond))
	noError(t, clock.Sleep(context.Background(), 500*time.Millisecond))

	deepEqual(t, clock.Sleeps(), []time.Duration{1500 * time.Millisecond, 500 * time.Millisecond})
	equal(t, clock.Now(), time.Unix(102, 0))
	clock.SetNow(time.Unix(5, 0))
	equal(t, clock.Now(), time.Unix(5, 0))

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	equal(t, errors.Is(clock.Sleep(ctx, time.Second), context.Canceled), true)
	equal(t, len(clock.Sleeps()), 2)
}

func TestRequestHelpersDecodeBodies(t *testing.T) {
	t.Parallel()

	form := request("https://a.example/")
	form.Body = "a=1&b=x+y%21"
	jsonRequest := request("https://a.example/")
	jsonRequest.Body = `{"k": [1]}`

	deepEqual(t, form.FormFields(), []ista.FormField{{Name: "a", Value: "1"}, {Name: "b", Value: "x y!"}})

	body, ok := jsonRequest.JSONBody()
	equal(t, ok, true)
	deepEqual(t, body, map[string]any{"k": []any{float64(1)}})

	equal(t, len(request("https://a.example/").FormFields()), 0)

	_, ok = request("https://a.example/").JSONBody()
	equal(t, ok, false)

	bad := request("https://a.example/")
	bad.Body = "a=%zz"
	equal(t, len(bad.FormFields()), 0)

	array := request("https://a.example/")
	array.Body = "[1]"
	_, ok = array.JSONBody()
	equal(t, ok, false)
}

func TestFactoriesProduceValuesThatSurviveSerialisation(t *testing.T) {
	t.Parallel()

	deepEqual(t, data.BillingPeriodFromValue(istatest.BillingPeriod().ToValue()), istatest.BillingPeriod())
	deepEqual(t, data.BillingServiceFromValue(istatest.BillingService().ToValue()), istatest.BillingService())
	deepEqual(t, data.MeterFromValue(istatest.Meter().ToValue()), istatest.Meter())
	deepEqual(t, data.ServiceComparisonFromValue(istatest.ServiceComparison().ToValue()), istatest.ServiceComparison())
	deepEqual(t, data.ConsumptionAverageResultFromValue(istatest.ConsumptionAverageResult().ToValue()),
		istatest.ConsumptionAverageResult())
	deepEqual(t, data.ConsumptionValuesResultFromValue(istatest.ConsumptionValuesResult().ToValue()),
		istatest.ConsumptionValuesResult())
	deepEqual(t, data.MonthlyDeviceConsumptionFromValue(istatest.MonthlyDeviceConsumption().ToValue()),
		istatest.MonthlyDeviceConsumption())
	deepEqual(t, data.MonthlyServiceConsumptionFromValue(istatest.MonthlyServiceConsumption().ToValue()),
		istatest.MonthlyServiceConsumption())
	deepEqual(t, data.MonthlyConsumptionFromValue(istatest.MonthlyConsumption().ToValue()),
		istatest.MonthlyConsumption())
	deepEqual(t, data.MonthlyConsumptionResultFromValue(istatest.MonthlyConsumptionResult().ToValue()),
		istatest.MonthlyConsumptionResult())
	deepEqual(t, data.ProfileFromValue(istatest.Profile().ToValue()), istatest.Profile())
	deepEqual(t, data.SettingsFromValue(istatest.Settings().ToValue()), istatest.Settings())

	period, err := data.ConsumptionPeriodFromValue(istatest.ConsumptionPeriod().ToValue())
	noError(t, err)
	deepEqual(t, period, istatest.ConsumptionPeriod())

	customer, err := data.CustomerFromValue(istatest.Customer().ToValue())
	noError(t, err)
	deepEqual(t, customer, istatest.Customer())

	userValues, err := data.UserValuesResultFromValue(istatest.UserValuesResult().ToValue())
	noError(t, err)
	deepEqual(t, userValues, istatest.UserValuesResult())
}
