package parser_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/NiekNijland/ista-go/parser"
)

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

func fixture(t *testing.T, name string) string {
	t.Helper()

	content, err := fs.ReadFile(os.DirFS(filepath.Join("..", "testdata")), name)
	if err != nil {
		t.Fatalf("fixture %s must exist: %v", name, err)
	}

	return string(content)
}

func TestReadsFormsTolerantly(t *testing.T) {
	t.Parallel()

	document := parser.Parse(
		"<!-- <form id='ghost'></form> --><FORM ID=x ACTION='/a?b=1&amp;c=2'>" +
			"<input value='v' NAME=n TYPE=Hidden><input type=text name=n2></form>")
	forms := document.Forms()

	equal(t, len(forms), 1)

	id, hasID := forms[0].ID()
	action, hasAction := forms[0].Action()

	equal(t, hasID, true)
	equal(t, id, "x")
	equal(t, hasAction, true)
	equal(t, action, "/a?b=1&c=2")
	deepEqual(t, forms[0].HiddenFields(), []parser.Field{{Name: "n", Value: "v"}})
	equal(t, forms[0].HasInputNamed("n2"), true)
	equal(t, forms[0].HasInputNamed("zz"), false)
}

func TestFormWithoutIDOrActionReportsNone(t *testing.T) {
	t.Parallel()

	forms := parser.Parse(`<form action=""><input type=hidden name=a></form>`).Forms()

	_, hasID := forms[0].ID()
	_, hasAction := forms[0].Action()

	equal(t, hasID, false)
	equal(t, hasAction, false)
	deepEqual(t, forms[0].HiddenFields(), []parser.Field{{Name: "a", Value: ""}})
}

func TestLaterHiddenInputOverridesTheValueInPlace(t *testing.T) {
	t.Parallel()

	form := parser.Parse(
		"<form><input type=hidden name=a value=1><input type=hidden name=b value=2>" +
			"<input type=hidden name=a value=3><input type=hidden value=4></form>").Forms()[0]

	deepEqual(t, form.HiddenFields(), []parser.Field{{Name: "a", Value: "3"}, {Name: "b", Value: "2"}})
}

func TestFindsInputsMetaAndOptions(t *testing.T) {
	t.Parallel()

	document := parser.Parse(
		"<meta content='tok' NAME='csrf-token'><meta name='nocontent'><input id=a value=1><input name=b checked>" +
			"<select name=s><option value=x selected>X<option>Y&eacute; </select>")

	token, found := document.MetaContent("csrf-token")
	equal(t, found, true)
	equal(t, token, "tok")

	_, found = document.MetaContent("zz")
	equal(t, found, false)

	_, found = document.MetaContent("nocontent")
	equal(t, found, false)

	input, found := document.InputByIDOrName("a")
	equal(t, found, true)
	equal(t, input["value"], "1")

	checkbox, _ := document.InputByIDOrName("b")
	_, checked := checkbox["checked"]
	equal(t, checked, true)

	_, found = document.InputByIDOrName("zz")
	equal(t, found, false)

	options := document.SelectOptions("s")
	deepEqual(t, options, []parser.SelectOption{
		{Value: "x", Label: "X", Selected: true},
		{Value: "Yé", Label: "Yé", Selected: false},
	})
	equal(t, len(document.SelectOptions("nope")), 0)
}

func TestDuplicateAttributesKeepTheFirstValue(t *testing.T) {
	t.Parallel()

	input, _ := parser.Parse(`<input id=a value=first value=second>`).InputByIDOrName("a")

	equal(t, input["value"], "first")
}

func TestProfileReadsTheFragment(t *testing.T) {
	t.Parallel()

	profile, err := parser.Profile(fixture(t, "profile.html"))
	if err != nil {
		t.Fatal(err)
	}

	equal(t, profile.GivenName, "Jan")
	equal(t, profile.MultiFactorEnabled, true)
	equal(t, profile.Email, "jan.jansen@example.invalid")
}

func TestProfileFailsWithoutTheFields(t *testing.T) {
	t.Parallel()

	_, err := parser.Profile("<html></html>")

	var pageError *parser.Error
	if !errors.As(err, &pageError) {
		t.Fatalf("expected *parser.Error, got %v", err)
	}

	equal(t, pageError.Message,
		"Profile fields not found in the response. The HTML structure of mijn.ista.nl may have changed.")
}

func TestSettingsReadTheSelectedCultureAndOptions(t *testing.T) {
	t.Parallel()

	settings, err := parser.Settings(fixture(t, "settings.html"))
	if err != nil {
		t.Fatal(err)
	}

	equal(t, settings.Culture, "nl-NL")
	equal(t, len(settings.AvailableCultures), 3)
}

