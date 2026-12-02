package cookies_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/NiekNijland/ista-go/internal/cookies"
)

func header(t *testing.T, jar *cookies.Jar, url string) string {
	t.Helper()

	value, _ := jar.HeaderFor(url)

	return value
}

func TestKeepsCookiesPerHostAndPath(t *testing.T) {
	t.Parallel()

	var jar cookies.Jar

	jar.Capture("https://a.example/x", []string{"one=1; Path=/", "two=2; Path=/deep/"}, time.Unix(0, 0))
	jar.Capture("https://b.example/x", []string{"other=3"}, time.Unix(0, 0))

	for url, want := range map[string]string{
		"https://a.example/deep/page": "two=2; one=1",
		"https://a.example/":          "one=1",
		"https://a.example":           "one=1",
		"https://B.example/":          "other=3",
		"https://c.example/":          "",
	} {
		if got := header(t, &jar, url); got != want {
			t.Errorf("HeaderFor(%s) = %q, want %q", url, got, want)
		}
	}

	if _, ok := jar.HeaderFor("https://a.example/other"); !ok {
		t.Error("root cookie matches other paths")
	}

	if _, ok := jar.HeaderFor("https://a.example/deep"); !ok {
		t.Error("the cookie with Path=/deep/ is not sent to /deep but the root cookie is")
	}

	if _, ok := jar.HeaderFor("://bad"); ok {
		t.Error("an unparsable URL has no cookies")
	}
}

func TestRemovesExpiredAndEmptiedCookies(t *testing.T) {
	t.Parallel()

	var jar cookies.Jar

	now := time.Unix(100, 0)

	jar.Capture("https://a.example/", []string{"a=1", "b=2", "c=3", "d=4"}, now)
	jar.Capture("https://a.example/", []string{
		"a=",
		"b=2; Max-Age=0",
		"c=3; Expires=Thu, 01 Jan 1970 00:00:01 GMT",
		"d=5; Expires=Fri, 01 Jan 2100 00:00:00 GMT",
		"=ignored",
		"no-equals",
		"e=6; Path=relative; Max-Age=abc; Expires=garbage",
	}, now)

	if got := header(t, &jar, "https://a.example/"); got != "d=5; e=6" {
		t.Errorf("header = %q", got)
	}

	jar.Capture("", []string{"x=1"}, now)
	jar.Capture("https://gone.example/", []string{"x=1; Max-Age=0"}, now)

	if jar.IsEmpty() {
		t.Error("the jar holds a.example")
	}
}

func TestRoundTripsThroughTheCacheShape(t *testing.T) {
	t.Parallel()

	var jar cookies.Jar

	jar.Capture("https://a.example/", []string{"a=1; Path=/p", "b=2"}, time.Unix(0, 0))

	var copied cookies.Jar

	if !copied.ReplaceWith(jar.ToValue()) {
		t.Fatal("a valid export is accepted")
	}

	if !reflect.DeepEqual(copied.ToValue(), jar.ToValue()) {
		t.Errorf("copy %v differs from %v", copied.ToValue(), jar.ToValue())
	}

	invalid := []any{
		map[string]any{"a.example": map[string]any{"x": "nope"}},
		map[string]any{"a.example": "nope"},
		map[string]any{"a.example": map[string]any{"x": map[string]any{"value": 1, "path": "/"}}},
		map[string]any{"a.example": map[string]any{"x": map[string]any{"value": "1"}}},
		"nope",
	}

	for _, value := range invalid {
		if copied.ReplaceWith(value) {
			t.Errorf("%v must be refused", value)
		}
	}

	if copied.IsEmpty() {
		t.Error("a refused export leaves the jar untouched")
	}

	copied.Clear()

	if !copied.IsEmpty() {
		t.Error("Clear empties the jar")
	}
}

func TestHidesTheCookiesWhenPrinted(t *testing.T) {
	t.Parallel()

	var jar cookies.Jar

	jar.Capture("https://a.example/", []string{"sid=SECRET"}, time.Unix(0, 0))

	if strings.Contains(jar.String(), "SECRET") || strings.Contains(jar.GoString(), "SECRET") {
		t.Error("cookie values must not be printed")
	}
}

func FuzzCapture(f *testing.F) {
	for _, seed := range []string{"", "a=1", "a=1; Path=/x; Max-Age=0", "=; ;;", "a=b; Expires=Thu, 01 Jan 1970 00:00:01 GMT"} {
		f.Add(seed)
	}

	f.Fuzz(func(_ *testing.T, setCookie string) {
		var jar cookies.Jar

		jar.Capture("https://a.example/p/q", []string{setCookie}, time.Unix(0, 0))
		jar.HeaderFor("https://a.example/p/q")
		jar.ToValue()
	})
}
