package svg

import "github.com/nathanstitt/omnidoc/pkg/internal/render"

// buildNestedSVG converts an <svg> inside the document into a new viewport
// (SVG 2 §5.1.2). x and y place it, width and height size it (auto, or
// absent, is 100%), and its own viewBox and preserveAspectRatio map its
// content into it; the content's percentages resolve against that viewBox,
// or against the viewport without one. overflow is hidden unless the element
// says otherwise (the UA style sheet's svg:not(:root)), so the content is
// clipped to the viewport. A zero or negative width or height disables the
// element. Its transform, opacity, clip-path, mask and filter apply as on a
// <g>.
func (b *sceneBuilder) buildNestedSVG(el *element, st Style, ctx *cascadeCtx) Node {
	x, _ := lengthOrPercentOfViewport(el.attrs["x"], b.vp.w)
	y, _ := lengthOrPercentOfViewport(el.attrs["y"], b.vp.h)
	w, ok := lengthOrPercentOfViewport(el.attrs["width"], b.vp.w)
	if !ok {
		w = b.vp.w
	}
	h, ok := lengthOrPercentOfViewport(el.attrs["height"], b.vp.h)
	if !ok {
		h = b.vp.h
	}
	if w <= 0 || h <= 0 {
		return nil
	}

	vm := render.Identity
	inner := viewport{w: w, h: h}
	if vbAttr, ok := el.attrs["viewBox"]; ok {
		if vb, ok := parseViewBox(vbAttr); ok {
			vm = viewBoxMatrix(vb, w, h, el.attrs["preserveAspectRatio"])
			inner = viewport{w: vb.W, h: vb.H}
		} else {
			b.logf("svg: ignoring viewBox=%q on a nested <svg>: unparseable or non-positive extent", vbAttr)
		}
	}
	saved := b.vp
	b.vp = inner
	kids := b.buildGroup(el, st, ctx)
	b.vp = saved

	place := &Group{M: render.Translate(x, y), Opacity: 1, Kids: []Node{
		&Group{M: vm, Opacity: 1, Kids: kids.Kids},
	}}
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
