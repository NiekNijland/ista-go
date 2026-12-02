// Package sanitize removes secrets from text that is shown in error messages.
package sanitize

import (
	"strings"
	"unicode"
)

func isStop(r rune) bool {
	switch r {
	case '"', '\'', '<', '>', ')':
		return true
	default:
		return false
	}
}

func isPathChar(r rune) bool {
	return !unicode.IsSpace(r) && r != '?' && r != '#' && !isStop(r)
}

func isQueryChar(r rune) bool {
	return !unicode.IsSpace(r) && !isStop(r)
}

const (
	httpsPrefix = "https://"
	httpPrefix  = "http://"
)

func schemeLen(runes []rune, at int) int {
	end := min(at+len(httpsPrefix), len(runes))
	rest := strings.ToLower(string(runes[at:end]))

	switch {
	case strings.HasPrefix(rest, httpsPrefix):
		return len(httpsPrefix)
	case strings.HasPrefix(rest, httpPrefix):
		return len(httpPrefix)
	default:
		return 0
	}
}

func countWhile(runes []rune, from int, keep func(rune) bool) int {
	count := 0

	for index := from; index < len(runes) && keep(runes[index]); index++ {
		count++
	}

	return count
}

// StripURLQueries removes the query string and fragment of every http(s) URL in a message.
// Transport errors echo the request URL, which for the login flow carries one-time session
// parameters.
func StripURLQueries(message string) string {
	runes := []rune(message)

	var output strings.Builder

	output.Grow(len(message))

	index := 0
	for index < len(runes) {
		scheme := schemeLen(runes, index)
		pathLen := 0

		if scheme > 0 {
			pathLen = countWhile(runes, index+scheme, isPathChar)
		}

		if scheme == 0 || pathLen == 0 {
			output.WriteRune(runes[index])

			index++

			continue
		}

		urlEnd := index + scheme + pathLen
		output.WriteString(string(runes[index:urlEnd]))
		index = urlEnd

		if index < len(runes) && (runes[index] == '?' || runes[index] == '#') {
			index += 1 + countWhile(runes, index+1, isQueryChar)
		}
	}

	return output.String()
}
