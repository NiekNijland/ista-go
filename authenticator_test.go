package ista_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	ista "github.com/NiekNijland/ista-go"
	"github.com/NiekNijland/ista-go/istatest"
)

func newAuthenticator(
	transport ista.Transport, cache ista.Cache, settings ista.EngineSettings,
) *ista.Authenticator {
	engine := ista.NewEngine(transport, istatest.NewFakeClock(), settings)

	return ista.NewAuthenticator(engine, cache, username, password)
}

func plainAuthenticator(transport ista.Transport) *ista.Authenticator {
	return newAuthenticator(transport, nil, ista.EngineSettings{})
}

func field(fields []ista.FormField, name string) (string, bool) {
	for _, candidate := range fields {
		if candidate.Name == name {
			return candidate.Value, true
		}
	}

	return "", false
}

func TestSuccessfulLoginExtractsTheSession(t *testing.T) {
	t.Parallel()

	session, err := plainAuthenticator(newTransport(successfulLogin(t)...)).Authenticate(context.Background())
	noError(t, err)

	equal(t, session.CSRFToken(), "CSRF-TOKEN-PLACEHOLDER")
	equal(t, session.UserKey(), "USER-KEY-PLACEHOLDER")
}

func TestLoginStartsAtHomeLoginAndFollowsTheRedirectChain(t *testing.T) {
	t.Parallel()

	transport := newTransport(successfulLogin(t)...)
	_, err := plainAuthenticator(transport).Authenticate(context.Background())
	noError(t, err)

	requests := transport.Requests()
	equal(t, len(requests), 4)
	equal(t, requests[0].Method, ista.MethodGet)
	equal(t, requests[0].URL, "https://mijn.ista.nl/home/login")
	equal(t, requests[1].Method, ista.MethodGet)
	equal(t, requests[1].URL, authURL)
	equal(t, requests[2].Method, ista.MethodPost)
	equal(t, requests[3].Method, ista.MethodPost)
	equal(t, requests[3].URL, "https://mijn.ista.nl/signin-oidc")
}

func TestEveryRequestOfTheFlowCarriesNavigationHeaders(t *testing.T) {
	t.Parallel()

	transport := newTransport(successfulLogin(t)...)
	_, err := plainAuthenticator(transport).Authenticate(context.Background())
	noError(t, err)

	requests := transport.Requests()

	for _, request := range requests {
		equal(t, request.Header("Sec-Fetch-Mode"), "navigate")
		equal(t, request.Header("Sec-Fetch-Dest"), "document")
		equal(t, request.Header("Sec-Fetch-User"), "?1")
		equal(t, request.Header("Upgrade-Insecure-Requests"), "1")
		contains(t, request.Header("Accept"), "text/html")
		contains(t, request.Header("Accept-Language"), "nl-NL")
		contains(t, request.Header("User-Agent"), "Mozilla/5.0")
	}

	equal(t, requests[0].Header("Sec-Fetch-Site"), "none")
	equal(t, requests[2].Header("Sec-Fetch-Site"), "same-origin")
	equal(t, requests[3].Header("Sec-Fetch-Site"), "cross-site")
	equal(t, requests[3].Header("Origin"), "https://login.ista.com")
}

func TestServerThatRejectsRequestsWithoutNavigationHeadersStillLogsIn(t *testing.T) {
	t.Parallel()

	transport := istatest.NewFakeTransport()
	for _, response := range successfulLogin(t) {
		transport.PushResponder(guarded(response))
	}

	session, err := plainAuthenticator(transport).Authenticate(context.Background())
	noError(t, err)

	equal(t, session.CSRFToken(), "CSRF-TOKEN-PLACEHOLDER")
}

