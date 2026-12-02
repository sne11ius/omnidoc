package cssbox

import (
	"strings"
	"testing"

	"github.com/nathanstitt/omnidoc/pkg/docx"
	lcssbox "github.com/nathanstitt/omnidoc/pkg/internal/layout/cssbox"
	"github.com/nathanstitt/omnidoc/pkg/internal/style"
)

var boldProps = docx.RunProps{Bold: true, HasBold: true}

// fld builds a complex field: begin, code, separate, the stored result runs, end.
func fld(code string, result ...docx.ParaChild) []docx.ParaChild {
	out := []docx.ParaChild{
		{Run: &docx.Run{FieldChar: docx.FieldCharBegin}},
		{Run: &docx.Run{InstrText: code}},
		{Run: &docx.Run{FieldChar: docx.FieldCharSeparate}},
	}
	out = append(out, result...)
	return append(out, docx.ParaChild{Run: &docx.Run{FieldChar: docx.FieldCharEnd}})
}

func txt(s string) docx.ParaChild { return docx.ParaChild{Run: &docx.Run{Text: s}} }

func para(children ...[]docx.ParaChild) *docx.Paragraph {
	p := &docx.Paragraph{}
	for _, c := range children {
		p.Content = append(p.Content, c...)
	}
	return p
}

// docWith builds a document with p as its default footer (and, if body is set, as
// its body), with sect's page numbering.
func docWith(p *docx.Paragraph, sect docx.SectionProps) *docx.Document {
	sect.PageW, sect.PageH, sect.FooterRefDefault = 12240, 15840, "rIdF"
	return &docx.Document{
		Section: sect,
		Footers: map[string]*docx.HeaderFooter{"rIdF": {Blocks: []docx.Block{{Paragraph: p}}}},
		Body:    []docx.Block{{Paragraph: p}},
	}
}

// texts lists the paragraph's text leaves: the text a box shows where no page is
// known, with "{n/m}" substituted for a page-dependent box shown on page 2 of 5.
func texts(b *lcssbox.Box) string {
	var sb strings.Builder
	var walk func(*lcssbox.Box)
	walk = func(b *lcssbox.Box) {
		if b.Kind == lcssbox.BoxText {
			if b.PageText != nil {
				sb.WriteString("{" + b.PageText(2, 5) + "}")
			} else {
				sb.WriteString(b.Text)
			}
		}
		for _, c := range b.Children {
			walk(c)
		}
	}
	walk(b)
	return sb.String()
}

func footerText(t *testing.T, d *docx.Document) string {
	t.Helper()
	return texts(LowerRunning(d, style.NewResolver(d, nil))[RunningFooterName])
}

func bodyText(d *docx.Document) string {
	return texts(bodyOf(Lower(d, style.NewResolver(d, nil))))
}

// TestFooterPageFieldsArePerPage pins the core behaviour: PAGE and NUMPAGES in a
// footer are recomputed per page (here page 2 of 5) instead of printing the stored
// result, while the body copy of the same paragraph keeps the stored result.
func TestFooterPageFieldsArePerPage(t *testing.T) {
	p := para([]docx.ParaChild{txt("Seite ")}, fld(" PAGE ", txt("1")), []docx.ParaChild{txt(" von ")},
		fld(" NUMPAGES \\* MERGEFORMAT ", txt("1")))
	d := docWith(p, docx.SectionProps{})
	if got, want := footerText(t, d), "Seite {2} von {5}"; got != want {
		t.Errorf("footer = %q, want %q", got, want)
	}
	if got, want := bodyText(d), "Seite 1 von 1"; got != want {
		t.Errorf("body = %q, want %q (stored results)", got, want)
	}
}

// TestFieldResultOverSeveralRuns pins that a stored result split across runs is
// replaced as a whole, and that the number takes the first result run's format.
func TestFieldResultOverSeveralRuns(t *testing.T) {
	p := para(fld(" PAGE ", docx.ParaChild{Run: &docx.Run{Text: "1", Props: boldProps}}, txt("2")))
	d := docWith(p, docx.SectionProps{})
	box := LowerRunning(d, style.NewResolver(d, nil))[RunningFooterName]
	if got := texts(box); got != "{2}" {
		t.Fatalf("footer = %q, want {2}", got)
	}
	leaf := box.Children[0].Children[0]
	if !leaf.Style.Bold || leaf.Text != "12" {
		t.Errorf("number box: bold %v, fallback %q; want bold and the stored \"12\"", leaf.Style.Bold, leaf.Text)
	}
}

