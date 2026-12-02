package istatest

import (
	"context"
	"sync"
	"testing"
	"time"

	ista "github.com/NiekNijland/ista-go"
	"github.com/NiekNijland/ista-go/data"
)

// RecordedCall is one call received by a FakeClient.
type RecordedCall struct {
	// Method is the name of the method, for example GetUserValues.
	Method string
	// Arguments are the arguments after the context: strings, time.Time values and int64 values.
	Arguments []any
}

// FakeClient implements ista.Ista. It returns seeded results in FIFO order, can be told to fail
// every call, and records the calls so tests can assert on them. It is safe for concurrent use.
type FakeClient struct {
	mu                  sync.Mutex
	calls               []RecordedCall
	userValues          []data.UserValuesResult
	consumptionAverages []data.ConsumptionAverageResult
	monthlyConsumption  []data.MonthlyConsumptionResult
	consumptionValues   []data.ConsumptionValuesResult
	profiles            []data.Profile
	settings            []data.Settings
	failure             error
	stats               ista.Stats
}

var _ ista.Ista = (*FakeClient)(nil)

// NewFakeClient creates a fake without seeded results.
func NewFakeClient() *FakeClient {
	return &FakeClient{}
}

func seed[T any](client *FakeClient, queue *[]T, value T) *FakeClient {
	client.mu.Lock()
	defer client.mu.Unlock()

	*queue = append(*queue, value)

	return client
}

// SeedUserValuesResult queues a result for GetUserValues.
func (f *FakeClient) SeedUserValuesResult(result data.UserValuesResult) *FakeClient {
	return seed(f, &f.userValues, result)
}

// SeedConsumptionAverageResult queues a result for GetConsumptionAverages.
func (f *FakeClient) SeedConsumptionAverageResult(result data.ConsumptionAverageResult) *FakeClient {
	return seed(f, &f.consumptionAverages, result)
}

// SeedMonthlyConsumptionResult queues a result for GetMonthlyConsumption.
func (f *FakeClient) SeedMonthlyConsumptionResult(result data.MonthlyConsumptionResult) *FakeClient {
	return seed(f, &f.monthlyConsumption, result)
}

// SeedConsumptionValuesResult queues a result for GetConsumptionValues.
func (f *FakeClient) SeedConsumptionValuesResult(result data.ConsumptionValuesResult) *FakeClient {
	return seed(f, &f.consumptionValues, result)
}

// SeedProfile queues a result for GetProfile.
func (f *FakeClient) SeedProfile(profile data.Profile) *FakeClient {
	return seed(f, &f.profiles, profile)
}

// SeedSettings queues a result for GetSettings.
func (f *FakeClient) SeedSettings(settings data.Settings) *FakeClient {
	return seed(f, &f.settings, settings)
}

// ShouldFail makes every call return err. Calls are still recorded.
func (f *FakeClient) ShouldFail(err error) *FakeClient {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.failure = err

	return f
}

// SeedStats sets what Stats returns.
func (f *FakeClient) SeedStats(stats ista.Stats) *FakeClient {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.stats = stats

	return f
}

// RecordedCalls returns every call received so far.
func (f *FakeClient) RecordedCalls() []RecordedCall {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]RecordedCall(nil), f.calls...)
}

func (f *FakeClient) countCalls(method string) int {
	f.mu.Lock()
	defer f.mu.Unlock()

	count := 0

	for _, call := range f.calls {
		if call.Method == method {
			count++
		}
	}

	return count
}

// AssertCalled fails the test when method was not called at least once.
func (f *FakeClient) AssertCalled(tb testing.TB, method string) {
	tb.Helper()

	if f.countCalls(method) < 1 {
		tb.Errorf("Expected method [%s] to have been called, but it was not.", method)
	}
}

// AssertNotCalled fails the test when method was called.
func (f *FakeClient) AssertNotCalled(tb testing.TB, method string) {
	tb.Helper()

	if f.countCalls(method) != 0 {
		tb.Errorf("Expected method [%s] to not have been called, but it was.", method)
	}
}

// AssertCalledTimes fails the test when method was not called exactly times times.
func (f *FakeClient) AssertCalledTimes(tb testing.TB, method string, times int) {
	tb.Helper()

	if actual := f.countCalls(method); actual != times {
		tb.Errorf("Expected method [%s] to have been called %d time(s), but it was called %d time(s).",
			method, times, actual)
	}
}

func (f *FakeClient) record(method string, arguments ...any) {
	f.calls = append(f.calls, RecordedCall{Method: method, Arguments: arguments})
}

func take[T any](f *FakeClient, queue *[]T, method, label string, arguments ...any) (T, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	var zero T

	f.record(method, arguments...)

	if f.failure != nil {
		return zero, f.failure
	}

	if len(*queue) == 0 {
		return zero, &ista.Error{Kind: ista.KindClient, Message: "No " + label + " seeded in FakeIsta"}
	}

	next := (*queue)[0]
	*queue = (*queue)[1:]

	return next, nil
}

// GetUserValues returns the next seeded result.
func (f *FakeClient) GetUserValues(context.Context) (data.UserValuesResult, error) {
	return take(f, &f.userValues, "GetUserValues", "UserValuesResult")
}

// GetConsumptionAverages returns the next seeded result.
func (f *FakeClient) GetConsumptionAverages(
	_ context.Context, cuid string, start, end time.Time, language string,
) (data.ConsumptionAverageResult, error) {
	return take(f, &f.consumptionAverages, "GetConsumptionAverages", "ConsumptionAverageResult",
		cuid, start, end, language)
}

// GetMonthlyConsumption returns the next seeded result.
func (f *FakeClient) GetMonthlyConsumption(_ context.Context, cuid string) (data.MonthlyConsumptionResult, error) {
	return take(f, &f.monthlyConsumption, "GetMonthlyConsumption", "MonthlyConsumptionResult", cuid)
}

// GetConsumptionValues returns the next seeded result.
func (f *FakeClient) GetConsumptionValues(
	_ context.Context, cuid string, year int64, start, end string,
) (data.ConsumptionValuesResult, error) {
	return take(f, &f.consumptionValues, "GetConsumptionValues", "ConsumptionValuesResult",
		cuid, year, start, end)
}

// GetProfile returns the next seeded profile.
func (f *FakeClient) GetProfile(context.Context) (data.Profile, error) {
	return take(f, &f.profiles, "GetProfile", "Profile")
}

// GetSettings returns the next seeded settings.
func (f *FakeClient) GetSettings(context.Context) (data.Settings, error) {
	return take(f, &f.settings, "GetSettings", "Settings")
}

// RefreshSession records the call and returns the failure set with ShouldFail, if any.
func (f *FakeClient) RefreshSession(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.record("RefreshSession")

	return f.failure
}

// Stats returns the seeded statistics.
func (f *FakeClient) Stats() ista.Stats {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.record("Stats")

	return f.stats
}

// ResetStats zeroes the seeded statistics.
func (f *FakeClient) ResetStats() {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.record("ResetStats")
	f.stats = ista.Stats{}
}

// ResetSession counts a session reset in the seeded statistics.
func (f *FakeClient) ResetSession(context.Context) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.record("ResetSession")
	f.stats.SessionResets++
}
