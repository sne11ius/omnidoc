package omnidoc

import (
	"math"
	"slices"
	"strings"
	"testing"

	gendocx "github.com/nathanstitt/omnidoc/testdata/gen/docx"
)

// spacingDocx is two paragraphs of wrapping "HHHH" text in font at sizeHalfPts,
// each with the given w:spacing attributes, on an A4 page with a 72pt top margin.
func spacingDocx(font string, sizeHalfPts int, spacing string, extra ...string) []byte {
	text := strings.TrimSpace(strings.Repeat("HHHH ", 60))
	if !strings.Contains(spacing, "w:after") {
		spacing = `w:after="0" ` + spacing
	}
	p := `<w:p><w:pPr><w:spacing w:before="0" ` + spacing + `/></w:pPr><w:r><w:rPr>` +
		`<w:rFonts w:ascii="` + font + `" w:hAnsi="` + font + `"/><w:sz w:val="` + itoa(sizeHalfPts) + `"/>` +
		`</w:rPr><w:t>` + text + `</w:t></w:r></w:p>`
	body := p + strings.Join(extra, "") + p
	return gendocx.New().SetDocument(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` + body +
		`<w:sectPr><w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1440" w:bottom="1440" w:left="1440" w:right="1440"/></w:sectPr>` +
		`</w:body></w:document>`).Bytes()
}

// baselines are the distinct glyph baselines on page 0, top to bottom.
func baselines(t *testing.T, doc *Document) []float64 {
	t.Helper()
	var ys []float64
	for _, it := range doc.r.(*reflowRenderer).pages.Pages[0].Items {
		if it.Glyph.Face != nil && !slices.ContainsFunc(ys, func(y float64) bool { return math.Abs(y-it.Glyph.YPt) < 0.01 }) {
			ys = append(ys, it.Glyph.YPt)
		}
	}
	slices.Sort(ys)
	return ys
}

// DOCX lines are laid out as Word lays them out: a single line is the font's own
// line metric, multiples scale it, exact and at-least lines bottom-align the text.
// Every expected value was measured on WordCraft's PDF output for the same
// document (Liberation Sans, Serif and Mono, which carry Arial's, Times New
// Roman's and Courier New's metrics), baseline to baseline, to 0.01pt.
func TestDOCXLineSpacingMatchesWord(t *testing.T) {
	const top = 72.0
	for _, c := range []struct {
		name        string
		doc         []byte
		first       float64 // first baseline below the top margin
		pitch       float64 // baseline to baseline within a paragraph
		paraPitches []float64
	}{
		{"no spacing (single)", spacingDocx("Arial", 20, ""), 9.38, 11.5, nil},
		{"auto 240", spacingDocx("Arial", 20, `w:line="240" w:lineRule="auto"`), 9.38, 11.5, nil},
		{"auto 264", spacingDocx("Arial", 20, `w:line="264" w:lineRule="auto"`), 9.38, 12.65, nil},
		{"auto 360", spacingDocx("Arial", 20, `w:line="360" w:lineRule="auto"`), 9.38, 17.25, nil},
		{"exact 240", spacingDocx("Arial", 20, `w:line="240" w:lineRule="exact"`), 9.881, 12, nil},
		// Exact lines put the baseline at height - descent, tight or loose, for any
		// font and size (LibreOffice would put it at 4/5 of the height instead).
		{"exact 120", spacingDocx("Arial", 20, `w:line="120" w:lineRule="exact"`), 3.881, 6, nil},
		{"exact 600", spacingDocx("Arial", 20, `w:line="600" w:lineRule="exact"`), 27.881, 30, nil},
		{"exact 360, 20pt", spacingDocx("Arial", 40, `w:line="360" w:lineRule="exact"`), 13.762, 18, nil},
		{"exact 240, Times", spacingDocx("Times New Roman", 20, `w:line="240" w:lineRule="exact"`), 9.837, 12, nil},
		{"exact 240, Courier", spacingDocx("Courier New", 20, `w:line="240" w:lineRule="exact"`), 8.997, 12, nil},
		{"atLeast 240", spacingDocx("Arial", 20, `w:line="240" w:lineRule="atLeast"`), 9.881, 12, nil},
		{"atLeast 100", spacingDocx("Arial", 20, `w:line="100" w:lineRule="atLeast"`), 9.38, 11.5, nil},
		{"20pt", spacingDocx("Arial", 40, `w:line="240" w:lineRule="auto"`), 18.76, 23, nil},
		{"Times New Roman", spacingDocx("Times New Roman", 20, ""), 9.336, 11.5, nil},
		{"Courier New", spacingDocx("Courier New", 20, ""), 8.325, 11.328, nil},
		// Two empty paragraphs between the text paragraphs: each is one line of its
		// mark's font, here the 11pt default (12.65pt), so 11.5 + 2 × 12.65.
		{"empty paragraphs", spacingDocx("Arial", 20, "",
			`<w:p><w:pPr><w:spacing w:before="0" w:after="0"/></w:pPr></w:p>`,
			`<w:p><w:pPr><w:spacing w:before="0" w:after="0"/></w:pPr></w:p>`), 9.38, 11.5, []float64{36.8}},
		// Space after adds to the full line height, whatever the multiple.
		{"after 10pt, double", spacingDocx("Arial", 20, `w:after="200" w:line="480" w:lineRule="auto"`), 9.38, 23, []float64{33}},
	} {
		t.Run(c.name, func(t *testing.T) {
			doc, err := OpenDOCXBytes(c.doc)
			if err != nil {
				t.Fatal(err)
			}
			ys := baselines(t, doc)
			if len(ys) < 4 {
				t.Fatalf("only %d lines", len(ys))
			}
			if got := ys[0] - top; math.Abs(got-c.first) > 0.01 {
				t.Errorf("first baseline %.3f below the margin, want %.3f", got, c.first)
			}
			want := append([]float64{c.pitch}, c.paraPitches...)
			if c.paraPitches == nil {
				want = []float64{c.pitch}
			}
			var got []float64
			for i := 1; i < len(ys); i++ {
				d := ys[i] - ys[i-1]
				if !slices.ContainsFunc(got, func(g float64) bool { return math.Abs(g-d) < 0.01 }) {
					got = append(got, d)
				}
			}
			slices.Sort(got)
			slices.Sort(want)
			if len(got) != len(want) {
				t.Fatalf("pitches %v, want %v", got, want)
			}
			for i := range got {
				if math.Abs(got[i]-want[i]) > 0.01 {
					t.Errorf("pitches %v, want %v", got, want)
					break
				}
			}
		})
	}
}
