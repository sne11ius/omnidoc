package omnidoc

import (
	"context"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/nathanstitt/omnidoc/pkg/resource"
)

// rasterSVG opens src as a standalone SVG and rasterizes it at one pixel per
// user unit on white.
func rasterSVG(t *testing.T, src string, opts ...OpenOption) *image.RGBA {
	t.Helper()
	doc, err := OpenSVGBytes([]byte(src), append([]OpenOption{WithBundledFonts()}, opts...)...)
	if err != nil {
		t.Fatal(err)
	}
	img, err := doc.RasterizePage(context.Background(), 0, RasterOptions{DPI: 72, BundledFonts: true, Background: color.White})
	if err != nil {
		t.Fatal(err)
	}
	return img.(*image.RGBA)
}

func isRed(c color.RGBA) bool   { return c.R > 230 && c.G < 30 && c.B < 30 }

// The content of a <foreignObject> is laid out as HTML in its box, placed by
// x/y and the element's transform, and clipped to the box unless overflow is
// visible.
func TestForeignObjectLayout(t *testing.T) {
	block := `<div xmlns="http://www.w3.org/1999/xhtml" style="width:20px;height:40px;background:#ff0000"></div>`
	img := rasterSVG(t, `<svg xmlns="http://www.w3.org/2000/svg" width="120" height="60">
	  <foreignObject x="10" y="10" width="20" height="20">`+block+`</foreignObject>
	  <foreignObject x="40" y="10" width="20" height="20" overflow="visible">`+block+`</foreignObject>
	  <foreignObject width="10" height="10" transform="translate(80 10) scale(2)">`+block+`</foreignObject>
	</svg>`)
	for _, c := range []struct {
		x, y int
		red  bool
		what string
	}{
		{20, 20, true, "inside the box"},
		{20, 40, false, "below the box, clipped (overflow hidden by default)"},
		{50, 40, true, "below the box, overflow visible"},
		{5, 5, false, "outside"},
		{95, 25, true, "inside the scaled box"},
		{105, 25, false, "right of the scaled box"},
	} {
		if got := img.RGBAAt(c.x, c.y); isRed(got) != c.red {
			t.Errorf("%s at (%d,%d) = %+v, red %v", c.what, c.x, c.y, got, c.red)
		}
	}
}

// An @font-face in the SVG's own <style> reaches the foreign content, as the
// two belong to one document: the text sets in it, not in the fallback.
func TestForeignObjectUsesDocumentFontFace(t *testing.T) {
	woff2, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fonts", "webfont.woff2"))
	if err != nil {
		t.Fatal(err)
	}
	face := `@font-face{font-family:'Inline';src:url(inline.woff2)}`
	loader := WithResourceLoader(resource.MapLoader{"inline.woff2": {Data: woff2}})
	text := func(style string) *image.RGBA {
		return rasterSVG(t, `<svg xmlns="http://www.w3.org/2000/svg" width="200" height="40">
		  <defs><style>`+style+`</style></defs>
		  <foreignObject width="200" height="40"><div xmlns="http://www.w3.org/1999/xhtml"
		    style="font-family:'Inline',serif;font-size:24px">Hamburg</div></foreignObject>
		</svg>`, loader)
	}
	with, without := text(face), text("")
	ink := func(img *image.RGBA) (n int) {
		for i := 0; i < len(img.Pix); i += 4 {
			if img.Pix[i] < 128 {
				n++
			}
		}
		return n
	}
	if ink(with) == 0 || ink(without) == 0 {
		t.Fatalf("no text drawn: ink %d / %d", ink(with), ink(without))
	}
	same := true
	for i := range with.Pix {
		if with.Pix[i] != without.Pix[i] {
			same = false
			break
		}
	}
	if same {
		t.Error("the text looks the same with and without the @font-face; the document's font did not apply")
	}
}

// Element opacity applies to the foreign content as a whole.
func TestForeignObjectOpacity(t *testing.T) {
	img := rasterSVG(t, `<svg xmlns="http://www.w3.org/2000/svg" width="20" height="20">
	  <foreignObject width="20" height="20" opacity="0.5"><div xmlns="http://www.w3.org/1999/xhtml"
	    style="width:20px;height:20px;background:#ff0000"></div></foreignObject>
	</svg>`)
	if got := img.RGBAAt(10, 10); got.R < 240 || got.G < 110 || got.G > 145 {
		t.Errorf("half-transparent red = %+v, want about (255,128,128)", got)
	}
}
