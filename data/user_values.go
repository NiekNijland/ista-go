package data

import (
	"time"

	"github.com/NiekNijland/ista-go/internal/jsonval"
)

const (
	dayFirstLayout       = "2-1-2006"
	dayFirstPaddedLayout = "02-01-2006"
)

// ParseDateError reports a period date that is not in the dd-mm-yyyy format.
type ParseDateError struct {
	// Text is the text that failed to parse.
	Text string
}

// Error implements the error interface.
func (e *ParseDateError) Error() string {
	return "Failed to parse date '" + e.Text + "'. Expected format: dd-mm-YYYY."
}

// ConsumptionPeriod is a billing period with services, meters and temperatures.
type ConsumptionPeriod struct {
	// Start is the first day of the current period.
	Start time.Time
	// End is the last day of the current period.
	End time.Time
	// Services holds the comparison per billing service.
	Services []ServiceComparison
	// CompStart is the start of the comparison period as the portal writes it.
	CompStart string
	// CompEnd is the end of the comparison period as the portal writes it.
	CompEnd string
	// CurAverageTemp is the average temperature of the current period.
	CurAverageTemp float64
	// CompAverageTemp is the average temperature of the comparison period.
	CompAverageTemp float64
	// BillingServices defines the services of the customer.
	BillingServices []BillingService
	// BillingPeriods lists the billing years of the customer.
	BillingPeriods []BillingPeriod
}

func parseDate(text string) (time.Time, error) {
	parsed, err := time.Parse(dayFirstLayout, text)
	if err != nil {
		return time.Time{}, &ParseDateError{Text: text}
	}

	return parsed, nil
}

// ConsumptionPeriodFromValue hydrates the period from the decoded portal JSON. It fails when
// CurStart or CurEnd is not a dd-mm-yyyy date.
func ConsumptionPeriodFromValue(value any) (ConsumptionPeriod, error) {
	fields := jsonval.Of(value)

	start, err := parseDate(fields.String(keyCurStart))
	if err != nil {
		return ConsumptionPeriod{}, err
	}

	end, err := parseDate(fields.String(keyCurEnd))
	if err != nil {
		return ConsumptionPeriod{}, err
	}

	period := ConsumptionPeriod{
		Start:           start,
		End:             end,
		CompStart:       fields.String("CompStart"),
		CompEnd:         fields.String("CompEnd"),
		CurAverageTemp:  fields.Float("CurAverageTemp"),
		CompAverageTemp: fields.Float("CompAverageTemp"),
	}

	period.Services = hydrateAll(fields.Objects("ServicesComp"), ServiceComparisonFromValue)
	period.BillingServices = hydrateAll(fields.Objects("Billingservices"), BillingServiceFromValue)
	period.BillingPeriods = hydrateAll(fields.Objects("BillingPeriods"), BillingPeriodFromValue)

	return period, nil
}

// ToValue serialises the period to the portal JSON shape.
func (p ConsumptionPeriod) ToValue() map[string]any {
	return map[string]any{
		keyCurStart:       p.Start.Format(dayFirstPaddedLayout),
		keyCurEnd:         p.End.Format(dayFirstPaddedLayout),
		"CompStart":       p.CompStart,
		"CompEnd":         p.CompEnd,
		"CurAverageTemp":  p.CurAverageTemp,
		"CompAverageTemp": p.CompAverageTemp,
		"Billingservices": toValues(p.BillingServices),
		"BillingPeriods":  toValues(p.BillingPeriods),
		"ServicesComp":    toValues(p.Services),
	}
}

// Customer is a dwelling with its address and consumption data.
type Customer struct {
	// Cuid is the customer id, as the portal calls it.
	Cuid string
	// Consumption is the current consumption period.
	Consumption ConsumptionPeriod
	// Address is the street address.
	Address string
	// Zip is the postal code.
	Zip string
	// City is the city.
	City string
	// DateStart is the start date of the contract as the portal writes it.
	DateStart string
}

// CustomerFromValue hydrates the customer from the decoded portal JSON. It fails when the
// consumption period has no parsable dates.
func CustomerFromValue(value any) (Customer, error) {
	fields := jsonval.Of(value)

	var consumption any
	if object, ok := value.(jsonval.Obj); ok {
		consumption = object["curConsumption"]
	}

	period, err := ConsumptionPeriodFromValue(consumption)
	if err != nil {
		return Customer{}, err
	}

	return Customer{
		Cuid:        fields.String("Cuid"),
		Consumption: period,
		Address:     fields.String(keyAddress),
		Zip:         fields.String("Zip"),
		City:        fields.String("City"),
		DateStart:   fields.String("DateStart"),
	}, nil
}

// ToValue serialises the customer to the portal JSON shape.
func (c Customer) ToValue() map[string]any {
	return map[string]any{
		"Cuid":           c.Cuid,
		keyAddress:       c.Address,
		"Zip":            c.Zip,
		"City":           c.City,
		"DateStart":      c.DateStart,
		"curConsumption": c.Consumption.ToValue(),
	}
}

// UserValuesResult is the top-level response with the customers of the account.
type UserValuesResult struct {
	// Customers lists the dwellings of the account.
	Customers []Customer
	// DisplayName is the display name of the account.
	DisplayName string
	// UserKey is the user key of the account.
	UserKey string
}

// UserValuesResultFromValue hydrates the result from the decoded portal JSON. It fails when a
// customer has no parsable period dates.
func UserValuesResultFromValue(value any) (UserValuesResult, error) {
	fields := jsonval.Of(value)

	objects := fields.Objects("Cus")

	var customers []Customer
	if len(objects) > 0 {
		customers = make([]Customer, 0, len(objects))
	}

	for _, object := range objects {
		customer, err := CustomerFromValue(object)
		if err != nil {
			return UserValuesResult{}, err
		}

		customers = append(customers, customer)
	}

	return UserValuesResult{
		Customers:   customers,
		DisplayName: fields.String("DisplayName"),
		UserKey:     fields.String("UserKey"),
	}, nil
}

// ToValue serialises the result to the portal JSON shape.
func (r UserValuesResult) ToValue() map[string]any {
	return map[string]any{
		"DisplayName": r.DisplayName,
		"UserKey":     r.UserKey,
		"Cus":         toValues(r.Customers),
	}
}
