package omnidoc

import (
	"image/color"
	"strings"
	"testing"

	gendocx "github.com/nathanstitt/omnidoc/testdata/gen/docx"
)

// TestDOCXPageFieldsPerPage runs the page-fields fixture end to end and reads the
// laid-out glyphs of every page: the footer's PAGE and NUMPAGES and the header's
// roman w:fldSimple PAGE show each page's own number instead of the stale stored
// "9", the DATE field and the body's PAGE field keep their stored results, and the
// recomputed NUMPAGES keeps the red of its stored result's first run.
func TestDOCXPageFieldsPerPage(t *testing.T) {
	var data []byte
	for _, f := range gendocx.Core {
		if f.Name == "page-fields" {
			data = f.Bytes()
		}
	}
	if data == nil {
		t.Fatal("page-fields fixture missing from gendocx.Core")
	}
	doc, err := OpenDOCXBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	pages := doc.r.(*reflowRenderer).pages.Pages
	if len(pages) != 3 {
		t.Fatalf("pages = %d, want 3", len(pages))
	}
	red := color.RGBA{R: 0xC0, A: 0xFF}
	for i, pg := range pages {
		var b strings.Builder
		sawRedTotal := false
		for _, it := range pg.Items {
			b.WriteString(string(it.Glyph.Runes))
			if string(it.Glyph.Runes) == "3" && it.Glyph.Color == red {
				sawRedTotal = true
			}
		}
		text := b.String()
		for _, want := range []string{
			"Chapter" + []string{"I", "II", "III"}[i],
			"Page" + string(rune('1'+i)) + "of3",
			"printed2December2026",
		} {
			if !strings.Contains(text, want) {
				t.Errorf("page %d lacks %q in %q", i+1, want, text)
			}
		}
		if strings.Contains(text, "IX") || strings.Contains(text, "of9") || strings.Contains(text, "Page9") {
			t.Errorf("page %d shows a stored result: %q", i+1, text)
		}
		if !sawRedTotal {
			t.Errorf("page %d: the page count is not painted in the stored result's red", i+1)
		}
	}
	var last strings.Builder
	for _, it := range pages[2].Items {
		last.WriteString(string(it.Glyph.Runes))
	}
	if !strings.Contains(last.String(), "storedresult:9") {
		t.Errorf("the body PAGE field lost its stored result: %q", last.String())
	}
}
