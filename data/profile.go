package data

import "github.com/NiekNijland/ista-go/internal/jsonval"

// Profile is the read-only account profile. The password is never part of it.
type Profile struct {
	GivenName          string
	FamilyName         string
	Username           string
	Email              string
	Phone              string
	PreviousVisit      string
	AccountLastChanged string
	MultiFactorEnabled bool
}

// ProfileFromValue hydrates the profile from decoded JSON.
func ProfileFromValue(value any) Profile {
	fields := jsonval.Of(value)

	return Profile{
		GivenName:          fields.String("givenName"),
		FamilyName:         fields.String("familyName"),
		Username:           fields.String("username"),
		Email:              fields.String("email"),
		Phone:              fields.String("phone"),
		PreviousVisit:      fields.String("previousVisit"),
		AccountLastChanged: fields.String("accountLastChanged"),
		MultiFactorEnabled: fields.Bool("multiFactorEnabled"),
	}
}

// ToValue serialises the profile to JSON.
func (p Profile) ToValue() map[string]any {
	return map[string]any{
		"givenName":          p.GivenName,
		"familyName":         p.FamilyName,
		"username":           p.Username,
		"email":              p.Email,
		"phone":              p.Phone,
		"previousVisit":      p.PreviousVisit,
		"accountLastChanged": p.AccountLastChanged,
		"multiFactorEnabled": p.MultiFactorEnabled,
	}
}

// Culture is a display language of the portal.
type Culture struct {
	// Code is the culture code, for example nl-NL.
	Code string
	// Name is the display name.
	Name string
}

// CultureFromValue hydrates the culture from decoded JSON.
func CultureFromValue(value any) Culture {
	fields := jsonval.Of(value)

	return Culture{Code: fields.String("code"), Name: fields.String("name")}
}

// ToValue serialises the culture to JSON.
func (c Culture) ToValue() map[string]any {
	return map[string]any{"code": c.Code, "name": c.Name}
}

// Settings are the read-only server-side settings of the account.
type Settings struct {
	// Culture is the code of the selected culture.
	Culture string
	// AvailableCultures lists the cultures the portal offers.
	AvailableCultures []Culture
}

// SettingsFromValue hydrates the settings from decoded JSON.
func SettingsFromValue(value any) Settings {
	fields := jsonval.Of(value)

	return Settings{
		Culture:           fields.String("culture"),
		AvailableCultures: hydrateAll(fields.Objects("availableCultures"), CultureFromValue),
	}
}

// ToValue serialises the settings to JSON.
func (s Settings) ToValue() map[string]any {
	return map[string]any{"culture": s.Culture, "availableCultures": toValues(s.AvailableCultures)}
}
