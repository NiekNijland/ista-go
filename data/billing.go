package data

import (
	"github.com/NiekNijland/ista-go/internal/jsonval"
)

// BillingService is the definition of a billing service, for example heating or hot water.
type BillingService struct {
	// ID is the service id.
	ID int64
	// Description is a human readable description.
	Description string
	// MeterType is the meter type, for example HKV.
	MeterType string
	// Unit is the unit of the readings.
	Unit string
}

// BillingServiceFromValue hydrates the service from the decoded portal JSON.
func BillingServiceFromValue(value any) BillingService {
	fields := jsonval.Of(value)

	return BillingService{
		ID:          fields.Int("Id"),
		Description: fields.String("Description"),
		MeterType:   fields.String("MeterType"),
		Unit:        fields.String("Unit"),
	}
}

// ToValue serialises the service to the portal JSON shape.
func (s BillingService) ToValue() map[string]any {
	return map[string]any{
		"Id":          s.ID,
		"Description": s.Description,
		"MeterType":   s.MeterType,
		"Unit":        s.Unit,
	}
}

// BillingPeriod is one billing year of a customer.
type BillingPeriod struct {
	// Year is the billing year.
	Year int64
	// Start is the start of the period as the portal writes it.
	Start string
	// End is the end of the period as the portal writes it.
	End string
	// TotalAmount is the total amount of the period.
	TotalAmount float64
}

// BillingPeriodFromValue hydrates the period from the decoded portal JSON.
func BillingPeriodFromValue(value any) BillingPeriod {
	fields := jsonval.Of(value)

	return BillingPeriod{
		Year:        fields.Int("y"),
		Start:       fields.String("s"),
		End:         fields.String("e"),
		TotalAmount: fields.Float("ta"),
	}
}

// ToValue serialises the period to the portal JSON shape.
func (p BillingPeriod) ToValue() map[string]any {
	return map[string]any{
		"y":  p.Year,
		"s":  p.Start,
		"e":  p.End,
		"ta": p.TotalAmount,
	}
}