// TestFieldFormats pins the number formats: \* switches, w:pgNumType's start and
// format (PAGE only), text-case switches, and that NUMPAGES ignores the section
// format.
func TestFieldFormats(t *testing.T) {
	cases := []struct {
		code string
		sect docx.SectionProps
		want string // on page 2 of 5
	}{
		{` PAGE \* roman `, docx.SectionProps{}, "{ii}"},
		{` PAGE \* ROMAN `, docx.SectionProps{}, "{II}"},
		{` PAGE \*Arabic`, docx.SectionProps{PgNumFmt: "lowerRoman"}, "{2}"},
		{` PAGE \* alphabetic `, docx.SectionProps{PgNumStart: 27, HasPgNumStart: true}, "{bb}"},
		{` PAGE \* ALPHABETIC `, docx.SectionProps{}, "{B}"},
		{` PAGE \* ArabicDash `, docx.SectionProps{}, "{- 2 -}"},
		{` PAGE \* roman \* Upper `, docx.SectionProps{}, "{II}"},
		{` PAGE `, docx.SectionProps{PgNumFmt: "upperRoman", PgNumStart: 0, HasPgNumStart: true}, "{I}"},
		{` PAGE `, docx.SectionProps{PgNumFmt: "numberInDash"}, "{- 2 -}"},
		{` PAGE `, docx.SectionProps{PgNumFmt: "decimalZero"}, "{02}"},
		{` PAGE `, docx.SectionProps{PgNumFmt: "chineseCounting"}, "{2}"}, // unimplemented: decimal
		{` PAGE \* CardText `, docx.SectionProps{}, "{2}"},                // unimplemented: Arabic
		{` PAGE \# "00" `, docx.SectionProps{}, "{2}"},                    // numeric picture: ignored
		{` page `, docx.SectionProps{}, "{2}"},
		{` NUMPAGES `, docx.SectionProps{PgNumFmt: "upperRoman", PgNumStart: 9, HasPgNumStart: true}, "{5}"},
		{` NUMPAGES \* roman `, docx.SectionProps{}, "{v}"},
		{` SECTIONPAGES `, docx.SectionProps{}, "{5}"},
	}
	for _, c := range cases {
		d := docWith(para(fld(c.code, txt("?"))), c.sect)
		if got := footerText(t, d); got != c.want {
			t.Errorf("%q with %+v: got %q, want %q", c.code, c.sect, got, c.want)
		}
	}
}

// TestWordLetters pins Word's alphabetic numbering, which repeats the letter past
// z instead of counting on like CSS lower-alpha.
func TestWordLetters(t *testing.T) {
	for n, want := range map[int]string{1: "a", 26: "z", 27: "aa", 28: "bb", 53: "aaa", 0: "0"} {
		if got := wordLetters(n, false); got != want {
			t.Errorf("wordLetters(%d) = %q, want %q", n, got, want)
		}
	}
}

// TestFieldsKeepStoredResult pins the cases that show the stored result, as Word
// does for a field it does not recompute: an unknown field, a locked page field,
// and a page field in the body.
func TestFieldsKeepStoredResult(t *testing.T) {
	locked := fld(" PAGE ", txt("7"))
	locked[0].Run.FieldLock = true
	p := para(fld(" DATE \\@ \"d.M.yyyy\" ", txt("1.12.2026")), []docx.ParaChild{txt("|")}, locked)
	if got, want := footerText(t, docWith(p, docx.SectionProps{})), "1.12.2026|7"; got != want {
		t.Errorf("footer = %q, want %q", got, want)
	}
}

// TestFieldCodeIsNeverShown pins that a field nested in another field's code
// contributes nothing visible (its result is part of the outer code), a field
// nested in a shown result renders, and a fldSimple-style field with no stored
// result still gets its number.
func TestFieldCodeIsNeverShown(t *testing.T) {
	// { IF { PAGE } = 1 "first" "other" } with stored result "other".
	inner := fld(" PAGE ", txt("1"))
	outer := []docx.ParaChild{{Run: &docx.Run{FieldChar: docx.FieldCharBegin}}, {Run: &docx.Run{InstrText: " IF "}}}
	outer = append(outer, inner...)
	outer = append(outer, docx.ParaChild{Run: &docx.Run{InstrText: ` = 1 "first" "other" `}},
		docx.ParaChild{Run: &docx.Run{FieldChar: docx.FieldCharSeparate}}, txt("other"),
		docx.ParaChild{Run: &docx.Run{FieldChar: docx.FieldCharEnd}})
	noResult := []docx.ParaChild{{Run: &docx.Run{FieldChar: docx.FieldCharBegin}}, {Run: &docx.Run{InstrText: "NUMPAGES"}},
		{Run: &docx.Run{FieldChar: docx.FieldCharEnd}}}
	p := para(outer, []docx.ParaChild{txt("|")}, noResult, []docx.ParaChild{txt("|")},
		fld(" QUOTE ", append([]docx.ParaChild{txt("p")}, fld(" PAGE ", txt("1"))...)...))
	d := docWith(p, docx.SectionProps{})
	if got, want := footerText(t, d), "other|{5}|p{2}"; got != want {
		t.Errorf("footer = %q, want %q", got, want)
	}
	if got, want := bodyText(d), "other||p1"; got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
}

// TestUnbalancedFieldDelimiters pins that stray delimiters (a field begun or ended
// in another paragraph) neither panic nor swallow text, and that a page field left
// open at the paragraph end still shows its number.
func TestUnbalancedFieldDelimiters(t *testing.T) {
	end := docx.ParaChild{Run: &docx.Run{FieldChar: docx.FieldCharEnd}}
	sep := docx.ParaChild{Run: &docx.Run{FieldChar: docx.FieldCharSeparate}}
	open := fld(" PAGE ", txt("1"))
	open = open[:len(open)-1]
	p := para([]docx.ParaChild{end, sep, txt("a")}, open)
	if got, want := footerText(t, docWith(p, docx.SectionProps{})), "a{2}"; got != want {
		t.Errorf("footer = %q, want %q", got, want)
	}
}
