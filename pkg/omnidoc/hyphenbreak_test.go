package omnidoc

import (
	"strings"
	"testing"

	"github.com/nathanstitt/omnidoc/pkg/internal/layout"
	gendocx "github.com/nathanstitt/omnidoc/testdata/gen/docx"
)

// laidOutLines returns the text of every line on the document's first page, a line
// being the glyphs that share a baseline.
func laidOutLines(t *testing.T, doc *Document) []string {
	t.Helper()
	rp, ok := doc.r.(*reflowRenderer)
	if !ok || len(rp.pages.Pages) == 0 {
		t.Fatal("not a laid-out reflow document")
	}
	var lines []string
	lastY := -1.0
	for _, it := range rp.pages.Pages[0].Items {
		if it.Kind != layout.GlyphKind || len(it.Glyph.Runes) == 0 {
			continue
		}
		if it.Glyph.YPt != lastY {
			lines = append(lines, "")
			lastY = it.Glyph.YPt
		}
		lines[len(lines)-1] += string(it.Glyph.Runes)
	}
	return lines
}

// TestHyphenBreakHTMLAndDOCX lays out a host name too long for its line in HTML and
// in DOCX: both break it after the hyphen, as Word and browsers do, instead of
// moving the whole name to the next line.
func TestHyphenBreakHTMLAndDOCX(t *testing.T) {
	t.Parallel()
	const text = "Filialen www.baeckerei-muster.example"
	html, err := OpenHTMLBytes([]byte(`<html><body style="margin:0;width:190px;font:16px sans-serif"><p>`+text+`</p></body></html>`), WithBundledFonts())
	if err != nil {
		t.Fatalf("OpenHTMLBytes: %v", err)
	}
	// A 2.5in-wide Letter-tall page with half-inch margins: 1.5in (108pt) of text.
	docXML := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>
<w:p><w:r><w:t>` + text + `</w:t></w:r></w:p>
<w:sectPr><w:pgSz w:w="3600" w:h="15840"/><w:pgMar w:top="720" w:bottom="720" w:left="720" w:right="720"/></w:sectPr>
</w:body></w:document>`
	docx, err := OpenDOCXBytes(gendocx.New().SetDocument(docXML).Bytes())
	if err != nil {
		t.Fatalf("OpenDOCXBytes: %v", err)
	}
	for name, doc := range map[string]*Document{"HTML": html, "DOCX": docx} {
		lines := laidOutLines(t, doc)
		joined := strings.Join(lines, " | ")
		found := false
		for _, l := range lines {
			if strings.HasSuffix(l, "baeckerei-") {
				found = true
			}
		}
		if !found || !strings.Contains(joined, "| muster") {
			t.Errorf("%s lines %q: want a line ending in \"baeckerei-\" followed by one starting with \"muster\"", name, lines)
		}
	}
}