func TestSettingsUseTheLastSelectedOptionAndFailWithoutASelector(t *testing.T) {
	t.Parallel()

	settings, err := parser.Settings(
		`<select id=selectedCulture><option value=a selected>A<option value=b selected>B<option value=c>C</select>`)
	if err != nil {
		t.Fatal(err)
	}

	equal(t, settings.Culture, "b")

	none, err := parser.Settings(`<select id=selectedCulture><option value=a>A</select>`)
	if err != nil {
		t.Fatal(err)
	}

	equal(t, none.Culture, "")

	_, err = parser.Settings("<html></html>")
	equal(t, err.Error(),
		"Culture selector not found in the response. The HTML structure of mijn.ista.nl may have changed.")
}

func FuzzParse(f *testing.F) {
	for _, seed := range []string{
		"", "<form><input name=a type=hidden value=1></form>", "<meta name=csrf-token content=x>",
		"<select name=s><option>a<option value=b selected>", "<<<>>>&amp;&#xZZ;", "\x00\xff<form",
	} {
		f.Add(seed)
	}

	f.Fuzz(func(_ *testing.T, text string) {
		document := parser.Parse(text)

		for _, form := range document.Forms() {
			form.HiddenFields()
			form.ID()
			form.Action()
			form.HasInputNamed("username")
		}

		document.InputByIDOrName("__twj_")
		document.MetaContent("csrf-token")
		document.SelectOptions("selectedCulture")

		_, _ = parser.Profile(text)
		_, _ = parser.Settings(text)
	})
}

func TestTokenizerSkipsCommentsDoctypesAndRawText(t *testing.T) {
	t.Parallel()

	document := parser.Parse(`<!DOCTYPE html><?php echo 1 ?><!-- <input name=ghost> --><script>var a = "<input name=script>";</SCRIPT >` +
		`<style>input{}</style><title><input name=title></title><textarea><input name=area></textarea>` +
		`</ stray><  <input name=real>`)

	for _, ghost := range []string{"ghost", "script", "title", "area"} {
		if _, found := document.InputByIDOrName(ghost); found {
			t.Errorf("%s must be skipped", ghost)
		}
	}

	if _, found := document.InputByIDOrName("real"); !found {
		t.Error("the real input is found")
	}
}

func TestUnterminatedConstructsEndTheDocument(t *testing.T) {
	t.Parallel()

	for _, text := range []string{
		"<!-- never closed <input name=a>", "<!doctype", "<script>never closed", "<script></scrip", "<input name='open",
		"<input name=", "<input name", "<input", "<", "</", "<input =x name=a>", "<input / name=a />",
	} {
		parser.Parse(text)
	}

	if _, found := parser.Parse("<input name=a / >").InputByIDOrName("a"); !found {
		t.Error("slashes between attributes are skipped")
	}
}

func TestNestedFormsAreIgnoredAndUnclosedFormsRunToTheEnd(t *testing.T) {
	t.Parallel()

	forms := parser.Parse(
		`<form id=outer><input type=hidden name=a value=1><form id=inner><input type=hidden name=b value=2></form>` +
			`<input type=hidden name=c value=3></form><form id=open><input type=hidden name=d value=4>`).Forms()

	equal(t, len(forms), 2)
	deepEqual(t, forms[0].HiddenFields(), []parser.Field{{Name: "a", Value: "1"}, {Name: "b", Value: "2"}})
	deepEqual(t, forms[1].HiddenFields(), []parser.Field{{Name: "d", Value: "4"}})

	id, _ := forms[0].ID()
	equal(t, id, "outer")
}

func TestAttributeValuesAreDecodedTolerantly(t *testing.T) {
	t.Parallel()

	input, _ := parser.Parse(
		`<input id=a value="x&amp;y &lt;&#65;&#x42; &bogus; & &copy=1 a&b=c" data-x='single "quoted"' DATA-Y=unquoted/ZZ></input>`).
		InputByIDOrName("a")

	equal(t, input["value"], "x&y <AB &bogus; & &copy=1 a&b=c")
	equal(t, input["data-x"], `single "quoted"`)
	equal(t, input["data-y"], "unquoted/ZZ")
}

func TestOptionsOutsideASelectAreIgnoredAndLabelsAreDecoded(t *testing.T) {
	t.Parallel()

	document := parser.Parse(
		`<option value=lost>Lost</option><select id=one><option>First &amp; <b>bold</b> </option>` +
			`<option value=v selected></option><select id=two><option>Second</select><option>after</option>`)

	deepEqual(t, document.SelectOptions("one"), []parser.SelectOption{
		{Value: "First & bold", Label: "First & bold"},
		{Value: "v", Label: "", Selected: true},
	})
	deepEqual(t, document.SelectOptions("two"), []parser.SelectOption{{Value: "Second", Label: "Second"}})
}

func TestScriptContentDoesNotLeakIntoOptionLabels(t *testing.T) {
	t.Parallel()

	options := parser.Parse(`<select name=s><option>A<script>evil()</script>B</option></select>`).SelectOptions("s")

	deepEqual(t, options, []parser.SelectOption{{Value: "AB", Label: "AB"}})
}
