package css

import (
	"math"
	"strings"

	"github.com/nathanstitt/omnidoc/pkg/internal/layout"
	"github.com/nathanstitt/omnidoc/pkg/internal/layout/cssbox"
	"github.com/nathanstitt/omnidoc/pkg/internal/layout/inline"
)

// NavMark is one navigation mark on a line: a link's extent on that line, or the
// position of destination names that start there. X0/X1 are page-space X (moved by
// translateFragment like the glyphs); Asc/Desc are the extent above and below the
// line's baseline, so the block stacker's baseline shifts carry it for free.
type NavMark struct {
	X0, X1    float64
	Asc, Desc float64
	// Link is set for a link mark: the target the covered glyphs share.
	Link *inline.Link
	// Names is set for an anchor mark (X1 == X0, Asc reaching the line top).
	Names []string
}

// boxLink returns the hyperlink target a box carries, or nil when it is not a link.
// An HTML href "#name" is an in-document destination; any other href is a URI, to
// which a DOCX w:anchor adds its fragment; a bare DOCX w:anchor is a destination.
func boxLink(b *cssbox.Box) *inline.Link {
	switch href := b.Href; {
	case strings.HasPrefix(href, "#"):
		return &inline.Link{Dest: href[1:]}
	case href != "":
		if b.LinkDest != "" && !strings.Contains(href, "#") {
			href += "#" + b.LinkDest
		}
		return &inline.Link{URI: href}
	case b.LinkDest != "":
		return &inline.Link{Dest: b.LinkDest}
	}
	return nil
}

// navGather is the navigation state gatherInlineRuns threads through an inline
// formatting context: the link the walk is inside, and destination names waiting
// for the next run (an empty <a id> has no run of its own, so its name starts
// wherever the next content does).
type navGather struct {
	link  *inline.Link
	names []string
}

// take returns the Nav for the next run — nil when there is neither a link nor a
// pending name, so a paragraph without either allocates nothing.
func (g *navGather) take(link *inline.Link) *inline.Nav {
	if link == nil && len(g.names) == 0 {
		return nil
	}
	n := &inline.Nav{Link: link, Anchors: g.names}
	g.names = nil
	return n
}

// flush gives names still pending at the end of an inline formatting context (an
// id'd element with nothing after it) to the last run, so they are not lost. They
// then start where that run starts — up to a line early, which is as close as a
// position with no content of its own can be placed here.
func (g *navGather) flush(runs []inline.Run) {
	if len(g.names) == 0 || len(runs) == 0 {
		return
	}
	last := &runs[len(runs)-1]
	n := &inline.Nav{Anchors: g.names}
	if last.Nav != nil {
		n.Link = last.Nav.Link
		n.Anchors = append(append([]string(nil), last.Nav.Anchors...), g.names...)
	}
	last.Nav = n
	g.names = nil
}

// lineNavMarks builds one line's marks while the line emitter walks its glyphs in
// visual order. A link mark covers the consecutive glyphs of one link; its
// horizontal extent runs from the first to the last glyph that occupies space on
// the page (ink, an atomic box, or an inline box's padding edge), so the spaces
// between words are inside and a trailing space is not.
type lineNavMarks struct {
	marks []NavMark
	cur   *NavMark // the open link mark, nil between links
}

// add records glyph g, placed at pen x on a line whose ascent is lineAsc.
func (m *lineNavMarks) add(g *inline.Glyph, x, lineAsc float64, placed map[*inline.Nav]bool) {
	nav := g.Nav
	if len(nav.Anchors) > 0 && !placed[nav] && !g.Space && !g.Break {
		placed[nav] = true
		m.marks = append(m.marks, NavMark{X0: x, X1: x, Asc: lineAsc, Names: nav.Anchors})
	}
	if nav.Link == nil {
		m.end()
		return
	}
	if m.cur != nil && *m.cur.Link != *nav.Link {
		m.end()
	}
	x0, x1, asc, desc, ok := glyphExtent(g, x)
	if !ok {
		return
	}
	if m.cur == nil {
		m.cur = &NavMark{X0: x0, X1: x1, Asc: asc, Desc: desc, Link: nav.Link}
		return
	}
	m.cur.X1 = math.Max(m.cur.X1, x1)
	m.cur.X0 = math.Min(m.cur.X0, x0)
	m.cur.Asc = math.Max(m.cur.Asc, asc)
	m.cur.Desc = math.Max(m.cur.Desc, desc)
}

// end closes the open link mark.
func (m *lineNavMarks) end() {
	if m.cur != nil {
		m.marks = append(m.marks, *m.cur)
		m.cur = nil
	}
}

