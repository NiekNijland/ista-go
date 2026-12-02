package jsonval_test

import (
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/NiekNijland/ista-go/internal/jsonval"
)

func decode(t *testing.T, text string) any {
	t.Helper()

	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.UseNumber()

	var value any
	if err := decoder.Decode(&value); err != nil {
		t.Fatal(err)
	}

	return value
}

func TestCastsFollowPHPSemantics(t *testing.T) {
	t.Parallel()

	ints := map[string]int64{
		`"12abc"`: 12, `" 7"`: 7, `"abc"`: 0, `3.9`: 3, `true`: 1, `false`: 0, `null`: 0, `-3.9`: -3,
		`"1.5e1x"`: 15, `"+.5e1"`: 5, `"1e"`: 1, `"1e+"`: 1, `"."`: 0, `"-"`: 0, `"\t\n1"`: 1,
		`18446744073709551615`: -1, `1e30`: math.MaxInt64, `-1e30`: math.MinInt64, `[1]`: 0,
	}

	for input, want := range ints {
		if got := jsonval.CastInt(decode(t, input)); got != want {
			t.Errorf("CastInt(%s) = %d, want %d", input, got, want)
		}
	}

	if got := jsonval.CastFloat(decode(t, `"1.5e1x"`)); got != 15 {
		t.Errorf("CastFloat string = %v", got)
	}

	if got := jsonval.CastFloat(decode(t, `true`)); got != 1 {
		t.Errorf("CastFloat bool = %v", got)
	}

	if got := jsonval.CastFloat(decode(t, `[]`)); got != 0 {
		t.Errorf("CastFloat array = %v", got)
	}

	bools := map[string]bool{
		`"0"`: false, `"a"`: true, `[1]`: true, `{}`: false, `[]`: false, `0`: false, `0.5`: true,
		`""`: false, `null`: false, `{"a":1}`: true, `true`: true,
	}

	for input, want := range bools {
		if got := jsonval.CastBool(decode(t, input)); got != want {
			t.Errorf("CastBool(%s) = %t, want %t", input, got, want)
		}
	}

	strs := map[string]string{
		`123`: "123", `true`: "1", `false`: "", `[1]`: "Array", `{}`: "Array", `null`: "",
		`1.5`: "1.5", `2.0`: "2.0", `"x"`: "x", `1e2`: "100.0",
	}

	for input, want := range strs {
		if got := jsonval.CastString(decode(t, input)); got != want {
			t.Errorf("CastString(%s) = %q, want %q", input, got, want)
		}
	}
}

func TestCastsAcceptGoNativeValues(t *testing.T) {
	t.Parallel()

	if jsonval.CastInt(7) != 7 || jsonval.CastInt(int64(8)) != 8 || jsonval.CastInt(9.9) != 9 || jsonval.CastInt(struct{}{}) != 0 {
		t.Error("CastInt native values")
	}

	if jsonval.CastFloat(7) != 7 || jsonval.CastFloat(int64(8)) != 8 || jsonval.CastFloat(1.5) != 1.5 {
		t.Error("CastFloat native values")
	}

	if !jsonval.CastBool(1) || !jsonval.CastBool(int64(1)) || !jsonval.CastBool(1.5) || jsonval.CastBool(0) {
		t.Error("CastBool native values")
	}

	if jsonval.CastString(7) != "7" || jsonval.CastString(int64(8)) != "8" || jsonval.CastString(1.5) != "1.5" {
		t.Error("CastString native values")
	}

	if jsonval.FloatToInt(math.NaN()) != 0 {
		t.Error("NaN becomes zero")
	}
}

func TestFieldsTreatNullAndWrongShapesAsMissing(t *testing.T) {
	t.Parallel()

	fields := jsonval.Of(decode(t, `{"a": null, "d": [1, "x", 3, 4.5, 2.0], "e": [{"k": 1}, 2], "f": true, "g": "s"}`))

	if fields.Int("a") != 0 || fields.Int("missing") != 0 {
		t.Error("null and missing members are zero")
	}

	if got := fields.Ints("d"); !reflect.DeepEqual(got, []int64{1, 3}) {
		t.Errorf("Ints = %v", got)
	}

	if len(fields.Objects("e")) != 1 || len(fields.Objects("a")) != 0 || len(fields.Ints("a")) != 0 {
		t.Error("only object entries are kept")
	}

	if !fields.Bool("f") || fields.String("g") != "s" || fields.Float("g") != 0 {
		t.Error("typed accessors")
	}

	if jsonval.Of(decode(t, `3`)).String("a") != "" {
		t.Error("non objects behave like empty objects")
	}
}

func TestIntsAcceptGoNativeNumbers(t *testing.T) {
	t.Parallel()

	fields := jsonval.Of(map[string]any{"ys": []any{1, int64(2), 3.0, 4.5, json.Number("5"), "6"}})

	if got := fields.Ints("ys"); !reflect.DeepEqual(got, []int64{1, 2, 3, 5}) {
		t.Errorf("Ints = %v", got)
	}
}

func FuzzCasts(f *testing.F) {
	for _, seed := range []string{"", "12abc", "1e999", "-.e5", "\x00", "  +1.5E-3x"} {
		f.Add(seed)
	}

	f.Fuzz(func(_ *testing.T, text string) {
		jsonval.CastInt(text)
		jsonval.CastFloat(text)
		jsonval.CastBool(text)
		jsonval.CastString(json.Number(text))
		jsonval.CastInt(json.Number(text))
	})
}
