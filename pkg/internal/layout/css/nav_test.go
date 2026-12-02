package css

import (
	"math"
	"testing"

	"github.com/nathanstitt/omnidoc/pkg/internal/layout"
)

// pageLinks returns every LinkKind item of a page in item order.
func pageLinks(p layout.Page) []layout.LinkItem {
	var out []layout.LinkItem
	for _, it := range p.Items {
		if it.Kind == layout.LinkKind {
			out = append(out, *it.Link)
		}
	}
	return out
}

// namedAnchors maps each destination name on a page to its first anchor.
func namedAnchors(p layout.Page) map[string]layout.AnchorItem {
	out := map[string]layout.AnchorItem{}
	for _, it := range p.Items {
		if it.Kind != layout.AnchorKind {
			continue
		}
		for _, n := range it.Anchor.Names {
			if _, ok := out[n]; !ok {
				out[n] = *it.Anchor
			}
		}
	}
	return out
}

// glyphXs returns the X of every glyph whose rune is r, in item order.
func glyphXs(p layout.Page, r rune) []float64 {
	var out []float64
	for _, it := range p.Items {
		if it.Kind == layout.GlyphKind && len(it.Glyph.Runes) == 1 && it.Glyph.Runes[0] == r {
			out = append(out, it.Glyph.XPt)
		}
	}
	return out
}

// TestLinkRectsFollowWrappedText lays out a link that wraps over two lines and
// checks one rectangle per line, each spanning exactly its words: from the first
// glyph's pen to the last glyph's advance, so the space at the break is outside.
func TestLinkRectsFollowWrappedText(t *testing.T) {
	src := `<html><head><style>body{margin:0;font-size:20px;line-height:30px} p{margin:0;width:200px}</style></head><body>
<p>Lead <a href="https://example.com/x">alpha beta gamma delta epsilon</a> tail</p>
</body></html>`
	pages := layoutPagedHTML(t, src, 1000)
	links := pageLinks(pages.Pages[0])
	if len(links) < 2 {
		t.Fatalf("got %d link rects, want one per line (>= 2): %+v", len(links), links)
	}
	for _, l := range links {
		if l.URI != "https://example.com/x" || l.Dest != "" {
			t.Errorf("link target %+v, want the URI", l)
		}
	}
	// The first rect starts at the "a" of "alpha" (the second 'a', after "Lead");
	// lines stack 30pt apart.
	if xs := glyphXs(pages.Pages[0], 'a'); len(xs) < 2 || math.Abs(links[0].XPt-xs[1]) > 0.01 {
		t.Errorf("first rect starts at %.2f, want the 'a' of alpha at %v", links[0].XPt, xs)
	}
	if d := links[1].YPt - links[0].YPt; math.Abs(d-30) > 0.01 {
		t.Errorf("second rect %.2fpt below the first, want one line (30pt)", d)
	}
	if links[1].XPt > 1 {
		t.Errorf("second rect starts at %.2f, want the line start (0)", links[1].XPt)
	}
	for _, l := range links {
		if l.HPt < 15 || l.HPt > 30 {
			t.Errorf("rect height %.2f, want the 20px font's content area", l.HPt)
		}
	}
}

// TestNamedAnchors covers every way a name lands on the page: a block's id (its
// border-box corner), an inline element's id (the top of its line, at its first
// glyph), an empty <a name> alone in a paragraph (the paragraph's corner), an empty
// <a id> before text (where the next text starts), and an href="#x" link carrying
// the destination rather than a URI.
func TestNamedAnchors(t *testing.T) {
	src := `<html><head><style>body{margin:0;font-size:20px;line-height:30px} p,h2{margin:0}</style></head><body>
<h2 id="block">Heading</h2>
<p>xx <span id="inline">yy</span></p>
<p><a name="legacy"></a></p>
<p style="padding-left:40px"><a id="empty"></a>zz</p>
<p><a href="#block">back</a></p>
</body></html>`
	page := layoutPagedHTML(t, src, 1000).Pages[0]
	names := namedAnchors(page)
	// Each line is 30pt; the <a name> paragraph has no line, so it is 0pt tall and
	// shares its top with the next paragraph.
	ys := map[string]float64{"block": 0, "inline": 30, "legacy": 60, "empty": 60}
	for name, y := range ys {
		a, ok := names[name]
		if !ok {
			t.Errorf("no anchor named %q (have %v)", name, names)
			continue
		}
		if math.Abs(a.YPt-y) > 0.01 {
			t.Errorf("%q at y %.2f, want %.0f", name, a.YPt, y)
		}
	}
	if y := glyphXs(page, 'y'); len(y) == 0 || math.Abs(names["inline"].XPt-y[0]) > 0.01 {
		t.Errorf("inline id at x %.2f, want its first glyph at %v", names["inline"].XPt, y)
	}
	if math.Abs(names["empty"].XPt-40) > 0.01 {
		t.Errorf("empty <a id> at x %.2f, want where the next text starts (40)", names["empty"].XPt)
	}
	if links := pageLinks(page); len(links) != 1 || links[0].Dest != "block" || links[0].URI != "" {
		t.Errorf("links %+v, want one in-document link to #block", links)
	}
}

// TestLinkAroundImageAndBlock: an image inside a link is clickable over its whole
// box, and a block-level link over its border box.
func TestLinkAroundImageAndBlock(t *testing.T) {
	src := `<html><head><style>body{margin:0}</style></head><body>
<p><a href="https://img.example/"><img style="width:40px;height:30px;display:inline-block;background:red"></a></p>
<a href="https://block.example/" style="display:block;width:100px;height:50px">block</a>
</body></html>`
	links := pageLinks(layoutPagedHTML(t, src, 1000).Pages[0])
	var img, block *layout.LinkItem
	for i := range links {
		switch links[i].URI {
		case "https://img.example/":
			img = &links[i]
		case "https://block.example/":
			block = &links[i]
		}
	}
	if img == nil || math.Abs(img.WPt-40) > 0.01 || math.Abs(img.HPt-30) > 0.01 {
		t.Errorf("image link %+v, want a 40x30 rect", img)
	}
	if block == nil || math.Abs(block.WPt-100) > 0.01 || math.Abs(block.HPt-50) > 0.01 {
		t.Errorf("block link %+v, want its 100x50 border box", block)
	}
}

// TestNoNavItemsWithoutLinksOrIDs: a document without links or ids flattens no
// link or anchor item, so its stream is what it was before.
func TestNoNavItemsWithoutLinksOrIDs(t *testing.T) {
	page := layoutPagedHTML(t, `<html><body><p>Plain <em>text</em></p><div>more</div></body></html>`, 1000).Pages[0]
	for _, it := range page.Items {
		if it.Kind == layout.LinkKind || it.Kind == layout.AnchorKind {
			t.Fatalf("unexpected nav item %+v", it)
		}
	}
}
