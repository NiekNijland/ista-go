// Package cookies holds a minimal per-host cookie jar. The hosts mijn.ista.nl and login.ista.com
// each keep their own cookies and must not see each other's.
package cookies

import (
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/NiekNijland/ista-go/internal/httpdate"
)

type cookie struct {
	name  string
	value string
	path  string
}

type hostCookies struct {
	host    string
	cookies []cookie
}

// Jar stores cookies per host. The zero value is an empty jar. It is not safe for concurrent
// use; the caller serialises access.
type Jar struct {
	hosts []hostCookies
}

// String hides the cookies, which can hold the session.
func (j *Jar) String() string {
	return "cookies.Jar{hosts: " + strconv.Itoa(len(j.hosts)) + "}"
}

// GoString hides the cookies, which can hold the session.
func (j *Jar) GoString() string {
	return j.String()
}

type parsedCookie struct {
	name   string
	value  string
	path   string
	remove bool
}

func parseCookie(header string, now time.Time) (parsedCookie, bool) {
	parts := strings.Split(header, ";")

	name, value, found := strings.Cut(strings.TrimSpace(parts[0]), "=")
	if !found {
		return parsedCookie{}, false
	}

	name = strings.TrimSpace(name)
	value = strings.TrimSpace(value)

	if name == "" {
		return parsedCookie{}, false
	}

	parsed := parsedCookie{name: name, value: value, path: "/", remove: value == ""}

	for _, attribute := range parts[1:] {
		parsed.applyAttribute(strings.TrimSpace(attribute), now)
	}

	return parsed, true
}

func (p *parsedCookie) applyAttribute(attribute string, now time.Time) {
	name, value, _ := strings.Cut(attribute, "=")
	value = strings.TrimSpace(value)

	switch strings.ToLower(strings.TrimSpace(name)) {
	case "path":
		if strings.HasPrefix(value, "/") {
			p.path = value
		}
	case "max-age":
		if age, err := strconv.ParseInt(value, 10, 64); err == nil && age <= 0 {
			p.remove = true
		}
	case "expires":
		if at, ok := httpdate.Parse(value); ok && time.Unix(at, 0).Before(now) {
			p.remove = true
		}
	}
}

func hostOf(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}

	return strings.ToLower(parsed.Hostname())
}

// Capture stores the cookies of the Set-Cookie headers of a response to rawURL. A cookie with an
// empty value, Max-Age of zero or less, or an Expires in the past removes the cookie.
func (j *Jar) Capture(rawURL string, setCookieHeaders []string, now time.Time) {
	host := hostOf(rawURL)
	if host == "" {
		return
	}

	for _, header := range setCookieHeaders {
		if parsed, ok := parseCookie(header, now); ok {
			j.apply(host, parsed)
		}
	}
}

func (j *Jar) apply(host string, parsed parsedCookie) {
	position := slices.IndexFunc(j.hosts, func(entry hostCookies) bool { return entry.host == host })

	if parsed.remove {
		if position >= 0 {
			entry := &j.hosts[position]
			entry.cookies = slices.DeleteFunc(entry.cookies, func(existing cookie) bool {
				return existing.name == parsed.name
			})
		}

		return
	}

	fresh := cookie{name: parsed.name, value: parsed.value, path: parsed.path}

	if position < 0 {
		j.hosts = append(j.hosts, hostCookies{host: host, cookies: []cookie{fresh}})

		return
	}

	entry := &j.hosts[position]

	if index := slices.IndexFunc(entry.cookies, func(existing cookie) bool {
		return existing.name == parsed.name
	}); index >= 0 {
		entry.cookies[index] = fresh

		return
	}

	entry.cookies = append(entry.cookies, fresh)
}

func pathMatches(requestPath, cookiePath string) bool {
	return requestPath == cookiePath ||
		strings.HasPrefix(requestPath, strings.TrimRight(cookiePath, "/")+"/")
}

// HeaderFor returns the Cookie header value for a request to rawURL: the cookies of that host
// whose path matches, most specific path first.
func (j *Jar) HeaderFor(rawURL string) (string, bool) {
	host := hostOf(rawURL)

	requestPath := "/"
	if parsed, err := url.Parse(rawURL); err == nil && parsed.EscapedPath() != "" {
		requestPath = parsed.EscapedPath()
	}

	index := slices.IndexFunc(j.hosts, func(entry hostCookies) bool { return entry.host == host })
	if index < 0 {
		return "", false
	}

	var matching []cookie

	for _, candidate := range j.hosts[index].cookies {
		if pathMatches(requestPath, candidate.path) {
			matching = append(matching, candidate)
		}
	}

	if len(matching) == 0 {
		return "", false
	}

	sort.SliceStable(matching, func(a, b int) bool {
		return len(matching[a].path) > len(matching[b].path)
	})

	pairs := make([]string, 0, len(matching))
	for _, candidate := range matching {
		pairs = append(pairs, candidate.name+"="+candidate.value)
	}

	return strings.Join(pairs, "; "), true
}

// ToValue exports the jar as {host: {name: {value, path}}}, the shape stored in the session
// cache.
func (j *Jar) ToValue() map[string]any {
	hosts := make(map[string]any, len(j.hosts))

	for _, entry := range j.hosts {
		cookies := make(map[string]any, len(entry.cookies))

		for _, candidate := range entry.cookies {
			cookies[candidate.name] = map[string]any{"value": candidate.value, "path": candidate.path}
		}

		hosts[entry.host] = cookies
	}

	return hosts
}

// ReplaceWith replaces the jar with an export made by ToValue. It returns false and leaves the
// jar untouched when the shape is not valid.
func (j *Jar) ReplaceWith(value any) bool {
	parsed, ok := parseExport(value)
	if !ok {
		return false
	}

	j.hosts = parsed

	return true
}

func parseExport(value any) ([]hostCookies, bool) {
	hosts, ok := value.(map[string]any)
	if !ok {
		return nil, false
	}

	parsed := make([]hostCookies, 0, len(hosts))

	for _, host := range sortedKeys(hosts) {
		cookies, isObject := hosts[host].(map[string]any)
		if !isObject {
			return nil, false
		}

		entry := hostCookies{host: host}

		for _, name := range sortedKeys(cookies) {
			fields, isFields := cookies[name].(map[string]any)
			if !isFields {
				return nil, false
			}

			cookieValue, valueOK := fields["value"].(string)
			cookiePath, pathOK := fields["path"].(string)

			if !valueOK || !pathOK {
				return nil, false
			}

			entry.cookies = append(entry.cookies, cookie{name: name, value: cookieValue, path: cookiePath})
		}

		parsed = append(parsed, entry)
	}

	return parsed, true
}

func sortedKeys(values map[string]any) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}

	sort.Strings(keys)

	return keys
}

// Clear removes every cookie.
func (j *Jar) Clear() {
	j.hosts = nil
}

// IsEmpty reports whether the jar holds no host at all.
func (j *Jar) IsEmpty() bool {
	return len(j.hosts) == 0
}
