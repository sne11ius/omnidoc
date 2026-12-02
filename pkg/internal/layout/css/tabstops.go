package css

import (
	"image/color"
	"math"

	gcss "github.com/nathanstitt/omnidoc/pkg/internal/css"
	"github.com/nathanstitt/omnidoc/pkg/internal/layout/inline"
)

// Word-processor tab stops (gcss.TabStops). A tab's advance depends on where it
// sits on its line and, for a right, center or decimal stop, on the text after
// it, so tabs are placed per line rather than at shaping: before each line is
// broken, resolveTabs re-places the tabs of the glyphs still to lay out, starting
// from that line's start. The breaker then sees the real advances, so a line
// ending in a right-aligned page number breaks exactly where the text fits.

// tabEpsilon keeps a pen sitting exactly on a stop from choosing that stop: a
// tab always moves to a stop right of the pen, as in Word.
const tabEpsilon = 1e-6

// resolveTabs sets Advance and Leader on each tab in glyphs (the rest of an inline
// formatting context), for a line whose first glyph starts x points right of the
// content-box left and which is width points wide. It stops at a hard break (the
// next line resolves its own tabs) and once the pen is past the line's end, since
// the glyphs beyond belong to later lines.
func resolveTabs(glyphs []inline.Glyph, ts *gcss.TabStops, x, width float64) {
	end := x + width
	for i := range glyphs {
		g := &glyphs[i]
		if g.Break || x > end {
			return
		}
		if !g.Tab {
			x += g.Advance
			continue
		}
		stop := nextTabStop(ts, x)
		adv := stop.Pos - x
		switch stop.Align {
		case "right":
			adv -= inline.VisibleWidth(tabSegment(glyphs[i+1:]))
		case "center":
			adv -= inline.VisibleWidth(tabSegment(glyphs[i+1:])) / 2
		case "decimal":
			adv -= decimalOffset(tabSegment(glyphs[i+1:]))
		}
		if stop.Align != "left" {
			// Text aligned to end on a stop at the line's edge (the common right tab
			// at the margin) must not overflow it by a rounding error in the sum of
			// its advances, or the breaker would push it onto a line of its own.
			adv -= tabEpsilon
		}
		// Text wider than the room before its stop starts right at the tab, as in
		// Word: the tab collapses rather than pushing the text left of the pen.
		g.Advance = math.Max(adv, 0)
		g.Leader = stop.Leader
		x += g.Advance
	}
}

// nextTabStop is the first stop right of x: the nearest custom stop, else the
// next default stop. Default stops left of the last custom stop are never used,
// as in Word (a custom stop removes the default ones before it).
func nextTabStop(ts *gcss.TabStops, x float64) gcss.TabStop {
	for _, s := range ts.Stops {
		if s.Pos > x+tabEpsilon {
			return s
		}
	}
	n := math.Floor((x-ts.Origin)/ts.Interval) + 1
	pos := ts.Origin + n*ts.Interval
	if pos <= x+tabEpsilon {
		pos += ts.Interval
	}
	return gcss.TabStop{Pos: pos, Align: "left"}
}

// tabSegment is the text a tab aligns: the glyphs after it up to the next tab or
// hard break.
func tabSegment(glyphs []inline.Glyph) []inline.Glyph {
	for i, g := range glyphs {
		if g.Tab || g.Break {
			return glyphs[:i]
		}
	}
	return glyphs
}

// decimalOffset is the width of seg before its decimal separator, which a decimal
// stop aligns on: the first '.', or the first ',' when there is no '.' (a German
// "12,50"). Text with neither aligns its end on the stop, like a right stop.
func decimalOffset(seg []inline.Glyph) float64 {
	for _, sep := range []rune{'.', ','} {
		w := 0.0
		for _, g := range seg {
			if len(g.Runes) == 1 && g.Runes[0] == sep {
				return w
			}
			w += g.Advance
		}
	}
	return inline.VisibleWidth(seg)
}

// lastTab is the index of the last tab in line, or -1. Word justifies only the
// text after a line's last tab; the text before it is positioned by the stops.
func lastTab(line []inline.Glyph) int {
	for i := len(line) - 1; i >= 0; i-- {
		if line[i].Tab {
			return i
		}
	}
	return -1
}

// appendLeader fills a tab's gap [x, x+tab.Advance) with its leader glyphs, laid
// on a grid of the leader's own advance and ending at the gap's right edge, so
// the leader meets the text after it. A gap narrower than one leader glyph gets
// none.
func appendLeader(out []GlyphFragment, tab inline.Glyph, x float64) []GlyphFragment {
	lg, ok := inline.LeaderGlyph(tab)
	if !ok {
		return out
	}
	n := int(tab.Advance / lg.Advance)
	for k := 0; k < n; k++ {
		gx := x + tab.Advance - float64(n-k)*lg.Advance
		out = append(out, GlyphFragment{
			Outline: lg.Outline, X: gx, AdvancePt: lg.Advance, SizePt: lg.SizePt,
			Color:     color.RGBA{R: lg.Color.R, G: lg.Color.G, B: lg.Color.B, A: lg.Color.A},
			AscentPt:  lg.AscentPt,
			DescentPt: lg.DescentPt,
			Face:      lg.Face, GID: lg.GID, Runes: lg.Runes,
		})
	}
	return out
}
