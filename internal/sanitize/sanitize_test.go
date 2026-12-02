package sanitize_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/NiekNijland/ista-go/internal/sanitize"
)

func TestStripsQueryAndFragmentOfURLs(t *testing.T) {
	t.Parallel()

	cases := []struct{ name, input, want string }{
		{
			"inside parentheses",
			"error sending request for url (https://mijn.ista.nl/home/login?session_code=SECRET&x=1#frag)",
			"error sending request for url (https://mijn.ista.nl/home/login)",
		},
		{"several urls", "HTTP://a.b/c?d=e and https://f.g/h?i", "HTTP://a.b/c and https://f.g/h"},
		{"plain text", "plain ? text # here", "plain ? text # here"},
		{"empty path", "https://?x", "https://?x"},
		{"no query", "https://a.b/c", "https://a.b/c"},
		{"empty", "", ""},
		{"multibyte text", "fout é https://a.b/c?d=é klaar", "fout é https://a.b/c klaar"},
		{"fragment only", "https://a.b/c#frag", "https://a.b/c"},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			if got := sanitize.StripURLQueries(testCase.input); got != testCase.want {
				t.Errorf("StripURLQueries(%q) = %q, want %q", testCase.input, got, testCase.want)
			}
		})
	}
}

func FuzzStripURLQueries(f *testing.F) {
	for _, seed := range []string{"", "https://a.b/c?d=e", "x ? # https://", "http://a?b#c?d"} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, text string) {
		got := sanitize.StripURLQueries(text)

		if utf8.RuneCountInString(got) > utf8.RuneCountInString(text) {
			t.Errorf("output %q is longer than input %q", got, text)
		}

		if strings.Count(got, "?") > strings.Count(text, "?") {
			t.Errorf("output %q gained a question mark", got)
		}
	})
}
