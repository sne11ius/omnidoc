package docx

import (
	"reflect"
	"testing"
)

// fieldShape reduces a run to the part a field test asserts on.
type fieldShape struct {
	Char  FieldCharKind
	Lock  bool
	Instr string
	Text  string
	Bold  bool
}

func shapesOf(runs []Run) []fieldShape {
	out := make([]fieldShape, len(runs))
	for i, r := range runs {
		out[i] = fieldShape{Char: r.FieldChar, Lock: r.FieldLock, Instr: r.InstrText, Text: r.Text, Bold: r.Props.Bold}
	}
	return out
}

// TestParseComplexField pins the complex-field form: every w:fldChar and
// w:instrText becomes its own run (split out of a shared w:r), the code never
// lands in Text, and a result spread over several runs stays as ordinary runs
// between the separator and the end.
func TestParseComplexField(t *testing.T) {
	d := mustParse(t, docHeader+`<w:body><w:p>
<w:r><w:t xml:space="preserve">Page </w:t></w:r>
<w:r><w:rPr><w:b/></w:rPr><w:fldChar w:fldCharType="begin" w:fldLock="true"/><w:instrText xml:space="preserve"> PAGE </w:instrText></w:r>
<w:r><w:instrText>\* roman</w:instrText></w:r>
<w:r><w:fldChar w:fldCharType="separate"/></w:r>
<w:r><w:rPr><w:b/></w:rPr><w:t>i</w:t></w:r><w:r><w:t>v</w:t></w:r>
<w:r><w:fldChar w:fldCharType="end"/></w:r>
<w:r><w:fldChar w:fldCharType="bogus"/></w:r>
</w:p></w:body></w:document>`)
	got := shapesOf(runsOf(d.Body[0].Paragraph))
	want := []fieldShape{
		{Text: "Page "},
		{Char: FieldCharBegin, Lock: true, Bold: true},
		{Instr: " PAGE ", Bold: true},
		{Instr: `\* roman`},
		{Char: FieldCharSeparate},
		{Text: "i", Bold: true},
		{Text: "v"},
		{Char: FieldCharEnd},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("runs =\n %+v\nwant\n %+v", got, want)
	}
}

// TestParseFldSimple pins that a w:fldSimple, which the parser used to skip with
// its result, now reads into the complex-field shape with its result kept.
func TestParseFldSimple(t *testing.T) {
	d := mustParse(t, docHeader+`<w:body><w:p>
<w:fldSimple w:instr=" NUMPAGES \* MERGEFORMAT " w:fldLock="1"><w:r><w:rPr><w:b/></w:rPr><w:t>7</w:t></w:r></w:fldSimple>
</w:p></w:body></w:document>`)
	got := shapesOf(runsOf(d.Body[0].Paragraph))
	want := []fieldShape{
		{Char: FieldCharBegin, Lock: true},
		{Instr: ` NUMPAGES \* MERGEFORMAT `},
		{Char: FieldCharSeparate},
		{Text: "7", Bold: true},
		{Char: FieldCharEnd},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("runs =\n %+v\nwant\n %+v", got, want)
	}
}

// TestParseDelInstrText pins w:delInstrText (field code inside a w:del) reading
// into InstrText like w:instrText.
func TestParseDelInstrText(t *testing.T) {
	d := mustParse(t, docHeader+`<w:body><w:p><w:del w:id="1" w:author="A">
<w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:delInstrText> PAGE </w:delInstrText></w:r><w:r><w:fldChar w:fldCharType="end"/></w:r>
</w:del></w:p></w:body></w:document>`)
	rev := d.Body[0].Paragraph.Content[0].Revision
	if rev == nil || len(rev.Content) != 3 || rev.Content[1].Run.InstrText != " PAGE " {
		t.Fatalf("deleted field code not read: %+v", rev)
	}
}

// TestParsePgNumType pins w:pgNumType's start and format, and that start="0" is
// distinguished from an absent start.
func TestParsePgNumType(t *testing.T) {
	d := mustParse(t, docHeader+`<w:body><w:p/>
<w:sectPr><w:pgNumType w:fmt="upperRoman" w:start="0"/></w:sectPr></w:body></w:document>`)
	if s := d.Section; !s.HasPgNumStart || s.PgNumStart != 0 || s.PgNumFmt != "upperRoman" {
		t.Fatalf("pgNumType = start %d (has %v) fmt %q, want start 0 (has true) fmt upperRoman",
			s.PgNumStart, s.HasPgNumStart, s.PgNumFmt)
	}
	d = mustParse(t, docHeader+`<w:body><w:p/><w:sectPr><w:pgSz w:w="12240" w:h="15840"/></w:sectPr></w:body></w:document>`)
	if d.Section.HasPgNumStart || d.Section.PgNumFmt != "" {
		t.Fatalf("absent pgNumType read as %+v", d.Section)
	}
}
