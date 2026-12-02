package data_test

import (
	"encoding/json"
	"testing"

	"github.com/NiekNijland/ista-go/data"
)

func FuzzUnmarshal(f *testing.F) {
	for _, seed := range []string{
		``, `{}`, `{"Cus":[{"Cuid":"c","curConsumption":{"CurStart":"01-01-2024","CurEnd":"31-12-2024"}}]}`,
		`{"mc":[{"y":2026,"ServiceConsumptions":[{"DeviceConsumptions":[{}]}]}],"ys":[1,"2",3.5]}`,
		`[1,2]`, `{"Averages":[{"NormalizedValue":"1e400"}]}`,
	} {
		f.Add([]byte(seed))
	}

	f.Fuzz(func(_ *testing.T, content []byte) {
		var userValues data.UserValuesResult
		if json.Unmarshal(content, &userValues) == nil {
			_, _ = json.Marshal(userValues)
		}

		var monthly data.MonthlyConsumptionResult
		if json.Unmarshal(content, &monthly) == nil {
			monthly.IsComplete()
		}

		var averages data.ConsumptionAverageResult
		if json.Unmarshal(content, &averages) == nil {
			averages.NormalizedValue(0)
			averages.NormalizedValueForService(1)
		}

		var values data.ConsumptionValuesResult
		_ = json.Unmarshal(content, &values)

		var profile data.Profile
		_ = json.Unmarshal(content, &profile)

		var settings data.Settings
		_ = json.Unmarshal(content, &settings)
	})
}
