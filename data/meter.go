package data

import "github.com/NiekNijland/ista-go/internal/jsonval"

// Meter is a single meter reading with all technical fields.
type Meter struct {
	MeterID             string
	Position            string
	Value               int64
	MeterNr             int64
	ArtNr               int64
	CalcFactor          float64
	Reduction           int64
	BeginValue          int64
	EndValue            int64
	RawValue            int64
	CalculatedValue     int64
	BeginDate           string
	EndDate             string
	ServiceID           int64
	BillingPeriodID     int64
	RadiatorNumber      int64
	Order               int64
	TransferLoss        int64
	Multiply            int64
	DecimalPositions    int64
	EstimatedStartValue int64
	EstimatedEndValue   int64
}

// MeterFromValue hydrates the meter from the decoded portal JSON.
func MeterFromValue(value any) Meter {
	fields := jsonval.Of(value)

	return Meter{
		MeterID:             fields.String("MeterId"),
		Position:            fields.String("Position"),
		Value:               fields.Int("CCDValue"),
		MeterNr:             fields.Int("MeterNr"),
		ArtNr:               fields.Int("ArtNr"),
		CalcFactor:          fields.Float("CalcFactor"),
		Reduction:           fields.Int("Reduction"),
		BeginValue:          fields.Int("BeginValue"),
		EndValue:            fields.Int("EndValue"),
		RawValue:            fields.Int("CValue"),
		CalculatedValue:     fields.Int("CCValue"),
		BeginDate:           fields.String("BsDate"),
		EndDate:             fields.String("EsDate"),
		ServiceID:           fields.Int("serviceId"),
		BillingPeriodID:     fields.Int("BillingPeriodId"),
		RadiatorNumber:      fields.Int("RadNr"),
		Order:               fields.Int("Order"),
		TransferLoss:        fields.Int("TransferLoss"),
		Multiply:            fields.Int("Multiply"),
		DecimalPositions:    fields.Int("DecPos"),
		EstimatedStartValue: fields.Int("SValR"),
		EstimatedEndValue:   fields.Int("EvalR"),
	}
}

// ToValue serialises the meter to the portal JSON shape.
func (m Meter) ToValue() map[string]any {
	return map[string]any{
		"MeterId":         m.MeterID,
		"serviceId":       m.ServiceID,
		"BillingPeriodId": m.BillingPeriodID,
		"RadNr":           m.RadiatorNumber,
		"Order":           m.Order,
		"Position":        m.Position,
		"ArtNr":           m.ArtNr,
		"MeterNr":         m.MeterNr,
		"TransferLoss":    m.TransferLoss,
		"Multiply":        m.Multiply,
		"Reduction":       m.Reduction,
		"CalcFactor":      m.CalcFactor,
		"BsDate":          m.BeginDate,
		"BeginValue":      m.BeginValue,
		"EsDate":          m.EndDate,
		"EndValue":        m.EndValue,
		"CValue":          m.RawValue,
		"CCValue":         m.CalculatedValue,
		"CCDValue":        m.Value,
		"DecPos":          m.DecimalPositions,
		"SValR":           m.EstimatedStartValue,
		"EvalR":           m.EstimatedEndValue,
	}
}

// ServiceComparison compares the current period with the previous one for one billing service.
type ServiceComparison struct {
	TotalNow           int64
	TotalPrevious      int64
	ID                 int64
	DecimalPositions   int64
	TotalDiffPercent   int64
	TotalWholePrevious int64
	CurrentMeters      []Meter
	ComparisonMeters   []Meter
}

// ServiceComparisonFromValue hydrates the comparison from the decoded portal JSON.
func ServiceComparisonFromValue(value any) ServiceComparison {
	fields := jsonval.Of(value)

	return ServiceComparison{
		TotalNow:           fields.Int("TotalNow"),
		TotalPrevious:      fields.Int("TotalPrevious"),
		ID:                 fields.Int("Id"),
		DecimalPositions:   fields.Int("DecPos"),
		TotalDiffPercent:   fields.Int("TotalDiffperc"),
		TotalWholePrevious: fields.Int("TotalWholePrevious"),
		CurrentMeters:      hydrateAll(fields.Objects("CurMeters"), MeterFromValue),
		ComparisonMeters:   hydrateAll(fields.Objects("CompMeters"), MeterFromValue),
	}
}

// ToValue serialises the comparison to the portal JSON shape.
func (c ServiceComparison) ToValue() map[string]any {
	return map[string]any{
		"Id":                 c.ID,
		"DecPos":             c.DecimalPositions,
		"TotalNow":           c.TotalNow,
		"TotalPrevious":      c.TotalPrevious,
		"TotalDiffperc":      c.TotalDiffPercent,
		"TotalWholePrevious": c.TotalWholePrevious,
		"CurMeters":          toValues(c.CurrentMeters),
		"CompMeters":         toValues(c.ComparisonMeters),
	}
}
