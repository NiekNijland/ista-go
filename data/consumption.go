package data

import "github.com/NiekNijland/ista-go/internal/jsonval"

// ConsumptionAverageResult is the normalised building average ("gebouw gemiddelde") per billing
// service.
type ConsumptionAverageResult struct {
	// Averages holds the raw entries of the portal.
	Averages []map[string]any
	// CurStart is the start of the current period as the portal writes it.
	CurStart string
	// CurEnd is the end of the current period as the portal writes it.
	CurEnd string
}

// ConsumptionAverageResultFromValue hydrates the result from the decoded portal JSON.
func ConsumptionAverageResultFromValue(value any) ConsumptionAverageResult {
	fields := jsonval.Of(value)

	return ConsumptionAverageResult{
		Averages: fields.Objects("Averages"),
		CurStart: fields.String(keyCurStart),
		CurEnd:   fields.String(keyCurEnd),
	}
}

// ToValue serialises the result to the portal JSON shape.
func (r ConsumptionAverageResult) ToValue() map[string]any {
	averages := make([]any, 0, len(r.Averages))
	for index := range r.Averages {
		averages = append(averages, r.Averages[index])
	}

	return map[string]any{
		keyCurStart: r.CurStart,
		keyCurEnd:   r.CurEnd,
		"Averages":  averages,
	}
}

// NormalizedValue returns the normalised value of the entry at index, cast to an integer.
func (r ConsumptionAverageResult) NormalizedValue(index int) (int64, bool) {
	if index < 0 || index >= len(r.Averages) {
		return 0, false
	}

	value := r.Averages[index]["NormalizedValue"]
	if value == nil {
		return 0, false
	}

	return jsonval.CastInt(value), true
}

// NormalizedValueForService returns the normalised value of the first entry of the billing
// service that has one.
func (r ConsumptionAverageResult) NormalizedValueForService(billingServiceID int64) (float64, bool) {
	for _, entry := range r.Averages {
		if jsonval.CastInt(entry["BillingServiceId"]) != billingServiceID {
			continue
		}

		if value := entry["NormalizedValue"]; value != nil {
			return jsonval.CastFloat(value), true
		}
	}

	return 0, false
}

// ConsumptionValuesResult is the consumption of one billing period.
type ConsumptionValuesResult struct {
	// CurStart is the start of the period as the portal writes it.
	CurStart string
	// CurEnd is the end of the period as the portal writes it.
	CurEnd string
	// Services holds the consumption per billing service.
	Services []ServiceComparison
}

// ConsumptionValuesResultFromValue hydrates the result from the decoded portal JSON.
func ConsumptionValuesResultFromValue(value any) ConsumptionValuesResult {
	fields := jsonval.Of(value)
	return ConsumptionValuesResult{
		CurStart: fields.String(keyCurStart),
		CurEnd:   fields.String(keyCurEnd),
		Services: hydrateAll(fields.Objects("ServicesComp"), ServiceComparisonFromValue),
	}
}

// ToValue serialises the result to the portal JSON shape.
func (r ConsumptionValuesResult) ToValue() map[string]any {
	return map[string]any{
		keyCurStart:    r.CurStart,
		keyCurEnd:      r.CurEnd,
		"ServicesComp": toValues(r.Services),
	}
}
