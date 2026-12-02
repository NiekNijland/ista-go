package ista_test

import (
	"errors"
	"io/fs"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	ista "github.com/NiekNijland/ista-go"
	"github.com/NiekNijland/ista-go/istatest"
)

const (
	username = "jan@example.invalid"
	password = "password-under-test"
	csrf     = "CSRF-TOKEN-PLACEHOLDER"
	authURL  = "https://login.ista.com/realms/portal_nl/protocol/openid-connect/auth?client_id=mijnista&" +
		"redirect_uri=https%3A%2F%2Fmijn.ista.nl%2Fsignin-oidc&response_type=code&scope=openid%20profile&" +
		"code_challenge=CHALLENGE-PLACEHOLDER&code_challenge_method=S256&response_mode=form_post&" +
		"nonce=NONCE-PLACEHOLDER&state=STATE-PLACEHOLDER"
)

func fixture(t *testing.T, name string) string {
	t.Helper()

	content, err := fs.ReadFile(os.DirFS("testdata"), name)
	if err != nil {
		t.Fatalf("fixture %s must exist: %v", name, err)
	}

	return string(content)
}

func ok(body string) *ista.Response {
	return ista.NewResponse(200, body)
}

func status(code int) *ista.Response {
	return ista.NewResponse(code, "")
}

func newTransport(responses ...*ista.Response) *istatest.FakeTransport {
	return istatest.NewFakeTransport().PushResponses(responses...)
}

func userValuesResponse(t *testing.T) *ista.Response {
	t.Helper()

	return ok(fixture(t, "user-values.json")).WithHeader("Content-Type", "application/json")
}

func entryRedirect() *ista.Response {
	return ista.NewResponse(302, "").
		WithHeader("Location", authURL).
		WithHeader("Set-Cookie",
			".AspNetCore.Correlation.PLACEHOLDER=PLACEHOLDER; path=/signin-oidc; secure; samesite=none; httponly")
}

func loginPage(t *testing.T) *ista.Response {
	t.Helper()

	return ok(fixture(t, "keycloak-login-form.html")).
		WithHeader("Set-Cookie", "AUTH_SESSION_ID=PLACEHOLDER; Path=/realms/portal_nl/; Secure; HttpOnly").
		WithHeader("Set-Cookie", "KC_RESTART=PLACEHOLDER; Path=/realms/portal_nl/; Secure; HttpOnly")
}

func callbackPage(t *testing.T) *ista.Response {
	t.Helper()

	return ok(fixture(t, "oidc-callback.html"))
}

func homePage(t *testing.T) *ista.Response {
	t.Helper()

	return ok(fixture(t, "login-response.html")).
		WithHeader("Set-Cookie", ".AspNetCore.Cookies=PLACEHOLDER; path=/; secure; httponly")
}

func successfulLogin(t *testing.T) []*ista.Response {
	t.Helper()

	return []*ista.Response{entryRedirect(), loginPage(t), callbackPage(t), homePage(t)}
}

func queued(parts ...[]*ista.Response) []*ista.Response {
	var all []*ista.Response
	for _, part := range parts {
		all = append(all, part...)
	}

	return all
}

func guarded(response *ista.Response) istatest.Responder {
	return func(req *ista.Request) (*ista.Response, error) {
		if req.Header("Sec-Fetch-Mode") == "navigate" {
			return response, nil
		}

		return ista.NewResponse(401, ""), nil
	}
}

func quickClient(t *testing.T, transport ista.Transport, clock ista.Clock) *ista.Client {
	t.Helper()

	return build(t, transport, clock, nil, ista.WithRetryDelay(0))
}

func build(
	t *testing.T, transport ista.Transport, clock ista.Clock, cache ista.Cache, opts ...ista.Option,
) *ista.Client {
	t.Helper()

	if clock == nil {
		clock = istatest.NewFakeClock()
	}

	all := []ista.Option{ista.WithTransport(transport), ista.WithClock(clock)}
	if cache != nil {
		all = append(all, ista.WithCache(cache))
	}

	client, err := ista.New(username, password, append(all, opts...)...)
	if err != nil {
		t.Fatalf("client builds: %v", err)
	}

	return client
}

func asError(t *testing.T, err error) *ista.Error {
	t.Helper()

	var failure *ista.Error
	if !errors.As(err, &failure) {
		t.Fatalf("expected *ista.Error, got %T: %v", err, err)
	}

	return failure
}

func sleeps(ms ...int) []time.Duration {
	durations := make([]time.Duration, 0, len(ms))
	for _, value := range ms {
		durations = append(durations, time.Duration(value)*time.Millisecond)
	}

	return durations
}

func equal[T comparable](t *testing.T, got, want T) {
	t.Helper()

	if got != want {
		t.Errorf("got %v, want %v", got, want)
	}
}

func deepEqual(t *testing.T, got, want any) {
	t.Helper()

	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v, want %#v", got, want)
	}
}

func noError(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func isTrue(t *testing.T, condition bool, message string) {
	t.Helper()

	if !condition {
		t.Error(message)
	}
}

func contains(t *testing.T, text, part string) {
	t.Helper()

	if !strings.Contains(text, part) {
		t.Errorf("%q does not contain %q", text, part)
	}
}

func notContains(t *testing.T, text, part string) {
	t.Helper()

	if strings.Contains(text, part) {
		t.Errorf("%q contains %q", text, part)
	}
}
