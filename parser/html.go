package parser

import (
	"strings"
)

// Attributes holds the attributes of one element: lower-cased names, entity-decoded values.
type Attributes map[string]string

// Field is one name and value pair of a form.
type Field struct {
	Name  string
	Value string
}

// SelectOption is an option of a select element.
type SelectOption struct {
	// Value is the value attribute, or the label when there is none.
	Value string
	// Label is the trimmed, entity-decoded text.
	Label string
	// Selected reports whether the selected attribute is present.
	Selected bool
}

// Form is a form element with its inputs.
type Form struct {
	attributes Attributes
	inputs     []Attributes
}

// ID returns the id attribute.
func (f Form) ID() (string, bool) {
	id, ok := f.attributes["id"]

	return id, ok
}

// Action returns the action attribute, or false when it is absent or empty.
func (f Form) Action() (string, bool) {
	action := f.attributes["action"]

	return action, action != ""
}

// HasInputNamed reports whether an input with the given name exists.
func (f Form) HasInputNamed(name string) bool {
	for _, input := range f.inputs {
		if candidate, ok := input["name"]; ok && candidate == name {
			return true
		}
	}

	return false
}

// HiddenFields returns the name and value pairs of the hidden inputs in document order. A later
// input with the same name overrides the value but keeps the position of the first.
func (f Form) HiddenFields() []Field {
	var fields []Field

	for _, input := range f.inputs {
		name := input["name"]
		if name == "" || !strings.EqualFold(input["type"], "hidden") {
			continue
		}

		found := false

		for index := range fields {
			if fields[index].Name == name {
				fields[index].Value = input["value"]
				found = true

				break
			}
		}

		if !found {
			fields = append(fields, Field{Name: name, Value: input["value"]})
		}
	}

	return fields
}

type selectElement struct {
	attributes Attributes
	options    []SelectOption
}

// Document is a parsed HTML document or fragment.
type Document struct {
	forms   []Form
	inputs  []Attributes
	metas   []Attributes
	selects []selectElement
}

// Parse parses the HTML. It never fails; garbage in yields an empty document.
//
// The parser is deliberately small: it tokenises tags, ignores comments, doctypes and the content
// of script, style, textarea and title elements, and collects the forms (a form element runs to
// its end tag, a nested form start tag is ignored), inputs, meta tags and select options that
// the portal pages need.
func Parse(text string) Document {
	var builder documentBuilder

	tokens := tokenizer{text: text}
	for tokens.next(&builder) {
	}

	builder.finish()

	return Document{forms: builder.forms, inputs: builder.inputs, metas: builder.metas, selects: builder.selects}
}

// Forms returns all forms in document order.
func (d Document) Forms() []Form {
	return append([]Form(nil), d.forms...)
}

// InputByIDOrName returns the attributes of the first input in the document that has the given
// id or name, wherever it sits.
func (d Document) InputByIDOrName(idOrName string) (Attributes, bool) {
	for _, input := range d.inputs {
		if id, ok := input["id"]; ok && id == idOrName {
			return input, true
		}

		if name, ok := input["name"]; ok && name == idOrName {
			return input, true
		}
	}

	return nil, false
}

// MetaContent returns the content of the first meta tag with the given name.
func (d Document) MetaContent(name string) (string, bool) {
	for _, meta := range d.metas {
		if candidate, ok := meta["name"]; ok && candidate == name {
			content, hasContent := meta["content"]

			return content, hasContent
		}
	}

	return "", false
}

// SelectOptions returns the options of the first select with the given id or name.
func (d Document) SelectOptions(idOrName string) []SelectOption {
	for _, element := range d.selects {
		if element.attributes["id"] == idOrName || element.attributes["name"] == idOrName {
			return append([]SelectOption(nil), element.options...)
		}
	}

	return nil
}

type documentBuilder struct {
	forms   []Form
	inputs  []Attributes
	metas   []Attributes
	selects []selectElement

	form           *Form
	selectNode     *selectElement
	option         *SelectOption
	optionValue    string
	optionHasValue bool
	optionText     strings.Builder
}

func (b *documentBuilder) startTag(name string, attributes Attributes) {
	switch name {
	case "form":
		if b.form == nil {
			b.form = &Form{attributes: attributes}
		}
	case "input":
		b.inputs = append(b.inputs, attributes)

		if b.form != nil {
			b.form.inputs = append(b.form.inputs, attributes)
		}
	case "meta":
		b.metas = append(b.metas, attributes)
	case "select":
		b.closeSelect()
		b.selectNode = &selectElement{attributes: attributes}
	case "option":
		b.closeOption()

		if b.selectNode != nil {
			_, selected := attributes["selected"]
			b.option = &SelectOption{Selected: selected}
			b.optionValue, b.optionHasValue = attributes["value"]
		}
	}
}

func (b *documentBuilder) endTag(name string) {
	switch name {
	case "form":
		if b.form != nil {
			b.forms = append(b.forms, *b.form)
			b.form = nil
		}
	case "option":
		b.closeOption()
	case "select":
		b.closeSelect()
	}
}

func (b *documentBuilder) text(content string) {
	if b.option != nil {
		b.optionText.WriteString(content)
	}
}

func (b *documentBuilder) closeOption() {
	if b.option == nil || b.selectNode == nil {
		b.option = nil
		b.optionText.Reset()

		return
	}

	b.option.Label = strings.TrimSpace(unescape(b.optionText.String()))

	b.option.Value = b.optionValue
	if !b.optionHasValue {
		b.option.Value = b.option.Label
	}

	b.selectNode.options = append(b.selectNode.options, *b.option)
	b.option = nil
	b.optionText.Reset()
}

func (b *documentBuilder) closeSelect() {
	b.closeOption()

	if b.selectNode != nil {
		b.selects = append(b.selects, *b.selectNode)
		b.selectNode = nil
	}
}

func (b *documentBuilder) finish() {
	b.closeSelect()

	if b.form != nil {
		b.forms = append(b.forms, *b.form)
		b.form = nil
	}
}
