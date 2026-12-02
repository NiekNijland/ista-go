package parser

import (
	"github.com/NiekNijland/ista-go/data"
)

// Error reports a portal page whose HTML structure is not what the parser expects.
type Error struct {
	// Message describes what is missing.
	Message string
}

// Error implements the error interface.
func (e *Error) Error() string {
	return e.Message
}

// Profile reads the profile fragment of the portal.
func Profile(page string) (data.Profile, error) {
	document := Parse(page)

	value := func(id string) string {
		input, _ := document.InputByIDOrName(id)

		return input["value"]
	}

	_, hasGivenName := document.InputByIDOrName("GivenName")
	_, hasUserName := document.InputByIDOrName("UserName")

	if !hasGivenName && !hasUserName {
		return data.Profile{}, &Error{
			Message: "Profile fields not found in the response. " +
				"The HTML structure of mijn.ista.nl may have changed.",
		}
	}

	mfa, _ := document.InputByIDOrName("SwitchMFA")
	_, mfaChecked := mfa["checked"]

	return data.Profile{
		GivenName:          value("GivenName"),
		FamilyName:         value("FamilyName"),
		Username:           value("UserName"),
		Email:              value("umail"),
		Phone:              value("utel"),
		PreviousVisit:      value("PreviousVisit"),
		AccountLastChanged: value("AccountLastChanged"),
		MultiFactorEnabled: mfaChecked,
	}, nil
}

// Settings reads the settings page of the portal.
func Settings(page string) (data.Settings, error) {
	options := Parse(page).SelectOptions("selectedCulture")
	if len(options) == 0 {
		return data.Settings{}, &Error{
			Message: "Culture selector not found in the response. " +
				"The HTML structure of mijn.ista.nl may have changed.",
		}
	}

	culture := ""

	cultures := make([]data.Culture, 0, len(options))
	for _, option := range options {
		if option.Selected {
			culture = option.Value
		}

		cultures = append(cultures, data.Culture{Code: option.Value, Name: option.Label})
	}

	return data.Settings{Culture: culture, AvailableCultures: cultures}, nil
}
