// Package jsonval reads loosely typed JSON values with PHP style casting, so a missing or oddly
// typed field falls back to a default instead of failing.
package jsonval

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

// Obj is a decoded JSON object.
type Obj = map[string]any

// Fields reads the members of one decoded JSON object. A value that is not an object behaves
// like an empty object, and a JSON null behaves like a missing member.
type Fields struct {
	obj Obj
}

// Of returns the field reader of value.
func Of(value any) Fields {
	obj, _ := value.(Obj)

	return Fields{obj: obj}
}

func (f Fields) raw(key string) any {
	return f.obj[key]
}

// Int casts the member to an integer.
func (f Fields) Int(key string) int64 {
	return CastInt(f.raw(key))
}

// Float casts the member to a float.
func (f Fields) Float(key string) float64 {
	return CastFloat(f.raw(key))
}

// String casts the member to a string.
func (f Fields) String(key string) string {
	return CastString(f.raw(key))
}

// Bool casts the member to a boolean.
func (f Fields) Bool(key string) bool {
	return CastBool(f.raw(key))
}

// Objects returns the object entries of an array member, skipping every other entry.
func (f Fields) Objects(key string) []Obj {
	items, ok := f.raw(key).([]any)
	if !ok {
		return nil
	}

	var objects []Obj

	for _, item := range items {
		if obj, isObject := item.(Obj); isObject {
			objects = append(objects, obj)
		}
	}

	return objects
}

// Ints returns the integer entries of an array member, skipping every other entry.
func (f Fields) Ints(key string) []int64 {
	items, ok := f.raw(key).([]any)
	if !ok {
		return nil
	}

	var ints []int64

	for _, item := range items {
		if value, isInt := exactInt(item); isInt {
			ints = append(ints, value)
		}
	}

	return ints
}

func exactInt(value any) (int64, bool) {
	switch typed := value.(type) {
	case json.Number:
		parsed, err := strconv.ParseInt(typed.String(), 10, 64)

		return parsed, err == nil
	case int:
		return int64(typed), true
	case int64:
		return typed, true
	case float64:
		if typed == math.Trunc(typed) && math.Abs(typed) < 1<<53 {
			return int64(typed), true
		}
	}

	return 0, false
}

func isPHPSpace(b byte) bool {
	switch b {
	case ' ', '\t', '\n', '\r', '\v', '\f':
		return true
	default:
		return false
	}
}

func countDigits(text string, from int) int {
	count := 0

	for index := from; index < len(text) && text[index] >= '0' && text[index] <= '9'; index++ {
		count++
	}

	return count
}

func byteAt(text string, index int) byte {
	if index < len(text) {
		return text[index]
	}

	return 0
}

func skipSign(text string, at int) int {
	if sign := byteAt(text, at); sign == '+' || sign == '-' {
		return at + 1
	}

	return at
}

func skipExponent(text string, at int) int {
	if marker := byteAt(text, at); marker != 'e' && marker != 'E' {
		return at
	}

	exponent := skipSign(text, at+1)
	if digits := countDigits(text, exponent); digits > 0 {
		return exponent + digits
	}

	return at
}

type span struct {
	start int
	end   int
}

func scanNumber(text string) (span, bool) {
	start := 0
	for start < len(text) && isPHPSpace(text[start]) {
		start++
	}

	end := skipSign(text, start)
	digits := countDigits(text, end)
	end += digits

	if byteAt(text, end) == '.' {
		if fraction := countDigits(text, end+1); digits+fraction > 0 {
			digits += fraction
			end += 1 + fraction
		}
	}

	if digits == 0 {
		return span{}, false
	}

	return span{start: start, end: skipExponent(text, end)}, true
}

func numericPrefix(text string) float64 {
	found, ok := scanNumber(text)
	if !ok {
		return 0
	}

	parsed, err := strconv.ParseFloat(text[found.start:found.end], 64)
	if err != nil && !math.IsInf(parsed, 0) {
		return 0
	}

	return parsed
}

// FloatToInt truncates toward zero and saturates at the limits of int64, like a PHP integer
// cast. NaN becomes 0.
func FloatToInt(value float64) int64 {
	switch {
	case math.IsNaN(value):
		return 0
	case value >= math.MaxInt64:
		return math.MaxInt64
	case value <= math.MinInt64:
		return math.MinInt64
	default:
		return int64(value)
	}
}

// CastInt casts a decoded JSON value to an integer: numbers truncate, strings use their numeric
// prefix, booleans become 0 or 1 and everything else becomes 0.
func CastInt(value any) int64 {
	switch typed := value.(type) {
	case json.Number:
		if parsed, err := strconv.ParseInt(typed.String(), 10, 64); err == nil {
			return parsed
		}

		if parsed, err := strconv.ParseUint(typed.String(), 10, 64); err == nil {
			return int64(parsed) //nolint:gosec // PHP style cast wraps values above the int64 range
		}

		return FloatToInt(CastFloat(typed))
	case int:
		return int64(typed)
	case int64:
		return typed
	case float64:
		return FloatToInt(typed)
	case string:
		return FloatToInt(numericPrefix(typed))
	case bool:
		if typed {
			return 1
		}

		return 0
	default:
		return 0
	}
}

// CastFloat casts a decoded JSON value to a float.
func CastFloat(value any) float64 {
	switch typed := value.(type) {
	case json.Number:
		parsed, err := typed.Float64()
		if err != nil && !math.IsInf(parsed, 0) {
			return 0
		}

		return parsed
	case int:
		return float64(typed)
	case int64:
		return float64(typed)
	case float64:
		return typed
	case string:
		return numericPrefix(typed)
	case bool:
		if typed {
			return 1
		}

		return 0
	default:
		return 0
	}
}

// CastBool casts a decoded JSON value to a boolean with PHP truthiness.
func CastBool(value any) bool {
	switch typed := value.(type) {
	case bool:
		return typed
	case json.Number:
		return CastFloat(typed) != 0
	case int:
		return typed != 0
	case int64:
		return typed != 0
	case float64:
		return typed != 0
	case string:
		return typed != "" && typed != "0"
	case []any:
		return len(typed) > 0
	case Obj:
		return len(typed) > 0
	default:
		return false
	}
}

func formatFloat(value float64) string {
	text := strconv.FormatFloat(value, 'f', -1, 64)
	if !strings.ContainsAny(text, ".eE") && !math.IsInf(value, 0) && !math.IsNaN(value) {
		text += ".0"
	}

	return text
}

// CastString casts a decoded JSON value to a string: numbers print as JSON numbers, true becomes
// "1", false and null become "" and arrays and objects become "Array".
func CastString(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case json.Number:
		if parsed, err := strconv.ParseInt(typed.String(), 10, 64); err == nil {
			return strconv.FormatInt(parsed, 10)
		}

		return formatFloat(CastFloat(typed))
	case int:
		return strconv.Itoa(typed)
	case int64:
		return strconv.FormatInt(typed, 10)
	case float64:
		return formatFloat(typed)
	case bool:
		if typed {
			return "1"
		}

		return ""
	case []any, Obj:
		return "Array"
	default:
		return ""
	}
}
