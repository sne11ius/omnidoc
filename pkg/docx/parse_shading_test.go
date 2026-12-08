package docx

import (
	"archive/zip"
	"bytes"
	"context"
	"image/color"
	"io"
	"strings"
	"testing"
)

// TestParseParagraphBordersAndShading pins the w:pBdr and w:shd vocabulary a
// paragraph carries: every edge including between and bar, w:space, "auto"
// colours, an explicit nil edge, and the shading pattern, colour, and fill.
func TestParseParagraphBordersAndShading(t *testing.T) {
	doc := mustParse(t, `<?xml version="1.0"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>
<w:p><w:pPr>
  <w:pBdr>
    <w:top w:val="single" w:sz="4" w:space="4" w:color="EAEFF5"/>
    <w:left w:val="double" w:sz="28" w:space="8" w:color="143466"/>
    <w:bottom w:val="nil"/>
    <w:right w:val="dashed" w:sz="6" w:space="2" w:color="auto"/>
    <w:between w:val="dotted" w:sz="8" w:space="1" w:color="FF0000"/>
    <w:bar w:val="single" w:sz="12" w:space="3" w:color="00FF00"/>
  </w:pBdr>
  <w:shd w:val="pct25" w:color="FF0000" w:fill="auto"/>
</w:pPr><w:r><w:t>x</w:t></w:r></w:p>
<w:p><w:pPr><w:shd w:val="clear" w:color="auto" w:fill="auto"/></w:pPr></w:p>
</w:body></w:document>`)
	p := doc.Body[0].Paragraph.Props
	if p.Borders == nil {
		t.Fatal("Borders = nil, want the parsed w:pBdr")
	}
	b := *p.Borders
	want := BoxBorders{
		Top:     Border{Style: "single", SizeEighthPt: 4, SpacePt: 4, Color: color.RGBA{0xEA, 0xEF, 0xF5, 0xff}, HasColor: true},
		Left:    Border{Style: "double", SizeEighthPt: 28, SpacePt: 8, Color: color.RGBA{0x14, 0x34, 0x66, 0xff}, HasColor: true},
		Bottom:  Border{None: true},
		Right:   Border{Style: "dashed", SizeEighthPt: 6, SpacePt: 2},
		Between: Border{Style: "dotted", SizeEighthPt: 8, SpacePt: 1, Color: color.RGBA{0xff, 0, 0, 0xff}, HasColor: true},
		Bar:     Border{Style: "single", SizeEighthPt: 12, SpacePt: 3, Color: color.RGBA{0, 0xff, 0, 0xff}, HasColor: true},
	}
	if b != want {
		t.Errorf("Borders =\n %+v\nwant\n %+v", b, want)
	}
	wantShd := Shading{Pattern: "pct25", Color: color.RGBA{0xff, 0, 0, 0xff}, HasColor: true}
	if p.Shading == nil || *p.Shading != wantShd {
		t.Errorf("Shading = %+v, want %+v", p.Shading, wantShd)
	}
	// An explicit clear/auto shading is kept as a set (non-nil) zero value: it
	// must override a style's fill, so it cannot read as "unset".
	if s := doc.Body[1].Paragraph.Props.Shading; s == nil || *s != (Shading{}) {
		t.Errorf("explicit clear/auto shading = %+v, want non-nil zero Shading", s)
	}
}

// TestShadingEffective pins how a w:shd resolves to the colour painted.
func TestShadingEffective(t *testing.T) {
	red := color.RGBA{0xff, 0, 0, 0xff}
	blue := color.RGBA{0, 0, 0xff, 0xff}
	cases := []struct {
		name      string
		s         Shading
		want      color.RGBA
		ok, exact bool
	}{
		{"unset", Shading{}, color.RGBA{}, false, true},
		{"clear fill", Shading{Fill: blue, HasFill: true}, blue, true, true},
		{"nil ignores fill", Shading{Pattern: "nil", Fill: blue, HasFill: true}, color.RGBA{}, false, true},
		{"solid is the pattern colour", Shading{Pattern: "solid", Color: red, HasColor: true, Fill: blue, HasFill: true}, red, true, true},
		{"solid auto is black", Shading{Pattern: "solid"}, color.RGBA{A: 0xff}, true, true},
		{"pct25 over auto fill mixes with white", Shading{Pattern: "pct25", Color: red, HasColor: true},
			color.RGBA{0xff, 0xbf, 0xbf, 0xff}, true, true},
		{"pct50 over fill", Shading{Pattern: "pct50", Color: red, HasColor: true, Fill: blue, HasFill: true},
			color.RGBA{0x80, 0, 0x80, 0xff}, true, true},
		{"pct12 is 12.5 percent", Shading{Pattern: "pct12"}, color.RGBA{0xdf, 0xdf, 0xdf, 0xff}, true, true},
		{"stripe averages", Shading{Pattern: "horzStripe"}, color.RGBA{0x80, 0x80, 0x80, 0xff}, true, false},
		{"unknown keeps the fill", Shading{Pattern: "bogus", Fill: blue, HasFill: true}, blue, true, false},
	}
	for _, c := range cases {
		got, ok, exact := c.s.Effective()
		if got != c.want || ok != c.ok || exact != c.exact {
			t.Errorf("%s: Effective() = %v, %v, %v; want %v, %v, %v", c.name, got, ok, exact, c.want, c.ok, c.exact)
		}
	}
}

// TestWriteParagraphBordersAndShading pins that the writer emits what the
// parser reads (every pBdr edge with w:space, and the full w:shd), in the
// schema order pBdr → shd, so a save cycle keeps them.
func TestWriteParagraphBordersAndShading(t *testing.T) {
	doc := &Document{Body: []Block{{Paragraph: &Paragraph{Props: ParagraphProps{
		Borders: &BoxBorders{
			Left:    Border{Style: "single", SizeEighthPt: 24, SpacePt: 6, Color: color.RGBA{0xF5, 0xB4, 0, 0xff}, HasColor: true},
			Between: Border{Style: "single", SizeEighthPt: 4, SpacePt: 1},
			Bar:     Border{None: true},
		},
		Shading: &Shading{Pattern: "pct10", Color: color.RGBA{0, 0, 0xff, 0xff}, HasColor: true},
	}}}}}
	pkg, err := Bytes(context.Background(), doc)
	if err != nil {
		t.Fatalf("Bytes: %v", err)
	}
	want := `<w:pBdr><w:left w:val="single" w:sz="24" w:space="6" w:color="F5B400"/>` +
		`<w:between w:val="single" w:sz="4" w:space="1"/><w:bar w:val="nil"/></w:pBdr>` +
		`<w:shd w:val="pct10" w:color="0000FF" w:fill="auto"/>`
	if xml := documentPart(t, pkg); !strings.Contains(xml, want) {
		t.Errorf("document.xml lacks %s\n%s", want, xml)
	}
	assertRoundTrip(t, "paragraph borders and shading", doc)
}

// documentPart returns word/document.xml from a written package.
func documentPart(t *testing.T, pkg []byte) string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(pkg), int64(len(pkg)))
	if err != nil {
		t.Fatal(err)
	}
	f, err := zr.Open("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
