package cssbox

import (
	"image/color"

	"github.com/nathanstitt/omnidoc/pkg/docx"
	gcss "github.com/nathanstitt/omnidoc/pkg/internal/css"
	lcssbox "github.com/nathanstitt/omnidoc/pkg/internal/layout/cssbox"
	"github.com/nathanstitt/omnidoc/pkg/internal/style"
)

// A paragraph's borders (w:pBdr) and shading (w:shd) map onto a CSS box with
// Word's geometry:
//
//   - the text stays at the paragraph's indents; a border sits w:space points
//     outside it, so margin = indent − space − border width and padding =
//     space (a left bar can hang into the page margin, as in Word);
//   - shading fills the border box: the text area plus, where a border
//     exists, the space out to it;
//   - space before and after stays outside the box (margins).
//
// Consecutive paragraphs with identical borders and indents form one border
// group, which Word draws as one box: the top border above the first
// paragraph only, the bottom border below the last only, the w:between border
// above each later paragraph, and the space between the paragraphs inside the
// box, filled with the upper paragraph's shading. Shading alone does not
// group: consecutive shaded paragraphs without borders each fill their own
// text area and the space between them stays white.
//
// A group lowers to ONE wrapper block carrying the side borders and the
// shared fill, with the paragraphs as its children. Per-paragraph boxes would
// meet at fractional y positions, where antialiasing leaves a light seam
// across the bar and the fill at every paragraph boundary. When the shading
// differs inside a group, each paragraph paints its own instead.

// framed is one lowered paragraph of a border group: its resolved formatting,
// everything it lowered to, and the in-flow blocks among those (floats
// excluded).
type framed struct {
	eff    style.EffectiveParagraph
	boxes  []*lcssbox.Box
	blocks []*lcssbox.Box
}

// decorated reports whether a paragraph paints any border or shading.
func decorated(eff style.EffectiveParagraph) bool {
	return eff.HasShading || hasBorders(eff.Borders)
}

func hasBorders(b docx.BoxBorders) bool {
	for _, e := range []docx.Border{b.Top, b.Left, b.Bottom, b.Right, b.Between, b.Bar} {
		if edgeVisible(e) {
			return true
		}
	}
	return false
}

func edgeVisible(e docx.Border) bool { return !e.None && e.SizeEighthPt > 0 }

// sameGroup reports whether b continues a's border group: both have borders,
// identical ones, and identical indents.
func sameGroup(a, b style.EffectiveParagraph) bool {
	return hasBorders(a.Borders) && a.Borders == b.Borders &&
		a.IndentLeftPt == b.IndentLeftPt && a.IndentRightPt == b.IndentRightPt
}

// decorate applies a paragraph's four edges, their spacing, and its fill to
// one box whose margins hold the paragraph's spacing and indents. It returns
// the left and right padding it set (0 where that edge has no border).
func decorate(cs *gcss.ComputedStyle, eff style.EffectiveParagraph, logf func(string, ...any)) (padL, padR float64) {
	bd := eff.Borders
	if edgeVisible(bd.Bar) {
		logf("docx: paragraph bar border (w:pBdr/w:bar) is not rendered")
	}
	if eff.HasShading {
		cs.BackgroundColor = eff.Shading
		if !eff.ShadingExact {
			logf("docx: shading pattern drawn as its average colour, not as lines")
		}
	}
	if w := applyEdge(&cs.BorderLeftWidth, &cs.BorderLeftStyle, &cs.BorderLeftColor, bd.Left, logf); w >= 0 {
		padL = float64(bd.Left.SpacePt)
		cs.PaddingLeft = pt(padL)
		cs.MarginLeft = pt(eff.IndentLeftPt - padL - w)
	}
	if w := applyEdge(&cs.BorderRightWidth, &cs.BorderRightStyle, &cs.BorderRightColor, bd.Right, logf); w >= 0 {
		padR = float64(bd.Right.SpacePt)
		cs.PaddingRight = pt(padR)
		cs.MarginRight = pt(eff.IndentRightPt - padR - w)
	}
	if applyEdge(&cs.BorderTopWidth, &cs.BorderTopStyle, &cs.BorderTopColor, bd.Top, logf) >= 0 {
		cs.PaddingTop = pt(float64(bd.Top.SpacePt))
	}
	if applyEdge(&cs.BorderBottomWidth, &cs.BorderBottomStyle, &cs.BorderBottomColor, bd.Bottom, logf) >= 0 {
		cs.PaddingBottom = pt(float64(bd.Bottom.SpacePt))
	}
	return padL, padR
}

