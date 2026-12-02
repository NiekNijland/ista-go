package data_test

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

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

func jsonFixture(t *testing.T, name string) any {
	t.Helper()

	content, err := fs.ReadFile(os.DirFS(filepath.Join("..", "testdata")), name)
	noError(t, err)

	return decode(t, string(content))
}

func decode(t *testing.T, text string) any {
	t.Helper()

	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.UseNumber()

	var value any
	noError(t, decoder.Decode(&value))

	return value
}

func date(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

func TestUserValuesFixtureRoundTripsThroughToValue(t *testing.T) {
	t.Parallel()

	result, err := data.UserValuesResultFromValue(jsonFixture(t, "user-values.json"))
	noError(t, err)

	again, err := data.UserValuesResultFromValue(result.ToValue())
	noError(t, err)

	deepEqual(t, result, again)
	equal(t, result.DisplayName, "John Doe")
	equal(t, len(result.Customers[0].Consumption.BillingPeriods), 2)
	equal(t, len(result.Customers[0].Consumption.BillingServices), 2)
	equal(t, result.Customers[0].Consumption.Start, date(2024, time.January, 1))
	equal(t, result.Customers[0].Consumption.End, date(2024, time.December, 31))
}

func TestToValueUsesThePortalKeys(t *testing.T) {
	t.Parallel()

	result, err := data.UserValuesResultFromValue(jsonFixture(t, "user-values.json"))
	noError(t, err)

	customers, _ := result.ToValue()["Cus"].([]any)
	customer, _ := customers[0].(map[string]any)
	consumption, _ := customer["curConsumption"].(map[string]any)
	services, _ := consumption["ServicesComp"].([]any)
	service, _ := services[0].(map[string]any)
	meters, _ := service["CurMeters"].([]any)
	meter, _ := meters[0].(map[string]any)

	equal(t, consumption["CurStart"], any("01-01-2024"))
	_, hasValue := meter["CCDValue"]
	equal(t, hasValue, true)
}

func TestConsumptionValuesFixtureRoundTrips(t *testing.T) {
	t.Parallel()

	result := data.ConsumptionValuesResultFromValue(jsonFixture(t, "consumption-values.json"))

	deepEqual(t, data.ConsumptionValuesResultFromValue(result.ToValue()), result)
	equal(t, result.Services[0].CurrentMeters[0].BeginValue, 250)
	equal(t, result.Services[0].CurrentMeters[0].CalcFactor, 1.2)
}

func TestMonthlyFixtureRoundTrips(t *testing.T) {
	t.Parallel()

	result := data.MonthlyConsumptionResultFromValue(jsonFixture(t, "month-values.json"))

	deepEqual(t, data.MonthlyConsumptionResultFromValue(result.ToValue()), result)
	equal(t, result.IsComplete(), true)
	deepEqual(t, result.Years, []int64{2026, 2025, 2024})
	equal(t, result.Months[0].ServiceConsumptions[0].DeviceConsumptions[0].RoomDescription, "Hal")
}

func TestAveragesFixtureRoundTrips(t *testing.T) {
	t.Parallel()

	result := data.ConsumptionAverageResultFromValue(jsonFixture(t, "consumption-averages.json"))

	deepEqual(t, data.ConsumptionAverageResultFromValue(result.ToValue()), result)
	equal(t, result.CurEnd, "03-07-2026")

	first, found := result.NormalizedValue(0)
	equal(t, found, true)
	equal(t, first, 116)

	_, found = result.NormalizedValue(5)
	equal(t, found, false)

	_, found = result.NormalizedValue(-1)
	equal(t, found, false)

	byService, found := result.NormalizedValueForService(901)
	equal(t, found, true)
	equal(t, byService, 116.732)
}

func TestAveragesWithoutNormalizedValueYieldNothing(t *testing.T) {
	t.Parallel()

	result := data.ConsumptionAverageResultFromValue(decode(t,
		`{"Averages": [{"BillingServiceId": 1, "NormalizedValue": null}, {"BillingServiceId": 2}]}`))

	for index := range 2 {
		_, found := result.NormalizedValue(index)
		equal(t, found, false)
	}

	for _, service := range []int64{1, 2} {
		_, found := result.NormalizedValueForService(service)
		equal(t, found, false)
	}
}

func TestMissingAndMistypedFieldsFallBackToDefaults(t *testing.T) {
	t.Parallel()

	meter := data.MeterFromValue(decode(t, `{
		"MeterId": 77, "Position": null, "CCDValue": "12abc", "CalcFactor": "1.5",
		"Order": true, "BsDate": ["array"]}`))

	equal(t, meter.MeterID, "77")
	equal(t, meter.Position, "")
	equal(t, meter.Value, 12)
	equal(t, meter.CalcFactor, 1.5)
	equal(t, meter.Order, 1)
	equal(t, meter.BeginDate, "Array")
	equal(t, meter.MeterNr, 0)
	deepEqual(t, data.MeterFromValue(decode(t, "3")), data.Meter{})
}

func TestNonObjectListEntriesAreSkipped(t *testing.T) {
	t.Parallel()

	comparison := data.ServiceComparisonFromValue(decode(t,
		`{"TotalNow": 5, "CurMeters": [1, {"MeterId": "a"}, "x", null], "CompMeters": "not a list"}`))

	equal(t, comparison.TotalNow, 5)
	equal(t, len(comparison.CurrentMeters), 1)
	equal(t, len(comparison.ComparisonMeters), 0)
}

func TestConsumptionPeriodRequiresParsableDates(t *testing.T) {
	t.Parallel()

	_, err := data.ConsumptionPeriodFromValue(decode(t, `{"CurStart": "01-01-2024"}`))

	var dateError *data.ParseDateError
	equal(t, errors.As(err, &dateError), true)
	equal(t, err.Error(), "Failed to parse date ''. Expected format: dd-mm-YYYY.")
}

func TestConsumptionPeriodAcceptsUnpaddedDates(t *testing.T) {
	t.Parallel()

	period, err := data.ConsumptionPeriodFromValue(decode(t, `{"CurStart": "1-2-2024", "CurEnd": "29-02-2024"}`))
	noError(t, err)

	equal(t, period.Start, date(2024, time.February, 1))
	equal(t, period.ToValue()["CurStart"], any("01-02-2024"))
}

func TestCustomerWithoutConsumptionIsAnError(t *testing.T) {
	t.Parallel()

	_, err := data.CustomerFromValue(decode(t, `{"Cuid": "c"}`))
	equal(t, err != nil, true)

	_, err = data.CustomerFromValue(decode(t, `3`))
	equal(t, err != nil, true)
}

func TestBillingValuesRoundTrip(t *testing.T) {
	t.Parallel()

	service := data.BillingServiceFromValue(decode(t, `{"Id": "3", "Description": "Water", "MeterType": "WM", "Unit": "m3"}`))
	period := data.BillingPeriodFromValue(decode(t, `{"y": 2025, "s": "a", "e": "b", "ta": "12.5"}`))

	equal(t, service.ID, 3)
	deepEqual(t, data.BillingServiceFromValue(service.ToValue()), service)
	equal(t, period.TotalAmount, 12.5)
	deepEqual(t, data.BillingPeriodFromValue(period.ToValue()), period)
}

func TestMonthlyValuesKeepThePortalSpellingOfBuildingAverage(t *testing.T) {
	t.Parallel()

	service := data.MonthlyServiceConsumptionFromValue(decode(t,
		`{"ServiceId": 1, "TotalConsumption": 8, "BuldingAverage": 36, "HasApproximation": 1}`))

	equal(t, service.BuildingAverage, 36)
	equal(t, service.HasApproximation, true)
	equal(t, service.ToValue()["BuldingAverage"], any(int64(36)))
}

func TestMonthlyYearsOnlyKeepIntegers(t *testing.T) {
	t.Parallel()

	result := data.MonthlyConsumptionResultFromValue(decode(t, `{"ys": [2026, "2025", 2024, 2023.5], "sh": 2, "hs": 1}`))

	deepEqual(t, result.Years, []int64{2026, 2024})
	equal(t, result.IsComplete(), false)
}

func TestProfileSettingsAndCultureRoundTrip(t *testing.T) {
	t.Parallel()

	profile := istatest.Profile()
	settings := istatest.Settings()

	deepEqual(t, data.ProfileFromValue(profile.ToValue()), profile)
	deepEqual(t, data.SettingsFromValue(settings.ToValue()), settings)
	deepEqual(t, data.CultureFromValue(decode(t, `{"code": "fr-FR", "name": "Francais"}`)),
		data.Culture{Code: "fr-FR", Name: "Francais"})
	deepEqual(t, data.Culture{Code: "a", Name: "b"}.ToValue(), map[string]any{"code": "a", "name": "b"})
}

func roundTrip[T any](t *testing.T, value T) T {
	t.Helper()

	encoded, err := json.Marshal(value)
	noError(t, err)

	var decoded T
	noError(t, json.Unmarshal(encoded, &decoded))

	return decoded
}

func marshaled(t *testing.T, value any) string {
	t.Helper()

	encoded, err := json.Marshal(value)
	noError(t, err)

	return string(encoded)
}

func TestTypesSerialiseThroughEncodingJSON(t *testing.T) {
	t.Parallel()

	deepEqual(t, roundTrip(t, istatest.UserValuesResult()), istatest.UserValuesResult())
	deepEqual(t, roundTrip(t, istatest.Customer()), istatest.Customer())
	deepEqual(t, roundTrip(t, istatest.ConsumptionPeriod()), istatest.ConsumptionPeriod())
	deepEqual(t, roundTrip(t, istatest.Meter()), istatest.Meter())
	deepEqual(t, roundTrip(t, istatest.BillingPeriod()), istatest.BillingPeriod())
	deepEqual(t, roundTrip(t, istatest.BillingService()), istatest.BillingService())
	deepEqual(t, roundTrip(t, istatest.ServiceComparison()), istatest.ServiceComparison())
	deepEqual(t, marshaled(t, roundTrip(t, istatest.ConsumptionAverageResult())),
		marshaled(t, istatest.ConsumptionAverageResult()))
	deepEqual(t, roundTrip(t, istatest.ConsumptionValuesResult()), istatest.ConsumptionValuesResult())
	deepEqual(t, roundTrip(t, istatest.MonthlyDeviceConsumption()), istatest.MonthlyDeviceConsumption())
	deepEqual(t, roundTrip(t, istatest.MonthlyServiceConsumption()), istatest.MonthlyServiceConsumption())
	deepEqual(t, roundTrip(t, istatest.MonthlyConsumption()), istatest.MonthlyConsumption())
	deepEqual(t, roundTrip(t, istatest.MonthlyConsumptionResult()), istatest.MonthlyConsumptionResult())
	deepEqual(t, roundTrip(t, istatest.Profile()), istatest.Profile())
	deepEqual(t, roundTrip(t, istatest.Settings()), istatest.Settings())
	deepEqual(t, roundTrip(t, data.Culture{Code: "a", Name: "b"}), data.Culture{Code: "a", Name: "b"})
}

func TestUnmarshalRejectsInvalidInput(t *testing.T) {
	t.Parallel()

	var customer data.Customer
	equal(t, json.Unmarshal([]byte(`{"Cuid": "c"}`), &customer) != nil, true)

	var period data.ConsumptionPeriod
	equal(t, json.Unmarshal([]byte(`{}`), &period) != nil, true)

	var result data.UserValuesResult
	equal(t, json.Unmarshal([]byte(`{"Cus": [{}]}`), &result) != nil, true)

	var meter data.Meter
	equal(t, json.Unmarshal([]byte(`{"a":1} {"b":2}`), &meter) != nil, true)
	equal(t, json.Unmarshal([]byte(`{`), &meter) != nil, true)
}

func TestFromValueAcceptsGoNativeNumbers(t *testing.T) {
	t.Parallel()

	meter := data.MeterFromValue(map[string]any{
		"CCDValue": 3, "MeterNr": int64(4), "CalcFactor": 1.5, "Order": true, "MeterId": json.Number("1.50"),
		"Position": json.Number("12"), "ArtNr": json.Number("1.9e2"), "Reduction": json.Number("18446744073709551615"),
	})

	equal(t, meter.Value, 3)
	equal(t, meter.MeterNr, 4)
	equal(t, meter.CalcFactor, 1.5)
	equal(t, meter.MeterID, "1.5")
	equal(t, meter.Position, "12")
	equal(t, meter.ArtNr, 190)
	equal(t, meter.Reduction, -1)
}
