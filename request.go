package ista

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

type requestKind int

const (
	kindNavigation requestKind = iota + 1
	kindFormSubmission
	kindAPI
)

func (k requestKind) String() string {
	switch k {
	case kindNavigation:
		return "navigation"
	case kindFormSubmission:
		return "form submission"
	case kindAPI:
		return "api"
	default:
		return "unknown"
	}
}

type engineRequest struct {
	Method       Method
	URL          string
	Step         string
	kind         requestKind
	form         []FormField
	payload      any
	hasPayload   bool
	Referer      string
	hasReferer   bool
	Retry        bool
	csrfToken    string
	hasCSRFToken bool
}

func newEngineRequest(method Method, rawURL, step string, kind requestKind) engineRequest {
	return engineRequest{Method: method, URL: rawURL, Step: step, kind: kind, Retry: true}
}

func navigateRequest(rawURL, step, referer string) engineRequest {
	request := newEngineRequest(MethodGet, rawURL, step, kindNavigation)
	request.Referer = referer
	request.hasReferer = referer != ""

	return request
}

func submitFormRequest(rawURL, step string, fields []FormField, referer string, retry bool) engineRequest {
	request := newEngineRequest(MethodPost, rawURL, step, kindFormSubmission)
	request.form = fields
	request.Referer = referer
	request.hasReferer = true
	request.Retry = retry

	return request
}

func apiRequest(rawURL, step string, payload any, csrfToken string) engineRequest {
	request := newEngineRequest(MethodPost, rawURL, step, kindAPI)
	request.payload = payload
	request.hasPayload = true
	request.csrfToken = csrfToken
	request.hasCSRFToken = true

	return request
}

func apiGetRequest(rawURL, step string) engineRequest {
	return newEngineRequest(MethodGet, rawURL, step, kindAPI)
}

func pageRequest(rawURL, step, referer string) engineRequest {
	return navigateRequest(rawURL, step, referer)
}

func (r engineRequest) redirectedTo(target string, status int) engineRequest {
	if status == http.StatusTemporaryRedirect || status == http.StatusPermanentRedirect || r.Method == MethodGet {
		r.URL = target

		return r
	}

	next := newEngineRequest(MethodGet, target, r.Step, kindNavigation)
	next.Referer = r.Referer
	next.hasReferer = r.hasReferer
	next.Retry = r.Retry

	return next
}

func (r engineRequest) String() string {
	return fmt.Sprintf("engineRequest{%s %s step: %s kind: %s retry: %t}", r.Method, r.URL, r.Step, r.kind, r.Retry)
}

type engineResponse struct {
	status int
	body   string
	url    string
}

func (r engineResponse) String() string {
	return fmt.Sprintf("engineResponse{%d %s body: %d bytes}", r.status, r.url, len(r.body))
}

func encodeForm(fields []FormField) string {
	parts := make([]string, 0, len(fields))
	for _, field := range fields {
		parts = append(parts, formEscape(field.Name)+"="+formEscape(field.Value))
	}

	return strings.Join(parts, "&")
}

func formEscape(text string) string {
	const hex = "0123456789ABCDEF"

	var builder strings.Builder

	for index := range len(text) {
		char := text[index]

		switch {
		case char >= 'a' && char <= 'z', char >= 'A' && char <= 'Z', char >= '0' && char <= '9',
			char == '*', char == '-', char == '.', char == '_':
			builder.WriteByte(char)
		case char == ' ':
			builder.WriteByte('+')
		default:
			builder.WriteByte('%')
			builder.WriteByte(hex[char>>4])
			builder.WriteByte(hex[char&0x0f])
		}
	}

	return builder.String()
}

func originOf(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return ""
	}

	host := strings.ToLower(parsed.Hostname())
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}

	port := parsed.Port()
	if port == "" || (parsed.Scheme == schemeHTTPS && port == "443") || (parsed.Scheme == schemeHTTP && port == "80") {
		return strings.ToLower(parsed.Scheme) + "://" + host
	}

	return strings.ToLower(parsed.Scheme) + "://" + host + ":" + port
}
