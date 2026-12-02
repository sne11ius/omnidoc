package omnidoc

import (
	"math"
	"strings"
	"testing"

	"github.com/nathanstitt/omnidoc/pkg/internal/layout"
	gendocx "github.com/nathanstitt/omnidoc/testdata/gen/docx"
)

// placedRun is one laid-out line's text with the page-space x of each rune's
// left edge and the line's right edge.
type placedRun struct {
	text  []rune
	x     []float64
	right []float64
}

// linesOf groups a page's glyphs into lines by baseline, in order.
func linesOf(pg layout.Page) []placedRun {
	var out []placedRun
	lastY := math.NaN()
	for _, it := range pg.Items {
		g := it.Glyph
		if len(g.Runes) != 1 || g.Face == nil {
			continue
		}
		if g.YPt != lastY {
			out = append(out, placedRun{})
			lastY = g.YPt
		}
		_, adv, _ := g.Face.Glyph(g.Runes[0])
		l := &out[len(out)-1]
		l.text = append(l.text, g.Runes[0])
		l.x = append(l.x, g.XPt)
		l.right = append(l.right, g.XPt+adv*g.SizePt)
	}
	return out
}

// find returns the line holding s and the index of s's first rune in it. Spaces
// paint nothing, so they are not in a line's text and are dropped from s.
func find(t *testing.T, lines []placedRun, s string) (placedRun, int) {
	t.Helper()
	s = strings.ReplaceAll(s, " ", "")
	for _, l := range lines {
		if i := strings.Index(string(l.text), s); i >= 0 {
			return l, len([]rune(string(l.text)[:i]))
		}
	}
	t.Fatalf("%q not laid out", s)
	return placedRun{}, 0
}

// TestDOCXTabStops runs the tab-stops fixture end to end and checks where text
// lands, against the positions stated in the fixture (a stop at pos twips sits
// at 72 + pos/20 points).
func TestDOCXTabStops(t *testing.T) {
	var data []byte
	for _, f := range gendocx.Core {
		if f.Name == "tab-stops" {
			data = f.Bytes()
		}
	}
	doc, err := OpenDOCXBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	lines := linesOf(doc.r.(*reflowRenderer).pages.Pages[0])
	at := func(what string, got, want float64) {
		t.Helper()
		if math.Abs(got-want) > 0.05 {
			t.Errorf("%s at %.2f, want %.2f", what, got, want)
		}
	}
	startOf := func(s string) float64 { l, i := find(t, lines, s); return l.x[i] }
	endOf := func(s string) float64 {
		l, i := find(t, lines, s)
		return l.right[i+len([]rune(strings.ReplaceAll(s, " ", "")))-1]
	}

	at("Name", startOf("Name"), 72)
	at("left-aligned", startOf("left-aligned"), 144)
	at("Centered title, middle", (startOf("Centered title")+endOf("Centered title"))/2, 306)
	at("Right at margin, end", endOf("Right at margin"), 540)

	// TOC lines: dots up to the page number, which ends at the margin; the
	// cleared style stop at 2880 is not used.
	for _, s := range []string{"3", "17"} {
		toc, _ := find(t, lines, "."+s)
		at("TOC page "+s+", end", toc.right[len(toc.right)-1], 540)
		if dots := strings.Count(string(toc.text), "."); dots < 30 {
			t.Errorf("TOC line %q has %d leader dots, want a full row", string(toc.text), dots)
		}
	}

	net, ni := find(t, lines, "1234.50")
	tax, ti := find(t, lines, "7.25")
	at("Net decimal point", net.x[ni+4], 288)
	at("Tax decimal point", tax.x[ti+1], 288)

	// Default stops every 708 twips from the margin, under a 720-twip indent.
	abc, _ := find(t, lines, "abc")
	at("default-stop a", abc.x[0], 108)
	at("default-stop b", abc.x[1], 72+1416.0/20)
	at("default-stop c", abc.x[2], 72+2124.0/20)

	// Hanging indent: the text after the label starts at the left indent, like
	// the wrapped lines below it.
	at("Label", startOf("Label:"), 108)
	at("text after the hanging label", startOf("A hanging"), 180)
	for k, l := range lines {
		if strings.HasPrefix(string(l.text), "Label:") {
			at("wrapped hanging line", lines[k+1].x[0], 180)
		}
	}

	// Justified after the tab: the definition starts on the stop and its first
	// line reaches the margin.
	at("Term", startOf("Term"), 72)
	at("definition", startOf("The definition"), 144)
	def, _ := find(t, lines, "The definition")
	at("justified line end", def.right[len(def.right)-1], 540)
}
