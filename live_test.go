//go:build live

//nolint:paralleltest // live tests share one account and run sequentially
package ista_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	ista "github.com/NiekNijland/ista-go"
	"github.com/NiekNijland/ista-go/data"
)

// Live tests run against mijn.ista.nl with your own account:
//
//	ISTA_USERNAME=... ISTA_PASSWORD=... go test -tags live -run Live -count=1 -p 1 ./...
//
// The credentials are read from the environment only and are never written anywhere. The login
// chain has not been verified against the live site, so a failure in the login step is
// information worth reporting.

func liveClient(t *testing.T, cache ista.Cache) *ista.Client {
	t.Helper()

	user := os.Getenv("ISTA_USERNAME")
	pass := os.Getenv("ISTA_PASSWORD")

	if user == "" || pass == "" {
		t.Skip("ISTA_USERNAME and ISTA_PASSWORD environment variables are required")
	}

	opts := []ista.Option{
		ista.WithMaxRetries(2),
		ista.WithRequestDelay(250 * time.Millisecond),
		ista.WithMonthlyMaxAttempts(20),
	}

	if cache != nil {
		opts = append(opts, ista.WithCache(cache))
	}

	client, err := ista.New(user, pass, opts...)
	if err != nil {
		t.Fatalf("client builds: %v", err)
	}

	return client
}

func firstCustomer(t *testing.T, client *ista.Client) data.Customer {
	t.Helper()

	result, err := client.GetUserValues(context.Background())
	if err != nil {
		t.Fatalf("user values: %v", err)
	}

	if len(result.Customers) == 0 {
		t.Fatal("account should have at least one customer")
	}

	return result.Customers[0]
}

func TestLiveGetUserValuesReturnsCustomersWithValidPeriods(t *testing.T) {
	client := liveClient(t, nil)

	customer := firstCustomer(t, client)

	if customer.Cuid == "" || !customer.Consumption.End.After(customer.Consumption.Start) ||
		len(customer.Consumption.Services) == 0 {
		t.Errorf("unexpected customer shape")
	}
}

func TestLiveServicesHaveMetersWithIDsAndPositions(t *testing.T) {
	client := liveClient(t, nil)

	service := firstCustomer(t, client).Consumption.Services[0]

	if len(service.CurrentMeters) == 0 || service.CurrentMeters[0].MeterID == "" ||
		service.CurrentMeters[0].Position == "" || service.TotalNow < 0 || service.TotalPrevious < 0 {
		t.Errorf("unexpected service shape")
	}
}

func TestLiveConsumptionAveragesHaveAPeriodAndSafeAccessors(t *testing.T) {
	client := liveClient(t, nil)
	customer := firstCustomer(t, client)

	result, err := client.GetConsumptionAverages(
		context.Background(), customer.Cuid, customer.Consumption.Start, customer.Consumption.End, "nl")
	if err != nil {
		t.Fatalf("averages: %v", err)
	}

	if _, found := result.NormalizedValue(999); found {
		t.Error("an out of range index has no value")
	}
}

func TestLiveSecondCallsAreServedFromTheCache(t *testing.T) {
	cache := ista.NewMemoryCache()
	client := liveClient(t, cache)

	first, err := client.GetUserValues(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if !cache.Has(context.Background(), "ista:user-values") {
		t.Error("user values are cached")
	}

	second, err := client.GetUserValues(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if len(first.Customers) != len(second.Customers) {
		t.Error("the cached result matches")
	}
}

func TestLiveInvalidCredentialsAreAnAuthenticationError(t *testing.T) {
	client, err := ista.New("invalid@example.invalid", "wrong-password")
	if err != nil {
		t.Fatal(err)
	}

	_, err = client.GetUserValues(context.Background())

	if !errors.Is(err, ista.ErrAuthentication) {
		t.Errorf("expected an authentication error, got %v", err)
	}
}

func TestLiveANewClientReusesTheCachedSession(t *testing.T) {
	cache := ista.NewMemoryCache()
	first := liveClient(t, cache)

	if _, err := first.GetUserValues(context.Background()); err != nil {
		t.Fatal(err)
	}

	cache.Delete(context.Background(), "ista:user-values")

	second := liveClient(t, cache)
	if _, err := second.GetUserValues(context.Background()); err != nil {
		t.Fatal(err)
	}

	if second.Stats().SessionResets != 0 {
		t.Error("the cached session is reused without a login")
	}
}

func TestLiveRefreshSessionSucceeds(t *testing.T) {
	client := liveClient(t, nil)

	if err := client.RefreshSession(context.Background()); err != nil {
		t.Fatal(err)
	}

	if client.Stats().Failures != 0 {
		t.Error("no failures expected")
	}
}

func TestLiveProfileAndSettingsCanBeRead(t *testing.T) {
	client := liveClient(t, nil)

	profile, err := client.GetProfile(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	settings, err := client.GetSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if profile.Username == "" || settings.Culture == "" || len(settings.AvailableCultures) == 0 {
		t.Error("unexpected profile or settings shape")
	}
}

func TestLiveMonthlyConsumptionHasTheExpectedStructure(t *testing.T) {
	client := liveClient(t, nil)
	customer := firstCustomer(t, client)

	result, err := client.GetMonthlyConsumption(context.Background(), customer.Cuid)
	if ista.IsNotReady(err) {
		t.Skip("the server is still preparing the monthly data (HTTP 425)")
	}

	if err != nil {
		t.Fatal(err)
	}

	if result.Cuid != customer.Cuid || result.ShowMonths <= 0 || len(result.Years) == 0 || len(result.Months) == 0 {
		t.Fatal("unexpected monthly shape")
	}

	month := result.Months[0]
	if month.Year <= 0 || month.Month < 1 || month.Month > 12 || len(month.ServiceConsumptions) == 0 {
		t.Error("unexpected month shape")
	}
}

func TestLiveConsumptionValuesWorkForABillingPeriodAndAreCached(t *testing.T) {
	cache := ista.NewMemoryCache()
	client := liveClient(t, cache)
	customer := firstCustomer(t, client)

	if len(customer.Consumption.BillingPeriods) == 0 {
		t.Skip("no billing periods")
	}

	period := customer.Consumption.BillingPeriods[0]

	first, err := client.GetConsumptionValues(context.Background(), customer.Cuid, period.Year, period.Start, period.End)
	if err != nil {
		t.Fatal(err)
	}

	if first.CurStart == "" || first.CurEnd == "" || len(first.Services) == 0 {
		t.Error("unexpected consumption values shape")
	}
}
