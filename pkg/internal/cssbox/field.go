package cssbox

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/nathanstitt/omnidoc/pkg/docx"
	gcss "github.com/nathanstitt/omnidoc/pkg/internal/css"
	lcssbox "github.com/nathanstitt/omnidoc/pkg/internal/layout/cssbox"
	"github.com/nathanstitt/omnidoc/pkg/internal/style"
)

// Word fields (ECMA-376 §17.16). A field arrives as runs: a begin delimiter, its
// code (InstrText runs), a separator, the result Word stored at save time as
// ordinary runs, and an end delimiter (docx.Run.FieldChar). Rendering shows the
// stored result, which is also what Word shows for a field it does not recompute.
// The page-number fields PAGE, NUMPAGES and SECTIONPAGES in a header or footer are
// the exception: their stored result is whatever was true on the page Word last
// laid out, so they are recomputed for every page instead (lcssbox.Box.PageText).

// pageNumbering is what page-number fields need beyond their own code: the number
// of the first page and the section's default page-number format.
type pageNumbering struct {
	start  int    // w:pgNumType w:start of the first section (1 when absent)
	format string // w:pgNumType w:fmt of the section whose header/footer is painted
}

// newPageNumbering reads the page numbering the header and footer use. Pagination
// is not split by section yet, so the first section's start numbers the whole
// document and a later section's restart is not applied; the format is that of the
// last (body) section, whose header and footer are the ones painted. For a document
// with one section both are exact.
func newPageNumbering(d *docx.Document) *pageNumbering {
	first := d.Section
	if len(d.Sections) > 0 {
		first = d.Sections[0]
	}
	pn := &pageNumbering{start: 1, format: d.Section.PgNumFmt}
	if first.HasPgNumStart {
		pn.start = first.PgNumStart
	}
	return pn
}

// pageField is a parsed page-number field: which number it shows and how.
type pageField struct {
	name       string // PAGE, NUMPAGES or SECTIONPAGES
	numFormat  string // the \* number format switch, lowercased ("" = none)
	upperFirst bool   // the switch argument started with a capital (ROMAN vs roman)
	textCase   string // the \* text format switch, lowercased ("" = none)
	charFormat bool   // \* CHARFORMAT: style the result like the code's first character
	start      int
	sectFormat string // w:pgNumType w:fmt, used by PAGE without a number switch
}