func TestEntryPoint401NamesTheStepAndStatus(t *testing.T) {
	t.Parallel()

	_, err := plainAuthenticator(newTransport(status(401))).Authenticate(context.Background())
	failure := asError(t, err)

	equal(t, failure.Kind, ista.KindAuthentication)
	equal(t, failure.AuthStep, ista.StepLoginPage)
	equal(t, failure.Status, 401)
	contains(t, failure.Message, `step "login page"`)
	contains(t, failure.Message, "HTTP 401")
	contains(t, failure.Message, "non-browser client")
	equal(t, failure.Cause.Error(), "Ista login page request failed with HTTP 401.")
	isTrue(t, ista.IsAuthentication(err), "authentication kind")
	isTrue(t, errors.Is(err, ista.ErrHTTP), "the HTTP cause is reachable through errors.Is")
}

func TestCredentialsArePostedToTheDecodedFormActionWithHiddenFields(t *testing.T) {
	t.Parallel()

	transport := newTransport(successfulLogin(t)...)
	_, err := plainAuthenticator(transport).Authenticate(context.Background())
	noError(t, err)

	request := transport.Requests()[2]
	form := request.FormFields()

	equal(t, request.URL, "https://login.ista.com/realms/portal_nl/login-actions/authenticate?"+
		"session_code=SESSION-CODE-PLACEHOLDER&execution=EXECUTION-PLACEHOLDER&client_id=mijnista&"+
		"tab_id=TAB-ID-PLACEHOLDER&client_data=CLIENT-DATA-PLACEHOLDER")
	equal(t, request.Header("Content-Type"), "application/x-www-form-urlencoded")

	user, _ := field(form, "username")
	pass, _ := field(form, "password")
	_, hasCredentialID := field(form, "credentialId")
	_, hasCheckbox := field(form, "demoCheckbox")

	equal(t, user, username)
	equal(t, pass, password)
	isTrue(t, hasCredentialID, "hidden credentialId is forwarded")
	isTrue(t, !hasCheckbox, "non-hidden inputs are not forwarded")
}

func TestOIDCCallbackPostsTheFormPostFields(t *testing.T) {
	t.Parallel()

	transport := newTransport(successfulLogin(t)...)
	_, err := plainAuthenticator(transport).Authenticate(context.Background())
	noError(t, err)

	form := transport.Requests()[3].FormFields()
	names := make([]string, 0, len(form))

	for _, entry := range form {
		names = append(names, entry.Name)
	}

	deepEqual(t, names, []string{"code", "iss", "state", "session_state"})

	issuer, _ := field(form, "iss")
	equal(t, issuer, "https://login.ista.com/realms/portal_nl")
}

func TestCallbackFieldsAreExtractedRegardlessOfAttributeOrderAndQuoting(t *testing.T) {
	t.Parallel()

	transport := newTransport(entryRedirect(), loginPage(t), ok(fixture(t, "oidc-callback-reordered.html")), homePage(t))
	_, err := plainAuthenticator(transport).Authenticate(context.Background())
	noError(t, err)

	deepEqual(t, transport.Requests()[3].FormFields(), []ista.FormField{
		{Name: "code", Value: "AUTH-CODE-PLACEHOLDER"},
		{Name: "state", Value: "STATE & PLACEHOLDER"},
	})
}

func TestCookiesStayOnTheirOwnHost(t *testing.T) {
	t.Parallel()

	transport := newTransport(successfulLogin(t)...)
	_, err := plainAuthenticator(transport).Authenticate(context.Background())
	noError(t, err)

	requests := transport.Requests()
	equal(t, requests[0].Header("Cookie"), "")
	equal(t, requests[1].Header("Cookie"), "")
	equal(t, requests[2].Header("Cookie"), "AUTH_SESSION_ID=PLACEHOLDER; KC_RESTART=PLACEHOLDER")

	callbackCookie := requests[3].Header("Cookie")
	contains(t, callbackCookie, ".AspNetCore.Correlation.PLACEHOLDER=PLACEHOLDER")
	notContains(t, callbackCookie, "AUTH_SESSION_ID")
}

