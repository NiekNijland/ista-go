package parser

import (
	"html"
	"strings"
)

var rawTextTags = [...]string{"script", "style", "textarea", "title"} //nolint:gochecknoglobals // immutable lookup table

type tokenizer struct {
	text string
	pos  int
}

func unescape(text string) string {
	return html.UnescapeString(text)
}

func isSpace(b byte) bool {
	switch b {
	case ' ', '\t', '\n', '\r', '\f':
		return true
	default:
		return false
	}
}

func isLetter(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

// next consumes one token and reports it to the builder. It returns false at the end of input.
func (t *tokenizer) next(builder *documentBuilder) bool {
	if t.pos >= len(t.text) {
		return false
	}

	if t.text[t.pos] == '<' {
		t.markup(builder)

		return true
	}

	end := strings.IndexByte(t.text[t.pos:], '<')
	if end < 0 {
		end = len(t.text) - t.pos
	}

	builder.text(t.text[t.pos : t.pos+end])
	t.pos += end

	return true
}

func byteAt(text string, index int) byte {
	if index < len(text) {
		return text[index]
	}

	return 0
}

func (t *tokenizer) markup(builder *documentBuilder) {
	rest := t.text[t.pos:]
	second := byteAt(rest, len("<"))

	switch {
	case strings.HasPrefix(rest, "<!--"):
		t.skipComment()
	case second == '!' || second == '?':
		t.skipPast('>')
	case second == '/' && isLetter(byteAt(rest, len("</"))):
		t.endTag(builder)
	case second == '/':
		t.skipPast('>')
	case isLetter(second):
		t.startTag(builder)
	default:
		builder.text("<")
		t.pos++
	}
}

func (t *tokenizer) skipComment() {
	end := strings.Index(t.text[t.pos+len("<!--"):], "-->")
	if end < 0 {
		t.pos = len(t.text)

		return
	}

	t.pos += len("<!--") + end + len("-->")
}

func (t *tokenizer) skipPast(marker byte) {
	end := strings.IndexByte(t.text[t.pos:], marker)
	if end < 0 {
		t.pos = len(t.text)

		return
	}

	t.pos += end + 1
}

func (t *tokenizer) readName() string {
	start := t.pos

	for t.pos < len(t.text) && !isSpace(t.text[t.pos]) && t.text[t.pos] != '/' && t.text[t.pos] != '>' {
		t.pos++
	}

	return strings.ToLower(t.text[start:t.pos])
}

func (t *tokenizer) endTag(builder *documentBuilder) {
	t.pos += len("</")
	name := t.readName()
	t.skipPast('>')
	builder.endTag(name)
}

func (t *tokenizer) startTag(builder *documentBuilder) {
	t.pos++
	name := t.readName()
	attributes := t.readAttributes()

	builder.startTag(name, attributes)

	for _, raw := range rawTextTags {
		if name == raw {
			t.skipRawText(name)

			return
		}
	}
}

func (t *tokenizer) skipRawText(name string) {
	for {
		index := strings.Index(t.text[t.pos:], "</")
		if index < 0 {
			t.pos = len(t.text)

			return
		}

		t.pos += index
		candidate := t.text[t.pos+len("</"):]

		if len(candidate) >= len(name) && strings.EqualFold(candidate[:len(name)], name) {
			return
		}

		t.pos += len("</")
	}
}

func (t *tokenizer) skipSpaces() {
	for t.pos < len(t.text) && isSpace(t.text[t.pos]) {
		t.pos++
	}
}

func (t *tokenizer) readAttributes() Attributes {
	attributes := make(Attributes)

	for {
		t.skipSpaces()

		if t.pos >= len(t.text) {
			return attributes
		}

		switch t.text[t.pos] {
		case '>':
			t.pos++

			return attributes
		case '/':
			t.pos++

			continue
		}

		attribute := t.readAttribute()
		if _, seen := attributes[attribute.name]; !seen {
			attributes[attribute.name] = attribute.value
		}
	}
}

type attribute struct {
	name  string
	value string
}

func (t *tokenizer) readAttribute() attribute {
	start := t.pos

	for t.pos < len(t.text) && !isSpace(t.text[t.pos]) && t.text[t.pos] != '=' &&
		t.text[t.pos] != '>' && t.text[t.pos] != '/' {
		t.pos++
	}

	name := strings.ToLower(t.text[start:t.pos])

	if t.pos == start {
		t.pos++

		return attribute{}
	}

	t.skipSpaces()

	if t.pos >= len(t.text) || t.text[t.pos] != '=' {
		return attribute{name: name}
	}

	t.pos++
	t.skipSpaces()

	return attribute{name: name, value: t.readValue()}
}

func (t *tokenizer) readValue() string {
	if t.pos >= len(t.text) {
		return ""
	}

	if quote := t.text[t.pos]; quote == '"' || quote == '\'' {
		t.pos++

		end := strings.IndexByte(t.text[t.pos:], quote)
		if end < 0 {
			end = len(t.text) - t.pos
		}

		value := t.text[t.pos : t.pos+end]
		t.pos += min(end+1, len(t.text)-t.pos)

		return unescapeAttribute(value)
	}

	start := t.pos
	for t.pos < len(t.text) && !isSpace(t.text[t.pos]) && t.text[t.pos] != '>' {
		t.pos++
	}

	return unescapeAttribute(t.text[start:t.pos])
}

// unescapeAttribute decodes character references that end in a semicolon. A bare ampersand, as in
// the query string of a URL, stays as it is, which is also what browsers do for the ambiguous
// cases.
func unescapeAttribute(value string) string {
	if !strings.Contains(value, "&") {
		return value
	}

	var builder strings.Builder

	for index := 0; index < len(value); {
		if value[index] != '&' {
			builder.WriteByte(value[index])

			index++

			continue
		}

		end := referenceEnd(value, index)
		if end < 0 {
			builder.WriteByte('&')

			index++

			continue
		}

		builder.WriteString(html.UnescapeString(value[index:end]))

		index = end
	}

	return builder.String()
}

const maxReferenceLength = 32

func referenceEnd(value string, start int) int {
	limit := min(len(value), start+maxReferenceLength)

	for index := start + 1; index < limit; index++ {
		switch char := value[index]; {
		case char == ';':
			if index > start+1 {
				return index + 1
			}

			return -1
		case isLetter(char), char >= '0' && char <= '9', char == '#':
		default:
			return -1
		}
	}

	return -1
}
