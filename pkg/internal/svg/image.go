package svg

import (
	"bytes"
	"image"
	"strings"

	// Blank-imported for their decoders' registration with image.Decode.
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	"github.com/nathanstitt/omnidoc/pkg/internal/render"
	"github.com/nathanstitt/omnidoc/pkg/internal/webp"
	"github.com/nathanstitt/omnidoc/pkg/resource"
)

// maxImagePixels bounds the pixel count of one decoded <image>. A data: URI
// is untrusted input, and a tiny PNG can declare an enormous canvas; the
// header is checked before the pixels are allocated.
const maxImagePixels = 64 << 20

// Image is a raster picture from an <image> element. Img is drawn into the
// unit square [0,1]x[0,1] mapped by M into the parent's user space, the
// convention of render.Device.DrawImage (row 0 of the picture at y=1).
type Image struct {
	M   render.Matrix
	Img image.Image
}

func (*Image) isNode() {}

// buildImage converts an <image> element. The picture comes from a data: URI:
// PNG, JPEG, GIF or WebP, drawn as an Image, or an SVG document, whose scene
// is grafted in as a group. Either is placed into the x/y/width/height
// viewport by preserveAspectRatio and clipped to it where it can overflow.
// The element's transform, opacity, clip-path, mask and filter sit on a
// wrapping group, as on a <g>.
//
// An external href would need a resource loader, which the parser does not
// have; it is logged and the element skipped, as is a picture that does not
// decode.
func (b *sceneBuilder) buildImage(el *element, st Style, ctx *cascadeCtx) Node {
	if !st.visible {
		return nil
	}
	href := strings.TrimSpace(el.attrs["href"])
	if href == "" {
		return nil
	}
	if !strings.HasPrefix(href, "data:") {
		b.warnOnceMsg("svg-image-external", "svg: <image> with an external href is not supported (skipped)")
		return nil
	}
	data, contentType, err := resource.LoadDataURL(href)
	if err != nil {
		b.warnOnceMsg("svg-image-data", "svg: <image> with a malformed data: URI (skipped)")
		return nil
	}

	var content Node
	var iw, ih float64 // intrinsic size in user units
	var vb *viewBox    // the referenced SVG's own viewBox, if any
	clip := false      // whether the content can overflow the viewport
	par := el.attrs["preserveAspectRatio"]
	if isSVGContent(contentType, data) {
		doc, err := Parse(data, b.logf)
		if err != nil || doc.root == nil {
			b.warnOnceMsg("svg-image-svg", "svg: <image> with an unreadable SVG document (skipped)")
			return nil
		}
		iw, ih, vb = doc.WidthPt, doc.HeightPt, doc.vb
		content = doc.root
		clip = true // a document's root clips to its viewport by default
	} else {
		img, ok := decodeImage(data, contentType)
		if !ok {
			b.warnOnceMsg("svg-image-decode", "svg: <image> whose picture does not decode (skipped)")
			return nil
		}
		bounds := img.Bounds()
		iw, ih = float64(bounds.Dx()), float64(bounds.Dy())
		// The picture's own space is its pixel grid, y down; DrawImage's unit
		// square has row 0 at y=1.
		content = &Image{M: render.Scale(iw, -ih).Mul(render.Translate(0, ih)), Img: img}
	}
	if iw <= 0 || ih <= 0 {
		return nil
	}

	x, _ := lengthOrPercentOfViewport(el.attrs["x"], b.vp.w)
	y, _ := lengthOrPercentOfViewport(el.attrs["y"], b.vp.h)
	w, wOK := lengthOrPercentOfViewport(el.attrs["width"], b.vp.w)
	h, hOK := lengthOrPercentOfViewport(el.attrs["height"], b.vp.h)
	// width/height auto (SVG 2): the intrinsic size, or the other axis by the
	// intrinsic ratio.
	switch {
	case !wOK && !hOK:
		w, h = iw, ih
	case !wOK:
		w = h * iw / ih
	case !hOK:
		h = w * ih / iw
	}
	if w <= 0 || h <= 0 {
		return nil
	}

	src := viewBox{0, 0, iw, ih}
	if vb != nil {
		src = *vb
	}
	if fields := strings.Fields(par); len(fields) >= 2 && fields[1] == "slice" {
		clip = true
	}
	place := &Group{M: render.Translate(x, y), Opacity: 1, Kids: []Node{
		&Group{M: viewBoxMatrix(src, w, h, par), Opacity: 1, Kids: []Node{content}},
	}}
	if clip {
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

// isSVGContent reports whether a data: URI's payload is an SVG document: by
// its media type, or, for a missing or generic one, by its first tag.
func isSVGContent(contentType string, data []byte) bool {
	ct := strings.ToLower(strings.TrimSpace(strings.SplitN(contentType, ";", 2)[0]))
	switch ct {
	case "image/svg+xml":
		return true
	case "", "text/plain", "application/octet-stream", "text/xml", "application/xml":
		head := bytes.TrimSpace(data)
		if len(head) > 512 {
			head = head[:512]
		}
		return bytes.Contains(head, []byte("<svg"))
	}
	return false
}

// decodeImage decodes a raster picture, refusing one whose header declares
// more than maxImagePixels.
func decodeImage(data []byte, contentType string) (image.Image, bool) {
	ct := strings.ToLower(strings.TrimSpace(strings.SplitN(contentType, ";", 2)[0]))
	isWebP := ct == "image/webp" || len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP"
	var cfg image.Config
	var err error
	if isWebP {
		cfg, err = webp.DecodeConfig(bytes.NewReader(data))
	} else {
		cfg, _, err = image.DecodeConfig(bytes.NewReader(data))
	}
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > maxImagePixels {
		return nil, false
	}
	var img image.Image
	if isWebP {
		img, err = webp.Decode(bytes.NewReader(data))
	} else {
		img, _, err = image.Decode(bytes.NewReader(data))
	}
	return img, err == nil
}