func TestRedirectAfterTheCallbackPostIsFollowedAsGet(t *testing.T) {
	t.Parallel()

	transport := newTransport(
		entryRedirect(), loginPage(t), callbackPage(t),
		ista.NewResponse(302, "").
			WithHeader("Location", "/home/index").
			WithHeader("Set-Cookie", ".AspNetCore.Cookies=PLACEHOLDER; path=/; secure"),
		homePage(t),
	)

	session, err := plainAuthenticator(transport).Authenticate(context.Background())
	noError(t, err)

	requests := transport.Requests()
	equal(t, session.CSRFToken(), "CSRF-TOKEN-PLACEHOLDER")
	equal(t, len(requests), 5)
	equal(t, requests[4].Method, ista.MethodGet)
	equal(t, requests[4].URL, "https://mijn.ista.nl/home/index")
	equal(t, requests[4].Body, "")
	contains(t, requests[4].Header("Cookie"), ".AspNetCore.Cookies=PLACEHOLDER")
}

func TestAnAuthenticatedCallbackPageSkipsTheOIDCPost(t *testing.T) {
	t.Parallel()

	transport := newTransport(entryRedirect(), loginPage(t), homePage(t))

	session, err := plainAuthenticator(transport).Authenticate(context.Background())
	noError(t, err)

	equal(t, session.UserKey(), "USER-KEY-PLACEHOLDER")
	equal(t, len(transport.Requests()), 3)
}

func TestMissingLoginFormIsAnAuthenticationError(t *testing.T) {
	t.Parallel()

	_, err := plainAuthenticator(newTransport(ok("<html><body><h1>No form here</h1></body></html>"))).
		Authenticate(context.Background())

	contains(t, asError(t, err).Message, "login form not found")
}

func TestAFormWithUsernameAndPasswordInputsIsUsedAsFallback(t *testing.T) {
	t.Parallel()

	page := `<form action="https://login.ista.com/x" method="post"><input name="username"><input name="password"></form>`
	transport := newTransport(ok(page), callbackPage(t), homePage(t))

	_, err := plainAuthenticator(transport).Authenticate(context.Background())
	noError(t, err)

	equal(t, transport.Requests()[1].URL, "https://login.ista.com/x")
}

func TestRejectedCredentialsAreReportedWithoutEchoingThem(t *testing.T) {
	t.Parallel()

	_, err := plainAuthenticator(newTransport(entryRedirect(), loginPage(t), loginPage(t))).
		Authenticate(context.Background())
	failure := asError(t, err)

	equal(t, failure.AuthStep, ista.StepCredentials)
	contains(t, failure.Message, "login form was returned again")
	notContains(t, failure.Message, username)
	notContains(t, failure.Message, password)
}

func TestCredentialPostIsNeverReplayed(t *testing.T) {
	t.Parallel()

	transport := newTransport(entryRedirect(), loginPage(t), status(500))

	_, err := newAuthenticator(transport, nil, ista.EngineSettings{MaxRetries: 3}).
		Authenticate(context.Background())
	failure := asError(t, err)

	equal(t, failure.AuthStep, ista.StepCredentials)
	equal(t, failure.Status, 500)
	contains(t, failure.Message, `step "credential submission" (HTTP 500)`)
	equal(t, len(transport.Requests()), 3)
}

func TestFormPostingToAnUntrustedHostIsRefused(t *testing.T) {
	t.Parallel()

	evil := strings.ReplaceAll(fixture(t, "keycloak-login-form.html"),
		"https://login.ista.com/", "https://evil.example.invalid/")
	transport := newTransport(entryRedirect(), ok(evil))

	_, err := plainAuthenticator(transport).Authenticate(context.Background())

	contains(t, asError(t, err).Message, "untrusted address")
	equal(t, len(transport.Requests()), 2)
}

func TestFormPostingOverPlainHTTPIsRefused(t *testing.T) {
	t.Parallel()

	insecure := strings.ReplaceAll(fixture(t, "keycloak-login-form.html"),
		"https://login.ista.com/", "http://login.ista.com/")

	_, err := plainAuthenticator(newTransport(entryRedirect(), ok(insecure))).Authenticate(context.Background())

	contains(t, asError(t, err).Message, "untrusted address")
}

