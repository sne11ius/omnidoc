package css

import (
	"context"
	"strings"
	"sync"

	"github.com/nathanstitt/omnidoc/pkg/internal/html"
	layoutfont "github.com/nathanstitt/omnidoc/pkg/internal/layout/font"
	"github.com/nathanstitt/omnidoc/pkg/internal/layout/paint"
	"github.com/nathanstitt/omnidoc/pkg/internal/render"
	"github.com/nathanstitt/omnidoc/pkg/internal/svg"
	"github.com/nathanstitt/omnidoc/pkg/resource"
)

// ForeignPainter lays out and paints the <foreignObject> content of one SVG
// document (svg.Foreign, through draw.Renderer.Foreign). Each fragment is
// laid out as an HTML document as wide as its box, under the SVG's own
// <style> rules, and painted with the SVG's matrix; content taller than the
// box runs on below it, as overflow: visible lets it. The font faces the
// rules declare are loaded once and shared by every fragment.
type ForeignPainter struct {
	styles string
	loader resource.ResourceLoader
	sys    layoutfont.SystemFontProvider
	logf   func(string, ...any)

	once  sync.Once
	faces *layoutfont.FaceCache
}

// NewForeignPainter returns the painter for an SVG document whose <style>
// text is styles (svg.Document.Styles). loader and sys resolve resources and
// installed fonts as for an HTML document; either may be nil.
func NewForeignPainter(styles string, loader resource.ResourceLoader, sys layoutfont.SystemFontProvider, logf func(string, ...any)) *ForeignPainter {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	// "</" would end the <style> element the rules are wrapped in; "<\/" is
	// the same text to CSS.
	return &ForeignPainter{styles: strings.ReplaceAll(styles, "</", `<\/`), loader: loader, sys: sys, logf: logf}
}

// Paint lays out f and paints it with m mapping its box's user space to
// device space.
func (p *ForeignPainter) Paint(dev render.Device, f *svg.Foreign, m render.Matrix) {
	src := "<!DOCTYPE html><html><head><style>" + p.styles + "</style></head>" +
		`<body style="margin:0">` + f.Markup + "</body></html>"
	doc, err := html.Parse([]byte(src))
	if err != nil {
		p.logf("svg: <foreignObject> content does not parse as HTML: %v (skipped)", err)
		return
	}
	ctx := context.Background()
	root, fontFaces, err := BuildWithFonts(ctx, doc, p.loader, p.logf)
	if err != nil {
		p.logf("svg: <foreignObject> content: %v (skipped)", err)
		return
	}
	p.once.Do(func() {
		p.faces = layoutfont.NewFaceCacheWithFonts(fontFaces, p.loader, p.sys, p.logf)
	})
	pages, err := New(p.faces, p.loader, p.logf).Layout(ctx, root, f.W)
	if err != nil || pages == nil || len(pages.Pages) == 0 {
		p.logf("svg: <foreignObject> content did not lay out: %v (skipped)", err)
		return
	}
	paint.PaintPage(dev, &pages.Pages[0], m)
}
