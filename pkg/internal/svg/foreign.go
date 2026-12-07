package svg

import (
	"strings"

	"github.com/nathanstitt/omnidoc/pkg/internal/render"
)

// Foreign is the content of a <foreignObject>: markup in another vocabulary,
// in practice XHTML, laid out in a W x H box at the origin of its user space.
// This package cannot lay out HTML; pkg/svg/draw hands the node to a painter
// the HTML layer supplies (draw.Renderer.Foreign) and draws nothing without
// one.
type Foreign struct {
	W, H   float64
	Markup string // the element's content, verbatim from the source
}

func (*Foreign) isNode() {}

// buildForeign converts a <foreignObject>. x and y place its box, width and
// height size it (a zero, negative or absent size disables it, as auto is 0
// here), and the content is clipped to the box unless overflow says
// otherwise (the UA style sheet makes it hidden). The element's transform,
// opacity, clip-path, mask and filter sit on a wrapping group, as on a <g>.
func (b *sceneBuilder) buildForeign(el *element, st Style, ctx *cascadeCtx) Node {
	if !st.visible || strings.TrimSpace(el.raw) == "" {
		return nil
	}
	x, _ := lengthOrPercentOfViewport(el.attrs["x"], b.vp.w)
	y, _ := lengthOrPercentOfViewport(el.attrs["y"], b.vp.h)
	w, wOK := lengthOrPercentOfViewport(el.attrs["width"], b.vp.w)
	h, hOK := lengthOrPercentOfViewport(el.attrs["height"], b.vp.h)
	if !wOK || !hOK || w <= 0 || h <= 0 {
		return nil
	}

	place := &Group{M: render.Translate(x, y), Opacity: 1, Kids: []Node{&Foreign{W: w, H: h, Markup: el.raw}}}
	if wantsViewportClip(el, ctx) {
		place.ViewportClip = viewportRectPath(w, h)
	}

	g := &Group{M: elementTransform(el, b.logf), Opacity: st.opacity, Kids: []Node{place}}
	if ref, ok := st.ClipPathRef(); ok {
		g.ClipPath = b.resolveClipPathRef(ref)
	}
	if ref, ok := st.MaskRef(); ok {
		g.Mask = b.resolveMaskRef(ref)
	}
	if ref, ok := st.FilterRef(); ok {
		f, ok := b.resolveFilterRef(ref, el, st)
		if !ok {
			return nil // not rendered at all; see buildGroupElement
		}
		g.Filter = f
	}
	return g
}

// Styles returns the text of the document's <style> elements, in document
// order. Foreign content belongs to the same document and is styled by the
// same rules — an @font-face declared there is how it gets its fonts — so the
// painter that lays it out needs them.
func (d *Document) Styles() string { return d.styles }

// collectStyles concatenates the text of every SVG <style> element under el.
func collectStyles(el *element, out *strings.Builder) {
	if el == nil {
		return
	}
	if el.space == svgNS && el.local == "style" {
		out.WriteString(el.text)
		out.WriteByte('\n')
	}
	for _, kid := range el.kids {
		collectStyles(kid, out)
	}
}