func TestMissingOIDCCallbackFormIsAnAuthenticationError(t *testing.T) {
	t.Parallel()

	_, err := plainAuthenticator(newTransport(
		entryRedirect(), loginPage(t), ok("<html><body>No OIDC fields</body></html>"),
	)).Authenticate(context.Background())

	contains(t, asError(t, err).Message, "OIDC callback form not found")
}

func TestMissingCSRFTokenIsAnAuthenticationError(t *testing.T) {
	t.Parallel()

	_, err := plainAuthenticator(newTransport(
		entryRedirect(), loginPage(t), callbackPage(t), ok("<html><body><h1>No session here</h1></body></html>"),
	)).Authenticate(context.Background())
	failure := asError(t, err)

	equal(t, failure.AuthStep, ista.StepSession)
	contains(t, failure.Message, "CSRF token not found")
}

func TestMissingSessionMarkerIsAnAuthenticationError(t *testing.T) {
	t.Parallel()

	_, err := plainAuthenticator(newTransport(
		entryRedirect(), loginPage(t), callbackPage(t),
		ok(`<html><head><meta name="csrf-token" content="X"></head><body><input id="__twj_" value=""></body></html>`),
	)).Authenticate(context.Background())

	contains(t, asError(t, err).Message, "session marker missing")
}

func TestCSRFTokenIsFoundRegardlessOfAttributeOrder(t *testing.T) {
	t.Parallel()

	session, err := plainAuthenticator(newTransport(
		entryRedirect(), loginPage(t), callbackPage(t),
		ok(`<html><head><META CONTENT="reordered-csrf" NAME="csrf-token"></head>`+
			`<body><input value="1" type="hidden" ID="__twj_"></body></html>`),
	)).Authenticate(context.Background())
	noError(t, err)

	equal(t, session.CSRFToken(), "reordered-csrf")
	equal(t, session.UserKey(), "")
}

func TestNetworkErrorNamesTheStepAndDoesNotLeakTheQueryString(t *testing.T) {
	t.Parallel()

	transport := istatest.NewFakeTransport().PushError(errors.New(
		"error sending request for url (https://mijn.ista.nl/home/login?session_code=SECRET-SESSION)"))

	_, err := plainAuthenticator(transport).Authenticate(context.Background())
	failure := asError(t, err)

	equal(t, failure.Kind, ista.KindTransport)
	equal(t, failure.Step, "login page")
	contains(t, failure.Message, "Ista login page request failed")
	notContains(t, failure.Message, "SECRET-SESSION")
}

func TestNetworkErrorOnCredentialPostIsNotWrappedAsAuthentication(t *testing.T) {
	t.Parallel()

	transport := istatest.NewFakeTransport().
		PushResponse(entryRedirect()).PushResponse(loginPage(t)).PushError(errors.New("Connection refused"))

	_, err := plainAuthenticator(transport).Authenticate(context.Background())
	failure := asError(t, err)

	equal(t, failure.Kind, ista.KindTransport)
	equal(t, failure.Step, "credential submission")
}

func TestCachedSessionAvoidsReauthenticationAndRestoresCookies(t *testing.T) {
	t.Parallel()

	cache := ista.NewMemoryCache()
	first, err := newAuthenticator(newTransport(successfulLogin(t)...), cache, ista.EngineSettings{}).
		Authenticate(context.Background())
	noError(t, err)

	secondTransport := istatest.NewFakeTransport()
	second, err := newAuthenticator(secondTransport, cache, ista.EngineSettings{}).
		Authenticate(context.Background())
	noError(t, err)

	equal(t, second.CSRFToken(), first.CSRFToken())
	equal(t, len(secondTransport.Requests()), 0)
}

func TestCorruptCachedSessionIsIgnored(t *testing.T) {
	t.Parallel()

	cache := ista.NewMemoryCache()
	cache.Set(context.Background(), "ista:session", map[string]any{
		"csrf":    "x",
		"cookies": map[string]any{"mijn.ista.nl": map[string]any{"a": "not-an-object"}},
	}, time.Minute)

	session, err := newAuthenticator(newTransport(successfulLogin(t)...), cache, ista.EngineSettings{}).
		Authenticate(context.Background())
	noError(t, err)

	equal(t, session.CSRFToken(), "CSRF-TOKEN-PLACEHOLDER")
}

