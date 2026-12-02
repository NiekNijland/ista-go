// Package httpdate parses the HTTP and cookie date formats.
package httpdate

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	minParts    = 5
	clockFields = 3
	maxDay      = 31
	maxHour     = 23
	maxMinute   = 59
	maxSecond   = 60
	shortYear   = 70
	century     = 100
	millennium  = 2000
	previous    = 1900
)

type clock struct {
	hour   int
	minute int
	second int
}

func parseClock(text string) (clock, bool) {
	fields := strings.Split(text, ":")
	if len(fields) < clockFields {
		return clock{}, false
	}

	hour, errHour := strconv.Atoi(fields[0])
	minute, errMinute := strconv.Atoi(fields[1])
	second, errSecond := strconv.Atoi(fields[2])

	if errHour != nil || errMinute != nil || errSecond != nil {
		return clock{}, false
	}

	return clock{hour: hour, minute: minute, second: second}, true
}

func expandYear(year int) int {
	switch {
	case year >= 0 && year < shortYear:
		return year + millennium
	case year >= shortYear && year < century:
		return year + previous
	default:
		return year
	}
}

// Parse reads an IMF-fixdate, RFC 850 or cookie date such as "Thu, 01-Jan-1970 00:00:01 GMT" and
// returns the unix time in seconds.
func Parse(value string) (int64, bool) {
	parts := strings.Fields(strings.ReplaceAll(value, "-", " "))
	if len(parts) < minParts {
		return 0, false
	}

	day, errDay := strconv.Atoi(parts[1])
	year, errYear := strconv.Atoi(parts[3])
	monthIndex := slices.Index(
		[]string{"jan", "feb", "mar", "apr", "may", "jun", "jul", "aug", "sep", "oct", "nov", "dec"},
		strings.ToLower(parts[2]),
	)

	if errDay != nil || errYear != nil || monthIndex < 0 {
		return 0, false
	}

	at, ok := parseClock(parts[4])
	if !ok {
		return 0, false
	}

	if !strings.HasSuffix(parts[0], ",") || day < 1 || day > maxDay ||
		at.hour > maxHour || at.minute > maxMinute || at.second > maxSecond {
		return 0, false
	}

	moment := time.Date(expandYear(year), time.Month(monthIndex+1), day, at.hour, at.minute, at.second, 0, time.UTC)

	return moment.Unix(), true
}
