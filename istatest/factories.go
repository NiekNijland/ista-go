//nolint:mnd,goconst // fictional fixture values, not logic
package istatest

import (
	"time"

	"github.com/NiekNijland/ista-go/data"
)

func date(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// BillingPeriod returns a fictional billing period.
func BillingPeriod() data.BillingPeriod {
	return data.BillingPeriod{Year: 2024, Start: "01-01-2024", End: "31-12-2024", TotalAmount: 1250.50}
}

// BillingService returns a fictional billing service.
func BillingService() data.BillingService {
	return data.BillingService{ID: 1, Description: "Heating", MeterType: "HKV", Unit: "Units"}
}

// Meter returns a fictional meter.
func Meter() data.Meter {
	return data.Meter{
		MeterID:         "MTR-001",
		Position:        "Living Room",
		Value:           150,
		MeterNr:         12345,
		ArtNr:           11490,
		CalcFactor:      1.2,
		BeginValue:      100,
		EndValue:        250,
		RawValue:        148,
		CalculatedValue: 150,
		BeginDate:       "01-01-2024",
		EndDate:         "31-12-2024",
		ServiceID:       1,
		BillingPeriodID: 2024,
		RadiatorNumber:  1,
		Order:           1,
		Multiply:        1,
	}
}

func meterAt(id, position string, value int64) data.Meter {
	meter := Meter()
	meter.MeterID = id
	meter.Position = position
	meter.Value = value

	return meter
}

// ServiceComparison returns a fictional service comparison with two meters.
func ServiceComparison() data.ServiceComparison {
	return data.ServiceComparison{
		TotalNow:           250,
		TotalPrevious:      230,
		ID:                 1,
		TotalDiffPercent:   8,
		TotalWholePrevious: 280,
		CurrentMeters: []data.Meter{
			meterAt("MTR-001", "Living Room", 150),
			meterAt("MTR-002", "Bedroom", 100),
		},
		ComparisonMeters: []data.Meter{
			meterAt("MTR-001", "Living Room", 140),
			meterAt("MTR-002", "Bedroom", 90),
		},
	}
}

// ConsumptionPeriod returns a fictional consumption period.
func ConsumptionPeriod() data.ConsumptionPeriod {
	return data.ConsumptionPeriod{
		Start:           date(2024, time.January, 1),
		End:             date(2024, time.December, 31),
		Services:        []data.ServiceComparison{ServiceComparison()},
		CompStart:       "01-01-2023",
		CompEnd:         "31-12-2023",
		CurAverageTemp:  10.5,
		CompAverageTemp: 9.8,
		BillingServices: []data.BillingService{BillingService()},
		BillingPeriods:  []data.BillingPeriod{BillingPeriod()},
	}
}

// Customer returns a fictional customer.
func Customer() data.Customer {
	return data.Customer{
		Cuid:        "CUST-12345",
		Consumption: ConsumptionPeriod(),
		Address:     "Teststraat 42",
		Zip:         "1234 AB",
		City:        "Amsterdam",
		DateStart:   "01-01-2020",
	}
}

// UserValuesResult returns a fictional user values result with one customer.
func UserValuesResult() data.UserValuesResult {
	return data.UserValuesResult{Customers: []data.Customer{Customer()}, DisplayName: "John Doe"}
}

// ConsumptionAverageResult returns a fictional averages result.
func ConsumptionAverageResult() data.ConsumptionAverageResult {
	return data.ConsumptionAverageResult{
		Averages: []map[string]any{
			{"BillingServiceId": int64(901), "NormalizedValue": 116.732, "DecPos": int64(3)},
			{"BillingServiceId": int64(1), "NormalizedValue": int64(915), "DecPos": int64(0)},
		},
		CurStart: "01-01-2024",
		CurEnd:   "31-12-2024",
	}
}

// ConsumptionValuesResult returns a fictional consumption values result.
func ConsumptionValuesResult() data.ConsumptionValuesResult {
	return data.ConsumptionValuesResult{
		CurStart: "01-01-2025",
		CurEnd:   "31-12-2025",
		Services: []data.ServiceComparison{ServiceComparison()},
	}
}

// MonthlyDeviceConsumption returns a fictional device reading.
func MonthlyDeviceConsumption() data.MonthlyDeviceConsumption {
	return data.MonthlyDeviceConsumption{
		ID:              1_789_316,
		Output:          1,
		ArtNr:           11490,
		SerialNr:        918_564_311,
		StartDate:       "2026-03-01T00:00:00",
		EndDate:         "2026-03-07T00:00:00",
		EndValue:        8,
		RawValue:        8,
		CalculatedValue: 8,
		Value:           8,
		ProgJump:        "9998-12-31T00:00:00",
		Active:          "2020-03-02T00:00:00",
		RoomDescription: "Hal",
	}
}

// MonthlyServiceConsumption returns a fictional service consumption of one month.
func MonthlyServiceConsumption() data.MonthlyServiceConsumption {
	return data.MonthlyServiceConsumption{
		ServiceID:          1,
		TotalConsumption:   8,
		BuildingAverage:    36,
		DeviceConsumptions: []data.MonthlyDeviceConsumption{MonthlyDeviceConsumption()},
	}
}

// MonthlyConsumption returns a fictional month.
func MonthlyConsumption() data.MonthlyConsumption {
	return data.MonthlyConsumption{
		Year:                2026,
		Month:               3,
		AverageTemperature:  8.9,
		CuToken:             "token-2026-03",
		ServiceConsumptions: []data.MonthlyServiceConsumption{MonthlyServiceConsumption()},
	}
}

// MonthlyConsumptionResult returns a fictional, complete monthly history.
func MonthlyConsumptionResult() data.MonthlyConsumptionResult {
	return data.MonthlyConsumptionResult{
		Cuid:       "CUST-12345",
		StartDate:  "2023-04-26T00:00:00",
		EndDate:    "2026-03-07T00:00:00",
		ShowMonths: 36,
		HasMonths:  36,
		Years:      []int64{2026, 2025, 2024},
		Months:     []data.MonthlyConsumption{MonthlyConsumption()},
	}
}

// Profile returns a fictional profile.
func Profile() data.Profile {
	return data.Profile{
		GivenName:          "Jan",
		FamilyName:         "Jansen",
		Username:           "jan.jansen",
		Email:              "jan.jansen@example.invalid",
		Phone:              "0612345678",
		PreviousVisit:      "01-01-2026 12:00",
		AccountLastChanged: "01-01-2025 12:00",
	}
}

// Settings returns fictional settings with two cultures.
func Settings() data.Settings {
	return data.Settings{
		Culture: "nl-NL",
		AvailableCultures: []data.Culture{
			{Code: "nl-NL", Name: "Nederlands (Nederland) (nl-NL)"},
			{Code: "en-US", Name: "English (United States) (en-US)"},
		},
	}
}
