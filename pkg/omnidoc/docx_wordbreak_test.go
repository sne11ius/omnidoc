package omnidoc

import (
	"testing"

	gendocx "github.com/nathanstitt/omnidoc/testdata/gen/docx"
)

// Tokens wider than a 2 cm column wrap inside it, as Word wraps them, instead of
// running past the cell edge: every glyph's pen position stays inside the column.
// Where the lines break is pinned by the inline package's WordCraft table and by
// the docx-narrow-cell golden.
func TestDOCXLongTokensWrapInsideTheCell(t *testing.T) {
	var fx gendocx.CoreFixture
	for _, f := range gendocx.Core {
		if f.Name == "narrow-cell" {
			fx = f
		}
	}
	doc, err := OpenDOCXBytes(fx.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	var glyphs, lines int
	seen := map[float64]bool{}
	for _, it := range doc.r.(*reflowRenderer).pages.Pages[0].Items {
		g := it.Glyph
		if g.Face == nil {
			continue
		}
		glyphs++
		if !seen[g.YPt] {
			seen[g.YPt] = true
			lines++
		}
		if g.XPt >= gendocx.NarrowCellRightPt {
			t.Errorf("glyph %q at x=%.1f, past the column's right edge %.1f", g.Runes, g.XPt, gendocx.NarrowCellRightPt)
		}
	}
	if glyphs == 0 || lines < 3*len(gendocx.NarrowCellTokens) {
		t.Errorf("%d glyphs on %d lines; want every token wrapped over several lines", glyphs, lines)
	}
}
