package ista

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/NiekNijland/ista-go/internal/jsonval"
	"github.com/NiekNijland/ista-go/parser"
)

const (
	entryURL         = "https://mijn.ista.nl/home/login"
	sessionCacheKey  = "ista:session"
	sessionMarkerID  = "__twj_"
	userKeyID        = "__ukey_"
	keycloakFormID   = "kc-form-login"
	stepLoginPage    = "login page"
	stepPostLogin    = "credential submission"
	stepOIDCCallback = "OIDC callback"
)

var trustedHosts = [...]string{"mijn.ista.nl", "login.ista.com"} //nolint:gochecknoglobals // immutable allow-list

// authenticator logs in through the OpenID Connect flow of mijn.ista.nl:
//
//  1. GET /home/login (browser navigation headers required) redirects to the Keycloak login page
//     on login.ista.com.
//  2. The username and password are posted to the form action of that page.
//  3. Keycloak answers with a form_post page; its hidden fields are posted to /signin-oidc,
//     which sets the session cookies and redirects to /Home.
//  4. The /Home page carries the CSRF token in <meta name="csrf-token">. There is no JWT any
//     more: the session is the set of cookies held by the engine plus that CSRF token.
//
// This login chain is unverified against the live site: the credential POST and the
// /signin-oidc callback are only covered by offline tests shaped like the live flow. Errors
// state the failing step and HTTP status, never credentials, cookies, tokens or response
// bodies.
type authenticator struct {
	engine   *engine
	cache    cacheStore
	username string
	password string
}

func newAuthenticator(eng *engine, cache cacheStore, username, password string) *authenticator {
	return &authenticator{engine: eng, cache: cache, username: username, password: password}
}

func (a *authenticator) String() string {
	return "ista.authenticator{}"
}

func (a *authenticator) GoString() string {
	return a.String()
}

// Authenticate restores the cached session (cookies and CSRF token) when there is one,
// otherwise logs in.
func (a *authenticator) Authenticate(ctx context.Context) (session, error) {
	if restored, ok := a.RestoreCachedSession(ctx); ok {
		return restored, nil
	}

	return a.Login(ctx)
}

// Login runs the full login flow, ignoring any cached session.
func (a *authenticator) Login(ctx context.Context) (session, error) {
	a.engine.ResetSession()

	loginPage, err := a.request(ctx,
		navigateRequest(entryURL, stepLoginPage, ""), StepLoginPage)
	if err != nil {
		return session{}, err
	}

	callbackPage, err := a.submitCredentials(ctx, loginPage)
	if err != nil {
		return session{}, err
	}

	homePage := callbackPage
	if !isAuthenticatedPage(parser.Parse(callbackPage.body)) {
		homePage, err = a.submitOIDCCallback(ctx, callbackPage)
		if err != nil {
			return session{}, err
		}
	}

	established, err := a.extractSession(homePage.body)
	if err != nil {
		return session{}, err
	}

	a.RememberSession(ctx, established)

	return established, nil
}

// ForgetCachedSession removes the cached session.
func (a *authenticator) ForgetCachedSession(ctx context.Context) {
	a.cache.forget(ctx, sessionCacheKey)
}

// RememberSession persists the session together with the cookies currently held by the engine.
func (a *authenticator) RememberSession(ctx context.Context, s session) {
	a.cache.store(ctx, sessionCacheKey, map[string]any{
		"csrf":       s.csrfToken,
		"user_key":   s.userKey,
		"created_at": float64(s.createdAt.UnixNano()) / float64(time.Second),
		"cookies":    a.engine.ExportCookies(),
	})
}

// RestoreCachedSession restores the cached session into the engine, or returns false when there
// is none or it is not valid.
func (a *authenticator) RestoreCachedSession(ctx context.Context) (session, bool) {
	data, ok := fetchCached(ctx, a.cache, sessionCacheKey, func(value map[string]any) (map[string]any, bool) {
		return value, true
	})
	if !ok {
		return session{}, false
	}

	csrf, _ := data["csrf"].(string)
	cookies, isObject := data["cookies"].(map[string]any)

	if csrf == "" || !isObject || len(cookies) == 0 || !a.engine.ImportCookies(cookies) {
		return session{}, false
	}

	userKey, _ := data["user_key"].(string)

	return session{csrfToken: csrf, userKey: userKey, createdAt: createdAtOf(data["created_at"])}, true
}

func createdAtOf(value any) time.Time {
	seconds := 0.0

	if text, ok := value.(string); ok {
		if parsed, err := strconv.ParseFloat(strings.TrimSpace(text), 64); err == nil {
			seconds = parsed
		}
	} else {
		seconds = jsonval.CastFloat(value)
	}

	whole, fraction := math.Modf(seconds)

	return time.Unix(int64(whole), int64(fraction*float64(time.Second)))
}

func (a *authenticator) submitCredentials(ctx context.Context, loginPage engineResponse) (engineResponse, error) {
	form, ok := findLoginForm(parser.Parse(loginPage.body))
	if !ok {
		return engineResponse{}, authenticationError(
			"Ista authentication failed at step \"login page\": login form not found in the response. "+
				"The authentication flow of mijn.ista.nl may have changed.",
			StepLoginPage, loginPage.status)
	}

	action, err := resolveAction(form, loginPage.url, StepCredentials)
	if err != nil {
		return engineResponse{}, err
	}

	fields := form.HiddenFields()
	fields = upsertField(fields, "username", a.username)
	fields = upsertField(fields, "password", a.password)

	response, err := a.request(ctx,
		submitFormRequest(action, stepPostLogin, toFormFields(fields), loginPage.url, false),
		StepCredentials)
	if err != nil {
		return engineResponse{}, err
	}

	if _, again := findLoginForm(parser.Parse(response.body)); again {
		return engineResponse{}, authenticationError(
			"Ista authentication failed at step \"credential submission\": the login form was returned again. "+
				"The username or password was probably rejected.",
			StepCredentials, response.status)
	}

	return response, nil
}