// glyphExtent is the box a glyph occupies on its line: X from the pen, Y as the
// extent above/below the baseline. A text glyph covers its font's content area
// (ascent + descent, like an inline box's background), shifted with super/sub; an
// atomic box covers its border box. A space or a break occupies nothing (ok=false).
func glyphExtent(g *inline.Glyph, x float64) (x0, x1, asc, desc float64, ok bool) {
	if a := g.Atomic; a != nil {
		frag, _ := a.Ref.(*Fragment)
		if frag == nil {
			return 0, 0, 0, 0, false
		}
		x0 = x + a.MarginLeftPt
		return x0, x0 + frag.W, a.BaselinePt, frag.H - a.BaselinePt, true
	}
	if g.Break || (g.Outline == nil && !hasColorInk(g) && g.Edge == inline.EdgeNone) {
		return 0, 0, 0, 0, false
	}
	return x + g.XShiftPt, x + g.XShiftPt + g.Advance, g.AscentPt + g.BaselineShiftPt, g.DescentPt - g.BaselineShiftPt, true
}

// hasNav reports whether any glyph carries navigation data.
func hasNav(glyphs []inline.Glyph) bool {
	for i := range glyphs {
		if glyphs[i].Nav != nil {
			return true
		}
	}
	return false
}

// placeUnplacedAnchors positions the names of runs that never showed a visible
// glyph (a run of only spaces, or text cut by line-clamp): at the start of the last
// line, which is where the content they precede would have been.
func placeUnplacedAnchors(lines []LineFragment, glyphs []inline.Glyph, placed map[*inline.Nav]bool) {
	if len(lines) == 0 {
		return
	}
	last := &lines[len(lines)-1]
	var seen *inline.Nav
	for i := range glyphs {
		nav := glyphs[i].Nav
		if nav == nil || nav == seen || len(nav.Anchors) == 0 || placed[nav] {
			continue
		}
		seen = nav
		placed[nav] = true
		x := 0.0
		if len(last.Glyphs) > 0 {
			x = last.Glyphs[0].X
		}
		last.Nav = append(last.Nav, NavMark{X0: x, X1: x, Names: nav.Anchors})
	}
}

// appendNav emits the navigation items of fragment f: the anchor of its own box
// (an outline entry and/or destination names, at the border box's top-left), the
// link its box is (over the whole border box), and its lines' marks. It is called
// from appendSelfContent, which every paint path reaches exactly once per
// fragment, so each item sits inside the transform and filter brackets its box
// paints in and moves with it.
//
// A box split across pages emits its anchor once per piece; the pieces share
// OutlineOrder, names are resolved first-wins, and the consumer keeps the first
// (see layout.AnchorItem). That is deliberate, rather than marking the continuation
// pieces: lines, mixed blocks, tables and flex/grid containers each split in their
// own code, and a flag every split site must remember to set is a flag one of them
// eventually forgets.
func (f *Fragment) appendNav(dst []layout.Item) []layout.Item {
	if f.Box != nil {
		level := 0
		if f.OutlineOrder != 0 {
			level = f.Box.OutlineLvl
		}
		names := f.Box.IDs
		if len(f.Lines) == 0 && f.Box.Formatting == cssbox.InlineFC {
			// An inline formatting context with no line at all (only empty
			// inline elements, like <p><a id="x"></a></p>) produced no run to
			// carry its inline ids; the block's corner is where they are.
			names = append(append([]string(nil), names...), inlineIDs(f.Box)...)
		}
		if level > 0 || len(names) > 0 {
			a := &layout.AnchorItem{XPt: f.X, YPt: f.Y, Names: names}
			if level > 0 {
				a.Level, a.Title, a.Order = level, outlineTitle(f.Box), f.OutlineOrder
			}
			dst = append(dst, layout.Item{Kind: layout.AnchorKind, Anchor: a})
		}
		if l := boxLink(f.Box); l != nil {
			dst = append(dst, layout.Item{Kind: layout.LinkKind, Link: &layout.LinkItem{
				XPt: f.X, YPt: f.Y, WPt: f.W, HPt: f.H, URI: l.URI, Dest: l.Dest,
			}})
		}
	}
	for li := range f.Lines {
		ln := &f.Lines[li]
		for _, m := range ln.Nav {
			if m.Link != nil {
				dst = append(dst, layout.Item{Kind: layout.LinkKind, Link: &layout.LinkItem{
					XPt: m.X0, YPt: ln.BaselineY - m.Asc, WPt: m.X1 - m.X0, HPt: m.Asc + m.Desc,
					URI: m.Link.URI, Dest: m.Link.Dest,
				}})
			}
			if len(m.Names) > 0 {
				dst = append(dst, layout.Item{Kind: layout.AnchorKind, Anchor: &layout.AnchorItem{
					XPt: m.X0, YPt: ln.BaselineY - m.Asc, Names: m.Names,
				}})
			}
		}
	}
	return dst
}

// inlineIDs collects the ids of b's inline descendants, in document order.
func inlineIDs(b *cssbox.Box) []string {
	var out []string
	for _, c := range b.Children {
		switch c.Kind {
		case cssbox.BoxText:
			out = append(out, c.IDs...)
		case cssbox.BoxInline, cssbox.BoxAnonInline:
			out = append(out, c.IDs...)
			out = append(out, inlineIDs(c)...)
		}
	}
	return out
}