func TestIncompleteCachedSessionsAreIgnored(t *testing.T) {
	t.Parallel()

	validCookies := map[string]any{"mijn.ista.nl": map[string]any{"a": map[string]any{"value": "b", "path": "/"}}}
	entries := map[string]any{
		"empty csrf":    map[string]any{"csrf": "", "cookies": validCookies},
		"missing csrf":  map[string]any{"cookies": validCookies},
		"no cookies":    map[string]any{"csrf": "x", "cookies": map[string]any{}},
		"cookies unset": map[string]any{"csrf": "x"},
		"not an object": []any{"not", "an", "object"},
	}

	for name, entry := range entries {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			cache := ista.NewMemoryCache()
			cache.Set(context.Background(), "ista:session", entry, time.Minute)

			session, err := newAuthenticator(newTransport(successfulLogin(t)...), cache, ista.EngineSettings{}).
				Authenticate(context.Background())
			noError(t, err)

			equal(t, session.CSRFToken(), "CSRF-TOKEN-PLACEHOLDER")
		})
	}
}

func TestCachedSessionKeepsUserKeyAndCreationTime(t *testing.T) {
	t.Parallel()

	for name, createdAt := range map[string]any{
		"float":  42.5,
		"string": " 42.5 ",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			cache := ista.NewMemoryCache()
			cache.Set(context.Background(), "ista:session", map[string]any{
				"csrf":       "tok",
				"user_key":   "key",
				"created_at": createdAt,
				"cookies": map[string]any{
					"mijn.ista.nl": map[string]any{"a": map[string]any{"value": "b", "path": "/"}},
				},
			}, time.Minute)

			session, err := newAuthenticator(istatest.NewFakeTransport(), cache, ista.EngineSettings{}).
				Authenticate(context.Background())
			noError(t, err)

			equal(t, session.UserKey(), "key")
			equal(t, session.CreatedAt(), 42)
		})
	}
}

func TestLoginIgnoresTheCacheAndOverwritesIt(t *testing.T) {
	t.Parallel()

	cache := ista.NewMemoryCache()
	cache.Set(context.Background(), "ista:session", map[string]any{
		"csrf":    "stale",
		"cookies": map[string]any{"mijn.ista.nl": map[string]any{"a": map[string]any{"value": "b", "path": "/"}}},
	}, time.Minute)

	session, err := newAuthenticator(newTransport(successfulLogin(t)...), cache, ista.EngineSettings{}).
		Login(context.Background())
	noError(t, err)

	cached, _ := cache.Get(context.Background(), "ista:session")
	entry, _ := cached.(map[string]any)

	equal(t, session.CSRFToken(), "CSRF-TOKEN-PLACEHOLDER")
	equal(t, entry["csrf"], any("CSRF-TOKEN-PLACEHOLDER"))
}

func TestForgetCachedSessionRemovesTheCacheEntry(t *testing.T) {
	t.Parallel()

	cache := ista.NewMemoryCache()
	cache.Set(context.Background(), "ista:session", map[string]any{"csrf": "stale"}, time.Minute)

	newAuthenticator(istatest.NewFakeTransport(), cache, ista.EngineSettings{}).
		ForgetCachedSession(context.Background())

	isTrue(t, !cache.Has(context.Background(), "ista:session"), "entry is removed")
}

func TestAuthenticationStepsHaveStableLabels(t *testing.T) {
	t.Parallel()

	equal(t, ista.StepLoginPage.String(), "login page")
	equal(t, ista.StepCredentials.String(), "credential submission")
	equal(t, ista.StepOIDCCallback.String(), "OIDC callback")
	equal(t, ista.StepSession.String(), "session establishment")
	equal(t, ista.AuthenticationStep(0).String(), "unknown step 0")
}