func (a *authenticator) submitOIDCCallback(ctx context.Context, callbackPage engineResponse) (engineResponse, error) {
	var form parser.Form

	found := false

	for _, candidate := range parser.Parse(callbackPage.body).Forms() {
		if len(candidate.HiddenFields()) > 0 {
			form = candidate
			found = true

			break
		}
	}

	if !found {
		return engineResponse{}, authenticationError(
			"Ista authentication failed at step \"credential submission\": OIDC callback form not found in the response. "+
				"The authentication flow of mijn.ista.nl may have changed.",
			StepCredentials, callbackPage.status)
	}

	action, err := resolveAction(form, callbackPage.url, StepOIDCCallback)
	if err != nil {
		return engineResponse{}, err
	}

	return a.request(ctx,
		submitFormRequest(action, stepOIDCCallback, toFormFields(form.HiddenFields()), callbackPage.url, true),
		StepOIDCCallback)
}

func (a *authenticator) extractSession(page string) (session, error) {
	document := parser.Parse(page)

	csrf, ok := csrfTokenFrom(document)
	if !ok {
		return session{}, authenticationError(
			"Ista authentication failed at step \"session establishment\": CSRF token not found on the home page. "+
				"The login probably did not complete or the HTML structure of mijn.ista.nl changed.",
			StepSession, 0)
	}

	if !hasSessionMarker(document) {
		return session{}, authenticationError(
			"Ista authentication failed at step \"session establishment\": "+
				"the home page does not look authenticated (session marker missing).",
			StepSession, 0)
	}

	userKeyInput, _ := document.InputByIDOrName(userKeyID)

	return session{csrfToken: csrf, userKey: userKeyInput["value"], createdAt: a.engine.Now()}, nil
}

func (a *authenticator) request(ctx context.Context, request engineRequest, step AuthenticationStep) (engineResponse, error) {
	response, err := a.engine.Send(ctx, request)
	if err == nil {
		return response, nil
	}

	var failure *Error
	if !errors.As(err, &failure) || !failure.Kind.isA(KindHTTP) {
		return engineResponse{}, err
	}

	hint := ""
	if failure.Status == 401 && step == StepLoginPage {
		hint = " The server treated the request as a non-browser client."
	}

	return engineResponse{}, &Error{
		Kind: KindAuthentication,
		Message: fmt.Sprintf("Ista authentication failed at step %q (HTTP %d).%s",
			step, failure.Status, hint),
		AuthStep: step,
		Status:   failure.Status,
		Cause:    failure,
	}
}

func upsertField(fields []parser.Field, name, value string) []parser.Field {
	for index := range fields {
		if fields[index].Name == name {
			fields[index].Value = value

			return fields
		}
	}

	return append(fields, parser.Field{Name: name, Value: value})
}

func toFormFields(fields []parser.Field) []FormField {
	converted := make([]FormField, 0, len(fields))
	for _, field := range fields {
		converted = append(converted, FormField(field))
	}

	return converted
}

func findLoginForm(document parser.Document) (parser.Form, bool) {
	var fallback parser.Form

	hasFallback := false

	for _, form := range document.Forms() {
		if id, ok := form.ID(); ok && id == keycloakFormID {
			return form, true
		}

		if !hasFallback && form.HasInputNamed("username") && form.HasInputNamed("password") {
			fallback = form
			hasFallback = true
		}
	}

	return fallback, hasFallback
}

func resolveAction(form parser.Form, pageURL string, step AuthenticationStep) (string, error) {
	untrusted := authenticationError(
		fmt.Sprintf("Ista authentication failed at step %q: the form posts to an untrusted address. "+
			"The authentication flow of mijn.ista.nl may have changed.", step),
		step, 0)

	target := pageURL

	if action, ok := form.Action(); ok {
		base, err := url.Parse(pageURL)
		if err != nil {
			return "", untrusted
		}

		resolved, err := base.Parse(action)
		if err != nil {
			return "", untrusted
		}

		target = resolved.String()
	}

	parsed, err := url.Parse(target)
	if err != nil || parsed.Scheme != schemeHTTPS {
		return "", untrusted
	}

	host := strings.ToLower(parsed.Hostname())
	for _, trusted := range trustedHosts {
		if host == trusted {
			return target, nil
		}
	}

	return "", untrusted
}

func csrfTokenFrom(document parser.Document) (string, bool) {
	token, ok := document.MetaContent("csrf-token")

	return token, ok && token != ""
}

func hasSessionMarker(document parser.Document) bool {
	marker, ok := document.InputByIDOrName(sessionMarkerID)
	if !ok {
		return false
	}

	value, hasValue := marker["value"]

	return hasValue && value != ""
}

func isAuthenticatedPage(document parser.Document) bool {
	_, hasToken := csrfTokenFrom(document)

	return hasToken && hasSessionMarker(document)
}
