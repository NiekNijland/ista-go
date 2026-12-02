package httpdate_test

import (
	"testing"

	"github.com/NiekNijland/ista-go/internal/httpdate"
)

func TestParsesIMFAndCookieDates(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		input string
		want  int64
		valid bool
	}{
		{"epoch plus one", "Thu, 01 Jan 1970 00:00:01 GMT", 1, true},
		{"cookie style dashes", "Thu, 01-Jan-1970 00:00:01 GMT", 1, true},
		{"rfc 1123 example", "Sun, 06 Nov 1994 08:49:37 GMT", 784_111_777, true},
		{"two digit year 70", "Thu, 01-Jan-70 00:00:01 GMT", 1, true},
		{"two digit year 20", "Thu, 01-Jan-20 00:00:00 GMT", 1_577_836_800, true},
		{"not a date", "soon", 0, false},
		{"day out of range", "Thu, 32 Jan 2020 00:00:00 GMT", 0, false},
		{"unknown month", "Thu, 01 Foo 2020 00:00:00 GMT", 0, false},
		{"missing comma", "Thu 01 Jan 2020 00:00:00 GMT", 0, false},
		{"bad clock", "Thu, 01 Jan 2020 00:00 GMT", 0, false},
		{"hour out of range", "Thu, 01 Jan 2020 24:00:00 GMT", 0, false},
		{"non numeric day", "Thu, xx Jan 2020 00:00:00 GMT", 0, false},
		{"non numeric year", "Thu, 01 Jan yyyy 00:00:00 GMT", 0, false},
		{"non numeric clock", "Thu, 01 Jan 2020 aa:00:00 GMT", 0, false},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got, ok := httpdate.Parse(testCase.input)

			if ok != testCase.valid || got != testCase.want {
				t.Errorf("Parse(%q) = %d, %t; want %d, %t", testCase.input, got, ok, testCase.want, testCase.valid)
			}
		})
	}
}

func FuzzParse(f *testing.F) {
	for _, seed := range []string{"", "Thu, 01 Jan 1970 00:00:01 GMT", "a b c d e", "Sun, 99-Dec-99 99:99:99"} {
		f.Add(seed)
	}

	f.Fuzz(func(_ *testing.T, text string) {
		httpdate.Parse(text)
	})
}