// frameGroup lowers a border group (len ≥ 1, every paragraph decorated) to
// one block box wrapping the paragraphs' boxes. A paragraph split by a page
// break contributes several blocks; they join without a between border.
func frameGroup(group []framed, logf func(string, ...any)) *lcssbox.Box {
	first := group[0].eff
	cs := gcss.InitialStyle()
	cs.Display = "block"
	cs.MarginLeft, cs.MarginRight = pt(first.IndentLeftPt), pt(first.IndentRightPt)
	padL, padR := decorate(&cs, first, logf)
	box := &lcssbox.Box{Kind: lcssbox.BoxBlock, Display: lcssbox.DisplayBlock, Formatting: lcssbox.BlockFC, Style: cs}

	shared := true
	for _, f := range group[1:] {
		shared = shared && f.eff.HasShading == first.HasShading && f.eff.Shading == first.Shading
	}
	if !shared {
		box.Style.BackgroundColor = color.RGBA{}
	}
	var blocks []*lcssbox.Box
	for gi, f := range group {
		box.Children = append(box.Children, f.boxes...)
		for bi, b := range f.blocks {
			blocks = append(blocks, b)
			c := &b.Style
			// The wrapper holds the indents; each paragraph spans its full
			// inner width (over the wrapper's padding) so a between border and
			// a paragraph's own fill reach the side borders.
			c.MarginLeft, c.PaddingLeft = pt(-padL), pt(padL)
			c.MarginRight, c.PaddingRight = pt(-padR), pt(padR)
			if !shared && f.eff.HasShading {
				c.BackgroundColor = f.eff.Shading
				if bi == 0 && !f.eff.ShadingExact {
					logf("docx: shading pattern drawn as its average colour, not as lines")
				}
			}
			if gi > 0 && bi == 0 && applyEdge(&c.BorderTopWidth, &c.BorderTopStyle, &c.BorderTopColor, first.Borders.Between, logf) >= 0 {
				c.PaddingTop = pt(float64(first.Borders.Between.SpacePt))
			}
		}
	}
	if len(blocks) == 0 {
		return box
	}
	// The space between two paragraphs becomes the upper one's padding (the
	// value margin collapsing would have produced), so a fill of its own, when
	// the shading differs, runs down to the next paragraph.
	for i, b := range blocks[:len(blocks)-1] {
		next := blocks[i+1]
		gap := collapsedGap(b.Style.MarginBottom, next.Style.MarginTop)
		b.Style.MarginBottom, next.Style.MarginTop = pt(0), pt(0)
		b.Style.PaddingBottom = pt(gap)
	}
	// Spacing before the first and after the last paragraph lies outside the
	// box; the border's space moves onto those paragraphs so their own fill
	// (when the shading differs) reaches the top and bottom borders.
	top, bottom := blocks[0], blocks[len(blocks)-1]
	box.Style.MarginTop, top.Style.MarginTop = top.Style.MarginTop, pt(0)
	box.Style.MarginBottom, bottom.Style.MarginBottom = bottom.Style.MarginBottom, pt(0)
	top.Style.PaddingTop, box.Style.PaddingTop = box.Style.PaddingTop, pt(0)
	bottom.Style.PaddingBottom, box.Style.PaddingBottom = box.Style.PaddingBottom, pt(0)
	return box
}

// collapsedGap is the space CSS margin collapsing leaves between two adjoining
// block margins.
func collapsedGap(after, before gcss.Length) float64 {
	a, b := after.Value, before.Value
	return max(a, b, 0) + min(a, b, 0)
}

// applyBorders maps a table or cell BoxBorders onto the per-edge border fields.
func applyBorders(cs *gcss.ComputedStyle, b docx.BoxBorders, logf func(string, ...any)) {
	applyEdge(&cs.BorderTopWidth, &cs.BorderTopStyle, &cs.BorderTopColor, b.Top, logf)
	applyEdge(&cs.BorderBottomWidth, &cs.BorderBottomStyle, &cs.BorderBottomColor, b.Bottom, logf)
	applyEdge(&cs.BorderLeftWidth, &cs.BorderLeftStyle, &cs.BorderLeftColor, b.Left, logf)
	applyEdge(&cs.BorderRightWidth, &cs.BorderRightStyle, &cs.BorderRightColor, b.Right, logf)
}

// applyEdge maps one OOXML border edge onto a CSS edge and returns its width
// in points, or -1 when the edge draws nothing (unset, nil/none, or sz=0 —
// the edge is then left untouched). w:sz is eighths of a point; an absent or
// "auto" colour is black, which is what Word draws.
func applyEdge(width *gcss.Length, styleOut *string, col *color.RGBA, e docx.Border, logf func(string, ...any)) float64 {
	if !edgeVisible(e) {
		return -1
	}
	css, factor, exact := borderCSS(e.Style)
	if !exact {
		logf("docx: border style %q drawn as %s", e.Style, css)
	}
	w := float64(e.SizeEighthPt) / 8 * factor
	*width = pt(w)
	*styleOut = css
	*col = color.RGBA{A: 0xff}
	if e.HasColor {
		*col = e.Color
	}
	return w
}

// borderCSS maps an ST_Border name onto a CSS border-style. factor turns w:sz
// into the CSS width: Word's sz is the width of ONE line of a compound border,
// and CSS double splits its width into three equal thirds (line, gap, line).
// exact is false where CSS has no equivalent and the nearest style is drawn
// (dot-dash patterns, wave, triple and thin-thick lines, and the art borders,
// which are only valid on pages).
func borderCSS(name string) (css string, factor float64, exact bool) {
	switch name {
	case "", "single", "thick":
		return "solid", 1, true
	case "double":
		return "double", 3, true
	case "dotted":
		return "dotted", 1, true
	case "dashed", "dashSmallGap":
		return "dashed", 1, true
	case "inset", "outset":
		return name, 1, true
	case "threeDEmboss":
		return "ridge", 1, false
	case "threeDEngrave":
		return "groove", 1, false
	case "dotDash", "dotDotDash", "dashDotStroked":
		return "dashed", 1, false
	case "triple", "thinThickSmallGap", "thickThinSmallGap", "thinThickThinSmallGap",
		"thinThickMediumGap", "thickThinMediumGap", "thinThickThinMediumGap",
		"thinThickLargeGap", "thickThinLargeGap", "thinThickThinLargeGap", "doubleWave":
		return "double", 3, false
	}
	return "solid", 1, false
}
