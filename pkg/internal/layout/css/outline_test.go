package css

import (
	"math"
	"testing"

	"github.com/nathanstitt/omnidoc/pkg/internal/layout"
)

// pageAnchors returns every AnchorKind item on every page, in item order, with
// its page index.
func pageAnchors(pages *layout.Pages) (out []layout.AnchorItem, page []int) {
	for i, p := range pages.Pages {
		for _, it := range p.Items {
			if it.Kind == layout.AnchorKind {
				out = append(out, *it.Anchor)
				page = append(page, i)
			}
		}
	}
	return out, page
}

// TestOutlineAnchorsCarryLevelTitleAndOrder lays out headings of every level,
// one inside a relatively positioned box (which paints in the positioned layer,
// AFTER the in-flow headings that follow it) and one transformed, and checks the
// anchors: one per heading, document order recoverable from Order, the text
// collapsed into a title, and the paint-time offsets applied to the position.
func TestOutlineAnchorsCarryLevelTitleAndOrder(t *testing.T) {
	src := `<html><head><style>body{margin:0} h1,h2,h3,h4,h5,h6{margin:0;height:20px}</style></head><body>
<h1>First   <em>heading</em></h1>
<div style="position:relative;left:30px;top:5px"><h2>Shifted</h2></div>
<h3>Third</h3>
<h4 style="transform:translateX(40px)">Moved</h4>
<p>body text is not an entry</p>
<h6>Six</h6>
</body></html>`
	anchors, _ := pageAnchors(layoutPagedHTML(t, src, 1000))
	if len(anchors) != 5 {
		t.Fatalf("got %d anchors, want 5: %+v", len(anchors), anchors)
	}
	byOrder := map[int]layout.AnchorItem{}
	for _, a := range anchors {
		byOrder[a.Order] = a
	}
	want := []struct {
		title string
		level int
		x, y  float64
	}{
		{"First heading", 1, 0, 0},
		{"Shifted", 2, 30, 25},
		{"Third", 3, 0, 40},
		{"Moved", 4, 0, 60}, // the transform bracket moves it at paint time, not here
		{"Six", 6, 0, 80},
	}
	for i, w := range want {
		a, ok := byOrder[i+1]
		if !ok {
			t.Fatalf("no anchor with Order %d", i+1)
		}
		if a.Title != w.title || a.Level != w.level {
			t.Errorf("Order %d = %q level %d, want %q level %d", i+1, a.Title, a.Level, w.title, w.level)
		}
		if w.title != "Six" && (math.Abs(a.XPt-w.x) > 0.01 || math.Abs(a.YPt-w.y) > 0.01) {
			t.Errorf("%q at (%.2f, %.2f), want (%.2f, %.2f)", w.title, a.XPt, a.YPt, w.x, w.y)
		}
	}
	// The positioned heading paints after "Third" (Appendix E), so the stream
	// order is NOT the document order: Order is what restores it.
	if anchors[1].Title == "Shifted" {
		t.Errorf("expected the positioned heading to paint later than the in-flow ones; stream: %+v", anchors)
	}
}

// TestOutlineAnchorInsideTransformBracket checks the anchor of a transformed
// heading sits between the TransformPush and its Pop, so the painter maps it
// through the same matrix as the heading's glyphs.
func TestOutlineAnchorInsideTransformBracket(t *testing.T) {
	src := `<html><body><h2 style="transform:rotate(90deg)">Turned</h2></body></html>`
	pages := layoutPagedHTML(t, src, 1000)
	depth, found := 0, false
	for _, it := range pages.Pages[0].Items {
		switch it.Kind {
		case layout.TransformPushKind:
			depth++
		case layout.TransformPopKind:
			depth--
		case layout.AnchorKind:
			found = true
			if depth != 1 {
				t.Errorf("anchor at transform depth %d, want 1", depth)
			}
		}
	}
	if !found {
		t.Fatal("no anchor emitted for the heading")
	}
}

// TestOutlineAnchorSplitAcrossPages: a heading too long for the page breaks
// across two; each piece flattens an anchor, both with the same Order, and the
// first is on the page where the heading starts.
func TestOutlineAnchorSplitAcrossPages(t *testing.T) {
	src := `<html><head><style>body{margin:0} h1{margin:0;font-size:20px;line-height:20px;widows:1;orphans:1}</style></head><body>
<div style="height:150px"></div>
<h1>one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen sixteen seventeen eighteen nineteen twenty</h1>
</body></html>`
	anchors, page := pageAnchors(layoutPagedHTML(t, src, 200))
	if len(anchors) < 2 {
		t.Fatalf("got %d anchors, want one per piece (>= 2): %+v", len(anchors), anchors)
	}
	if anchors[0].Order != anchors[1].Order || page[0] != 0 || page[1] != 1 {
		t.Errorf("pieces: %+v on pages %v; want the same Order on pages 0 and 1", anchors, page)
	}
}

// TestNoAnchorsWithoutHeadings: a document without headings flattens no anchor
// items, so its item stream is what it was before outlines existed.
func TestNoAnchorsWithoutHeadings(t *testing.T) {
	anchors, _ := pageAnchors(layoutPagedHTML(t, `<html><body><p>Just text</p><div>more</div></body></html>`, 1000))
	if len(anchors) != 0 {
		t.Errorf("got anchors %+v, want none", anchors)
	}
}
