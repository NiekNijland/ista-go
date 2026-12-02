package data

import "github.com/NiekNijland/ista-go/internal/jsonval"

// MonthlyDeviceConsumption is the reading of one device in one month.
type MonthlyDeviceConsumption struct {
	ID              int64
	Output          int64
	ArtNr           int64
	SerialNr        int64
	StartDate       string
	StartValue      float64
	EndDate         string
	EndValue        float64
	RawValue        float64
	CalculatedValue float64
	Value           int64
	ProgJump        string
	Active          string
	RoomDescription string
}

// MonthlyDeviceConsumptionFromValue hydrates the reading from the decoded portal JSON.
func MonthlyDeviceConsumptionFromValue(value any) MonthlyDeviceConsumption {
	fields := jsonval.Of(value)

	return MonthlyDeviceConsumption{
		ID:              fields.Int("Id"),
		Output:          fields.Int("Output"),
		ArtNr:           fields.Int("ArtNr"),
		SerialNr:        fields.Int("SerialNr"),
		StartDate:       fields.String("SDate"),
		StartValue:      fields.Float("SValue"),
		EndDate:         fields.String("EDate"),
		EndValue:        fields.Float("EValue"),
		RawValue:        fields.Float("CValue"),
		CalculatedValue: fields.Float("CCValue"),
		Value:           fields.Int("CCDValue"),
		ProgJump:        fields.String("ProgJump"),
		Active:          fields.String("Active"),
		RoomDescription: fields.String("RoomDescr"),
	}
}

// ToValue serialises the reading to the portal JSON shape.
func (d MonthlyDeviceConsumption) ToValue() map[string]any {
	return map[string]any{
		"Id":        d.ID,
		"Output":    d.Output,
		"ArtNr":     d.ArtNr,
		"SerialNr":  d.SerialNr,
		"SDate":     d.StartDate,
		"SValue":    d.StartValue,
		"EDate":     d.EndDate,
		"EValue":    d.EndValue,
		"CValue":    d.RawValue,
		"CCValue":   d.CalculatedValue,
		"CCDValue":  d.Value,
		"ProgJump":  d.ProgJump,
		"Active":    d.Active,
		"RoomDescr": d.RoomDescription,
	}
}

// MonthlyServiceConsumption is the consumption of one billing service in one month.
type MonthlyServiceConsumption struct {
	ServiceID          int64
	TotalConsumption   int64
	BuildingAverage    int64
	HasApproximation   bool
	DeviceConsumptions []MonthlyDeviceConsumption
}

// MonthlyServiceConsumptionFromValue hydrates the service consumption from the decoded portal
// JSON. The portal spells the building average key "BuldingAverage".
func MonthlyServiceConsumptionFromValue(value any) MonthlyServiceConsumption {
	fields := jsonval.Of(value)

	return MonthlyServiceConsumption{
		ServiceID:          fields.Int("ServiceId"),
		TotalConsumption:   fields.Int("TotalConsumption"),
		BuildingAverage:    fields.Int("BuldingAverage"),
		HasApproximation:   fields.Bool("HasApproximation"),
		DeviceConsumptions: hydrateAll(fields.Objects("DeviceConsumptions"), MonthlyDeviceConsumptionFromValue),
	}
}

// ToValue serialises the service consumption to the portal JSON shape.
func (s MonthlyServiceConsumption) ToValue() map[string]any {
	return map[string]any{
		"ServiceId":          s.ServiceID,
		"TotalConsumption":   s.TotalConsumption,
		"BuldingAverage":     s.BuildingAverage,
		"HasApproximation":   s.HasApproximation,
		"DeviceConsumptions": toValues(s.DeviceConsumptions),
	}
}

// MonthlyConsumption is one month of the history.
type MonthlyConsumption struct {
	Year                int64
	Month               int64
	AverageTemperature  float64
	CuToken             string
	ServiceConsumptions []MonthlyServiceConsumption
}

// MonthlyConsumptionFromValue hydrates the month from the decoded portal JSON.
func MonthlyConsumptionFromValue(value any) MonthlyConsumption {
	fields := jsonval.Of(value)

	return MonthlyConsumption{
		Year:                fields.Int("y"),
		Month:               fields.Int("m"),
		AverageTemperature:  fields.Float("at"),
		CuToken:             fields.String("CuToken"),
		ServiceConsumptions: hydrateAll(fields.Objects("ServiceConsumptions"), MonthlyServiceConsumptionFromValue),
	}
}

// ToValue serialises the month to the portal JSON shape.
func (c MonthlyConsumption) ToValue() map[string]any {
	return map[string]any{
		"y":                   c.Year,
		"m":                   c.Month,
		"at":                  c.AverageTemperature,
		"CuToken":             c.CuToken,
		"ServiceConsumptions": toValues(c.ServiceConsumptions),
	}
}

// MonthlyConsumptionResult is the month-by-month history of a customer.
type MonthlyConsumptionResult struct {
	Cuid      string
	StartDate string
	EndDate   string
	// ShowMonths is the number of months the portal intends to show.
	ShowMonths int64
	// HasMonths is the number of months delivered so far.
	HasMonths int64
	Years     []int64
	Months    []MonthlyConsumption
}

// MonthlyConsumptionResultFromValue hydrates the result from the decoded portal JSON.
func MonthlyConsumptionResultFromValue(value any) MonthlyConsumptionResult {
	fields := jsonval.Of(value)

	return MonthlyConsumptionResult{
		Cuid:       fields.String("cuid"),
		StartDate:  fields.String("sd"),
		EndDate:    fields.String("ed"),
		ShowMonths: fields.Int("sh"),
		HasMonths:  fields.Int("hs"),
		Years:      fields.Ints("ys"),
		Months:     hydrateAll(fields.Objects("mc"), MonthlyConsumptionFromValue),
	}
}

// ToValue serialises the result to the portal JSON shape.
func (r MonthlyConsumptionResult) ToValue() map[string]any {
	years := make([]any, 0, len(r.Years))
	for _, year := range r.Years {
		years = append(years, year)
	}

	return map[string]any{
		"cuid": r.Cuid,
		"sd":   r.StartDate,
		"ed":   r.EndDate,
		"sh":   r.ShowMonths,
		"hs":   r.HasMonths,
		"ys":   years,
		"mc":   toValues(r.Months),
	}
}

// IsComplete reports whether the portal delivered every month it intends to show.
func (r MonthlyConsumptionResult) IsComplete() bool {
	return r.HasMonths >= r.ShowMonths
}
