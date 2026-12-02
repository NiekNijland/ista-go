package data

// MarshalJSON implements json.Marshaler through ToValue.
func (s BillingService) MarshalJSON() ([]byte, error) {
	return marshalValue(s.ToValue())
}

// UnmarshalJSON implements json.Unmarshaler through BillingServiceFromValue.
func (s *BillingService) UnmarshalJSON(data []byte) error {
	value, err := decodeValue(data)
	if err != nil {
		return err
	}

	*s = BillingServiceFromValue(value)

	return nil
}

// MarshalJSON implements json.Marshaler through ToValue.
func (p BillingPeriod) MarshalJSON() ([]byte, error) {
	return marshalValue(p.ToValue())
}

// UnmarshalJSON implements json.Unmarshaler through BillingPeriodFromValue.
func (p *BillingPeriod) UnmarshalJSON(data []byte) error {
	value, err := decodeValue(data)
	if err != nil {
		return err
	}

	*p = BillingPeriodFromValue(value)

	return nil
}

// MarshalJSON implements json.Marshaler through ToValue.
func (m Meter) MarshalJSON() ([]byte, error) {
	return marshalValue(m.ToValue())
}

// UnmarshalJSON implements json.Unmarshaler through MeterFromValue.
func (m *Meter) UnmarshalJSON(data []byte) error {
	value, err := decodeValue(data)
	if err != nil {
		return err
	}

	*m = MeterFromValue(value)

	return nil
}

// MarshalJSON implements json.Marshaler through ToValue.
func (c ServiceComparison) MarshalJSON() ([]byte, error) {
	return marshalValue(c.ToValue())
}

// UnmarshalJSON implements json.Unmarshaler through ServiceComparisonFromValue.
func (c *ServiceComparison) UnmarshalJSON(data []byte) error {
	value, err := decodeValue(data)
	if err != nil {
		return err
	}

	*c = ServiceComparisonFromValue(value)

	return nil
}

// MarshalJSON implements json.Marshaler through ToValue.
func (r ConsumptionAverageResult) MarshalJSON() ([]byte, error) {
	return marshalValue(r.ToValue())
}

// UnmarshalJSON implements json.Unmarshaler through ConsumptionAverageResultFromValue.
func (r *ConsumptionAverageResult) UnmarshalJSON(data []byte) error {
	value, err := decodeValue(data)
	if err != nil {
		return err
	}

	*r = ConsumptionAverageResultFromValue(value)

	return nil
}

// MarshalJSON implements json.Marshaler through ToValue.
func (r ConsumptionValuesResult) MarshalJSON() ([]byte, error) {
	return marshalValue(r.ToValue())
}

// UnmarshalJSON implements json.Unmarshaler through ConsumptionValuesResultFromValue.
func (r *ConsumptionValuesResult) UnmarshalJSON(data []byte) error {
	value, err := decodeValue(data)
	if err != nil {
		return err
	}

	*r = ConsumptionValuesResultFromValue(value)

	return nil
}

// MarshalJSON implements json.Marshaler through ToValue.
func (d MonthlyDeviceConsumption) MarshalJSON() ([]byte, error) {
	return marshalValue(d.ToValue())
}

// UnmarshalJSON implements json.Unmarshaler through MonthlyDeviceConsumptionFromValue.
func (d *MonthlyDeviceConsumption) UnmarshalJSON(data []byte) error {
	value, err := decodeValue(data)
	if err != nil {
		return err
	}

	*d = MonthlyDeviceConsumptionFromValue(value)

	return nil
}

// MarshalJSON implements json.Marshaler through ToValue.
func (s MonthlyServiceConsumption) MarshalJSON() ([]byte, error) {
	return marshalValue(s.ToValue())
}

// UnmarshalJSON implements json.Unmarshaler through MonthlyServiceConsumptionFromValue.
func (s *MonthlyServiceConsumption) UnmarshalJSON(data []byte) error {
	value, err := decodeValue(data)
	if err != nil {
		return err
	}

	*s = MonthlyServiceConsumptionFromValue(value)

	return nil
}

