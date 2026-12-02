package css

import (
	"math"
	"testing"

	gcss "github.com/nathanstitt/omnidoc/pkg/internal/css"
	pkgfont "github.com/nathanstitt/omnidoc/pkg/internal/font"
	"github.com/nathanstitt/omnidoc/pkg/internal/layout/inline"
)

// wordLineBox takes the largest ascent and the largest descent of the glyphs on
// the line separately, as Word does, so a 20pt run raises the line by its own
// ascent and descent; rules apply to that single height. An atomic box taller
// than the line is a floor.
func TestWordLineBox(t *testing.T) {
	arial, ok := pkgfont.LoadStandard("Arial", pkgfont.Style{})
	if !ok {
		t.Fatal("no Arial substitute")
	}
	courier, _ := pkgfont.LoadStandard("Courier New", pkgfont.Style{})
	aAsc, aDesc, _ := arial.LineMetrics()
	_, cDesc, _ := courier.LineMetrics()
	line := inline.Line{Glyphs: []inline.Glyph{{Face: arial, SizePt: 20}, {Face: courier, SizePt: 10}}}
	asc, desc := aAsc*20, max(aDesc*20, cDesc*10)
	auto := gcss.Length{Unit: gcss.UnitAuto}
	for _, c := range []struct {
		name               string
		st                 gcss.ComputedStyle
		line               inline.Line
		height, wantAscent float64
	}{
		{"single", gcss.ComputedStyle{LineHeight: auto}, line, asc + desc, asc},
		{"double", gcss.ComputedStyle{LineHeight: gcss.Length{Value: 2, Unit: gcss.UnitEm}}, line, 2 * (asc + desc), asc},
		{"exact", gcss.ComputedStyle{LineHeight: gcss.Length{Value: 30, Unit: gcss.UnitPt}}, line, 30, 30 - desc},
		{"at least, wins", gcss.ComputedStyle{LineHeight: auto, LineHeightMin: gcss.Length{Value: 40, Unit: gcss.UnitPt}}, line, 40, 40 - desc},
		{"at least, loses", gcss.ComputedStyle{LineHeight: auto, LineHeightMin: gcss.Length{Value: 5, Unit: gcss.UnitPt}}, line, asc + desc, asc},
		{"atomic floor", gcss.ComputedStyle{LineHeight: auto},
			inline.Line{Glyphs: line.Glyphs, AtomAscentPt: 60, AtomDescentPt: 0}, 60, 60},
	} {
		h, a := wordLineBox(c.st, c.line)
		if math.Abs(h-c.height) > 1e-9 || math.Abs(a-c.wantAscent) > 1e-9 {
			t.Errorf("%s: (%v, %v), want (%v, %v)", c.name, h, a, c.height, c.wantAscent)
		}
	}
}
