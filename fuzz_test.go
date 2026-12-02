package ista_test

import (
	"reflect"
	"testing"

	ista "github.com/NiekNijland/ista-go"
)

func FuzzFormRoundTrip(f *testing.F) {
	for _, seed := range [][2]string{{"a", "b c"}, {"d", "&="}, {"", ""}, {"~*-._", "é\x00"}} {
		f.Add(seed[0], seed[1])
	}

	f.Fuzz(func(t *testing.T, name, value string) {
		request := &ista.Request{Body: ista.EncodeForm([]ista.FormField{{Name: name, Value: value}, {Name: "x", Value: "1"}})}

		want := []ista.FormField{{Name: name, Value: value}, {Name: "x", Value: "1"}}
		if got := request.FormFields(); !reflect.DeepEqual(got, want) {
			t.Errorf("round trip of %q=%q gave %v", name, value, got)
		}
	})
}

func FuzzResolveURL(f *testing.F) {
	for _, seed := range [][2]string{{"https://a.example/x/y", "/b"}, {"https://a.example", "c?d=e"}, {"", ""}} {
		f.Add(seed[0], seed[1])
	}

	f.Fuzz(func(_ *testing.T, base, ref string) {
		ista.ResolveURL(base, ref)
	})
}
