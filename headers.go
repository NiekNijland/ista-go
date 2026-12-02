package ista

import (
	"sort"
	"strings"
)

const (
	userAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) " +
		"Chrome/131.0.0.0 Safari/537.36"
	documentAccept = "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,*/*;q=0.8"
	apiOrigin      = "https://mijn.ista.nl"

	// The Authorization value is a static constant from the portal's own JavaScript (base64 of a
	// joke string), not a secret.
	apiAuthorization = "Bearer aSB3YW50IGEgdGFzdHkgY29va2ll"
	// The CSRF header carries the CSRF token of the authenticated page.
	csrfHeader = "X-CSRF-TOKEN-ista-NL_TP"
)

// The browser headers are decided in this single place.
//
// The portal mijn.ista.nl answers 401 with an empty body to any request that lacks browser navigation
// headers (verified 2026-12-02: Sec-Fetch-Mode and friends are what matters, a bare User-Agent
// is not enough).
func browserHeaders(request engineRequest, overrides map[string]string) []Header {
	headers := []Header{
		{Name: "User-Agent", Value: userAgent},
		{Name: "Accept-Language", Value: "nl-NL,nl;q=0.9,en-US;q=0.8,en;q=0.7"},
	}

	switch request.kind {
	case kindNavigation, kindFormSubmission:
		headers = append(headers, navigationHeaders(request)...)
	case kindAPI:
		headers = append(headers, apiHeaders(request)...)
	}

	names := make([]string, 0, len(overrides))
	for name := range overrides {
		names = append(names, name)
	}

	sort.Strings(names)

	for _, name := range names {
		headers = setHeader(headers, name, overrides[name])
	}

	return headers
}

func setHeader(headers []Header, name, value string) []Header {
	kept := headers[:0:0]

	for _, header := range headers {
		if !strings.EqualFold(header.Name, name) {
			kept = append(kept, header)
		}
	}

	return append(kept, Header{Name: name, Value: value})
}

func navigationHeaders(request engineRequest) []Header {
	headers := []Header{
		{Name: "Accept", Value: documentAccept},
		{Name: "Upgrade-Insecure-Requests", Value: "1"},
		{Name: "Sec-Fetch-Dest", Value: "document"},
		{Name: "Sec-Fetch-Mode", Value: "navigate"},
		{Name: "Sec-Fetch-Site", Value: fetchSite(request.URL, request.Referer, request.hasReferer)},
		{Name: "Sec-Fetch-User", Value: "?1"},
	}

	if request.hasReferer {
		headers = append(headers, Header{Name: "Referer", Value: request.Referer})

		if request.kind == kindFormSubmission {
			headers = append(headers, Header{Name: "Origin", Value: originOf(request.Referer)})
		}
	}

	return headers
}

func apiHeaders(request engineRequest) []Header {
	headers := []Header{
		{Name: "Accept", Value: "application/json, text/plain, */*"},
		{Name: "Content-Type", Value: "application/json"},
		{Name: "Authorization", Value: apiAuthorization},
		{Name: "Origin", Value: apiOrigin},
		{Name: "Referer", Value: apiOrigin + "/Home"},
		{Name: "Sec-Fetch-Dest", Value: "empty"},
		{Name: "Sec-Fetch-Mode", Value: "cors"},
		{Name: "Sec-Fetch-Site", Value: "same-origin"},
	}

	if request.hasCSRFToken {
		headers = append(headers, Header{Name: csrfHeader, Value: request.csrfToken})
	}

	return headers
}

func fetchSite(rawURL, referer string, hasReferer bool) string {
	switch {
	case !hasReferer:
		return "none"
	case originOf(rawURL) == originOf(referer):
		return "same-origin"
	default:
		return "cross-site"
	}
}