// parsePageField parses field code and reports whether it is a page-number field
// this lowering evaluates. Switches it does not implement degrade: an unknown
// number format (CardText, Ordinal, ...) shows Arabic digits, and a numeric picture
// (\#) is ignored. Nothing is logged: the DOCX lowering has no logger.
func (pn *pageNumbering) parsePageField(code string) (pageField, bool) {
	toks := fieldTokens(code)
	if len(toks) == 0 {
		return pageField{}, false
	}
	f := pageField{name: strings.ToUpper(toks[0]), start: pn.start, sectFormat: pn.format}
	switch f.name {
	case "PAGE", "NUMPAGES", "SECTIONPAGES":
	default:
		return pageField{}, false
	}
	for i := 1; i < len(toks); i++ {
		sw := toks[i]
		if !strings.HasPrefix(sw, `\`) || len(sw) < 2 {
			continue
		}
		arg := sw[2:] // a switch may be written without the space: \*roman
		if arg == "" && i+1 < len(toks) {
			i++
			arg = toks[i]
		}
		if sw[1] != '*' || arg == "" {
			continue // \# numeric picture and field-specific switches: not applied
		}
		switch low := strings.ToLower(arg); low {
		case "mergeformat":
		case "charformat":
			f.charFormat = true
		case "upper", "lower", "caps", "firstcap":
			f.textCase = low
		default:
			f.numFormat = low
			f.upperFirst = unicode.IsUpper([]rune(arg)[0])
		}
	}
	return f, true
}

// text is the field's result on page `page` of `pages` (both 1-based physical
// page counts).
func (f pageField) text(page, pages int) string {
	var s string
	switch {
	case f.name != "PAGE":
		// NUMPAGES and SECTIONPAGES count physical pages and ignore the section's
		// page-number format. Pagination is not split by section, so SECTIONPAGES
		// is the document's page count: exact for a single-section document.
		s = formatSwitchNumber(pages, f.numFormat, f.upperFirst)
	case f.numFormat != "":
		s = formatSwitchNumber(f.start+page-1, f.numFormat, f.upperFirst)
	default:
		s = formatSectionNumber(f.start+page-1, f.sectFormat)
	}
	switch f.textCase {
	case "upper":
		s = strings.ToUpper(s)
	case "lower":
		s = strings.ToLower(s)
	case "caps", "firstcap":
		if r, n := utf8.DecodeRuneInString(s); n > 0 {
			s = string(unicode.ToUpper(r)) + s[n:]
		}
	}
	return s
}

// formatSwitchNumber formats n per a \* number format switch (lowercased name;
// upper reports whether its argument began with a capital, which selects the case
// of Roman and alphabetic numbering).
func formatSwitchNumber(n int, format string, upper bool) string {
	switch format {
	case "roman":
		return romanNumber(n, upper)
	case "alphabetic":
		return wordLetters(n, upper)
	case "arabicdash":
		return "- " + strconv.Itoa(n) + " -"
	default: // arabic, none, and the formats not implemented
		return strconv.Itoa(n)
	}
}

// formatSectionNumber formats n per a w:pgNumType w:fmt (ST_NumberFormat). The
// values this does not implement show decimal digits.
func formatSectionNumber(n int, format string) string {
	switch format {
	case "upperRoman":
		return romanNumber(n, true)
	case "lowerRoman":
		return romanNumber(n, false)
	case "upperLetter":
		return wordLetters(n, true)
	case "lowerLetter":
		return wordLetters(n, false)
	case "numberInDash":
		return "- " + strconv.Itoa(n) + " -"
	case "decimalZero":
		if n >= 0 && n < 10 {
			return "0" + strconv.Itoa(n)
		}
	}
	return strconv.Itoa(n)
}

func romanNumber(n int, upper bool) string {
	if upper {
		return gcss.FormatCounter(n, "upper-roman")
	}
	return gcss.FormatCounter(n, "lower-roman")
}

// wordLetters is Word's alphabetic numbering: a..z, then the letter doubled
// (aa, bb, ..., zz), tripled, and so on. It is not CSS lower-alpha, which goes
// on aa, ab, ac. Numbers below 1 have no letter form and show as digits.
func wordLetters(n int, upper bool) string {
	if n < 1 {
		return strconv.Itoa(n)
	}
	base := byte('a')
	if upper {
		base = 'A'
	}
	return strings.Repeat(string(rune(base+byte((n-1)%26))), (n-1)/26+1)
}

// fieldTokens splits field code into words, keeping a double-quoted argument as
// one word without its quotes.
func fieldTokens(code string) []string {
	var out []string
	var cur strings.Builder
	quoted, inTok := false, false
	for _, r := range code {
		switch {
		case r == '"':
			quoted = !quoted
			inTok = true
		case unicode.IsSpace(r) && !quoted:
			if inTok {
				out = append(out, cur.String())
				cur.Reset()
				inTok = false
			}
		default:
			cur.WriteRune(r)
			inTok = true
		}
	}
	if inTok {
		out = append(out, cur.String())
	}
	return out
}

// openField is a field whose end delimiter has not been seen yet.
type openField struct {
	lock      bool
	inResult  bool // past the separator
	code      strings.Builder
	codeProps *docx.RunProps // the first code run's properties (the begin run's until one is seen)
	// page is set when the field is evaluated per page; its stored result runs are
	// then hidden, and the first one's properties style the computed number.
	page        *pageField
	resultProps *docx.RunProps
	stored      strings.Builder // the stored result text, kept as the fallback
}

// fieldStack tracks the fields open at the current position in a paragraph.
// Fields nest (a field's code or result can contain another field), so it is a
// stack. pn is nil in the document body, where no page is known while lowering
// and every field shows its stored result.
type fieldStack struct {
	pn   *pageNumbering
	open []*openField
}

// finishedField is a page-number field ready to lower into a text box.
type finishedField struct {
	field  pageField
	props  docx.RunProps
	stored string
}

// hidden reports whether content at the current position is not displayed: it is
// inside a field's code, or inside the stored result of a field that is
// recomputed instead.
func (s *fieldStack) hidden() bool {
	for _, f := range s.open {
		if !f.inResult || f.page != nil {
			return true
		}
	}
	return false
}

// step feeds one paragraph child through the stack. It reports whether the child
// is consumed (a delimiter or code run, or content that is hidden) and returns a
// page-number field that just ended, for the caller to lower in its place.
func (s *fieldStack) step(ch docx.ParaChild) (consumed bool, done *finishedField) {
	r := ch.Run
	if r == nil || (r.FieldChar == docx.FieldCharNone && r.InstrText == "") {
		if !s.hidden() {
			return false, nil
		}
		// Hidden content: if it is the stored result of a recomputed field, keep its
		// text as the fallback and its formatting for the computed number.
		if top := s.top(); top != nil && top.page != nil && top.inResult && r != nil && r.Text != "" {
			if top.resultProps == nil {
				p := r.Props
				top.resultProps = &p
			}
			top.stored.WriteString(r.Text)
		}
		return true, nil
	}
	top := s.top()
	switch r.FieldChar {
	case docx.FieldCharBegin:
		p := r.Props
		s.open = append(s.open, &openField{lock: r.FieldLock, codeProps: &p})
	case docx.FieldCharSeparate:
		if top != nil && !top.inResult {
			top.inResult = true
			top.page = s.evaluate(top)
		}
	case docx.FieldCharEnd:
		if top == nil {
			return true, nil // the end of a field begun in an earlier paragraph
		}
		s.open = s.open[:len(s.open)-1]
		if !top.inResult {
			top.page = s.evaluate(top) // a field with no stored result
		}
		if top.page != nil && !s.hidden() {
			return true, top.finish()
		}
	}
	if top = s.top(); r.InstrText != "" && top != nil && !top.inResult {
		if top.code.Len() == 0 {
			p := r.Props
			top.codeProps = &p
		}
		top.code.WriteString(r.InstrText)
	}
	return true, nil
}

// flush finishes the page-number fields still open at the end of a paragraph (a
// malformed field without its end delimiter), so their number is not lost.
func (s *fieldStack) flush() []*finishedField {
	var out []*finishedField
	for _, f := range s.open {
		if f.page != nil {
			out = append(out, f.finish())
		}
	}
	s.open = nil
	return out
}

func (s *fieldStack) top() *openField {
	if len(s.open) == 0 {
		return nil
	}
	return s.open[len(s.open)-1]
}

// evaluate decides whether f is recomputed per page: only in a header or footer,
// only for a page-number field, and never for a locked one (w:fldLock).
func (s *fieldStack) evaluate(f *openField) *pageField {
	if s.pn == nil || f.lock {
		return nil
	}
	pf, ok := s.pn.parsePageField(f.code.String())
	if !ok {
		return nil
	}
	return &pf
}

// finish turns an evaluated field into what lowers to its box. The number takes
// the formatting of the stored result (what \* MERGEFORMAT asks for, and Word's
// behaviour for a result laid out per page), or of the code's first character
// under \* CHARFORMAT or when there is no stored result.
func (f *openField) finish() *finishedField {
	props := f.codeProps
	if f.resultProps != nil && !f.page.charFormat {
		props = f.resultProps
	}
	out := &finishedField{field: *f.page, stored: f.stored.String()}
	if props != nil {
		out.props = *props
	}
	return out
}

// box lowers a finished page-number field to a text box styled like the run it
// replaces. Its Text, shown wherever no page is known, is the stored result.
func (f *finishedField) box(er style.EffectiveRun, para gcss.ComputedStyle) *lcssbox.Box {
	text := f.stored
	if text == "" {
		text = f.field.text(1, 1)
	}
	b := runTextBox(text, er, para)
	b.PageText = f.field.text // a method value: binds a copy of the field
	return b
}