// MarshalJSON implements json.Marshaler through ToValue.
func (c MonthlyConsumption) MarshalJSON() ([]byte, error) {
	return marshalValue(c.ToValue())
}

// UnmarshalJSON implements json.Unmarshaler through MonthlyConsumptionFromValue.
func (c *MonthlyConsumption) UnmarshalJSON(data []byte) error {
	value, err := decodeValue(data)
	if err != nil {
		return err
	}

	*c = MonthlyConsumptionFromValue(value)

	return nil
}

// MarshalJSON implements json.Marshaler through ToValue.
func (r MonthlyConsumptionResult) MarshalJSON() ([]byte, error) {
	return marshalValue(r.ToValue())
}

// UnmarshalJSON implements json.Unmarshaler through MonthlyConsumptionResultFromValue.
func (r *MonthlyConsumptionResult) UnmarshalJSON(data []byte) error {
	value, err := decodeValue(data)
	if err != nil {
		return err
	}

	*r = MonthlyConsumptionResultFromValue(value)

	return nil
}

// MarshalJSON implements json.Marshaler through ToValue.
func (p Profile) MarshalJSON() ([]byte, error) {
	return marshalValue(p.ToValue())
}

// UnmarshalJSON implements json.Unmarshaler through ProfileFromValue.
func (p *Profile) UnmarshalJSON(data []byte) error {
	value, err := decodeValue(data)
	if err != nil {
		return err
	}

	*p = ProfileFromValue(value)

	return nil
}

// MarshalJSON implements json.Marshaler through ToValue.
func (c Culture) MarshalJSON() ([]byte, error) {
	return marshalValue(c.ToValue())
}

// UnmarshalJSON implements json.Unmarshaler through CultureFromValue.
func (c *Culture) UnmarshalJSON(data []byte) error {
	value, err := decodeValue(data)
	if err != nil {
		return err
	}

	*c = CultureFromValue(value)

	return nil
}

// MarshalJSON implements json.Marshaler through ToValue.
func (s Settings) MarshalJSON() ([]byte, error) {
	return marshalValue(s.ToValue())
}

// UnmarshalJSON implements json.Unmarshaler through SettingsFromValue.
func (s *Settings) UnmarshalJSON(data []byte) error {
	value, err := decodeValue(data)
	if err != nil {
		return err
	}

	*s = SettingsFromValue(value)

	return nil
}

// MarshalJSON implements json.Marshaler through ToValue.
func (p ConsumptionPeriod) MarshalJSON() ([]byte, error) {
	return marshalValue(p.ToValue())
}

// UnmarshalJSON implements json.Unmarshaler through ConsumptionPeriodFromValue.
func (p *ConsumptionPeriod) UnmarshalJSON(data []byte) error {
	value, err := decodeValue(data)
	if err != nil {
		return err
	}

	hydrated, err := ConsumptionPeriodFromValue(value)
	if err != nil {
		return err
	}

	*p = hydrated

	return nil
}

// MarshalJSON implements json.Marshaler through ToValue.
func (c Customer) MarshalJSON() ([]byte, error) {
	return marshalValue(c.ToValue())
}

// UnmarshalJSON implements json.Unmarshaler through CustomerFromValue.
func (c *Customer) UnmarshalJSON(data []byte) error {
	value, err := decodeValue(data)
	if err != nil {
		return err
	}

	hydrated, err := CustomerFromValue(value)
	if err != nil {
		return err
	}

	*c = hydrated

	return nil
}

// MarshalJSON implements json.Marshaler through ToValue.
func (r UserValuesResult) MarshalJSON() ([]byte, error) {
	return marshalValue(r.ToValue())
}

// UnmarshalJSON implements json.Unmarshaler through UserValuesResultFromValue.
func (r *UserValuesResult) UnmarshalJSON(data []byte) error {
	value, err := decodeValue(data)
	if err != nil {
		return err
	}

	hydrated, err := UserValuesResultFromValue(value)
	if err != nil {
		return err
	}

	*r = hydrated

	return nil
}
