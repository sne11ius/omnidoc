package draw

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	stddraw "image/draw"
	"image/png"
	"strings"
	"testing"

	"github.com/nathanstitt/omnidoc/pkg/internal/raster"
	"github.com/nathanstitt/omnidoc/pkg/internal/render"
	"github.com/nathanstitt/omnidoc/pkg/internal/svg"
)

// pngDataURI encodes a picture of w x h pixels, colored by at, as a data: URI.
func pngDataURI(t *testing.T, w, h int, at func(x, y int) color.RGBA) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, at(x, y))
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

var (
	red    = color.RGBA{255, 0, 0, 255}
	green  = color.RGBA{0, 255, 0, 255}
	blue   = color.RGBA{0, 0, 255, 255}
	yellow = color.RGBA{255, 255, 0, 255}
	white  = color.RGBA{255, 255, 255, 255}
)

// quadrants is a 2x2 picture: red, green / blue, yellow.
func quadrants(t *testing.T) string {
	return pngDataURI(t, 2, 2, func(x, y int) color.RGBA {
		return [2][2]color.RGBA{{red, green}, {blue, yellow}}[y][x]
	})
}

func near(got, want color.RGBA, tol int) bool {
	d := func(a, b uint8) int {
		if a > b {
			return int(a - b)
		}
		return int(b - a)
	}
	return d(got.R, want.R) <= tol && d(got.G, want.G) <= tol && d(got.B, want.B) <= tol
}

func expectAt(t *testing.T, img *image.RGBA, x, y int, want color.RGBA, what string) {
	t.Helper()
	if got := img.RGBAAt(x, y); !near(got, want, 8) {
		t.Errorf("%s at (%d,%d) = %+v, want %+v", what, x, y, got, want)
	}
}

// A raster <image> lands in its x/y/width/height viewport the right way up.
func TestImageRasterPlacedUpright(t *testing.T) {
	src := `<svg xmlns="http://www.w3.org/2000/svg" width="40" height="40">
	  <image href="` + quadrants(t) + `" x="10" y="10" width="20" height="20" preserveAspectRatio="none"/>
	</svg>`
	img := renderSVG(t, src, 40, 40)
	expectAt(t, img, 14, 14, red, "top left")
	expectAt(t, img, 25, 14, green, "top right")
	expectAt(t, img, 14, 25, blue, "bottom left")
	expectAt(t, img, 25, 25, yellow, "bottom right")
	expectAt(t, img, 5, 5, white, "outside")
	expectAt(t, img, 35, 35, white, "outside")
}

// The legacy xlink:href works as href does.
func TestImageXlinkHref(t *testing.T) {
	src := `<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="20" height="20">
	  <image xlink:href="` + quadrants(t) + `" width="20" height="20"/>
	</svg>`
	img := renderSVG(t, src, 20, 20)
	expectAt(t, img, 4, 4, red, "top left")
}

// preserveAspectRatio: meet fits a 2:1 picture into a square, centered;
// slice fills the square and is clipped to it; none stretches it.
func TestImagePreserveAspectRatio(t *testing.T) {
	wide := pngDataURI(t, 2, 1, func(x, y int) color.RGBA { return [2]color.RGBA{red, blue}[x] })
	render := func(par string) *image.RGBA {
		return renderSVG(t, `<svg xmlns="http://www.w3.org/2000/svg" width="60" height="40">
		  <image href="`+wide+`" x="20" y="10" width="20" height="20" preserveAspectRatio="`+par+`"/>
		</svg>`, 60, 40)
	}
	meet := render("xMidYMid meet")
	expectAt(t, meet, 25, 20, red, "meet left")
	expectAt(t, meet, 35, 20, blue, "meet right")
	expectAt(t, meet, 25, 12, white, "meet above the band")
	expectAt(t, meet, 25, 28, white, "meet below the band")

	slice := render("xMidYMid slice")
	expectAt(t, slice, 25, 12, red, "slice fills the height")
	expectAt(t, slice, 35, 28, blue, "slice fills the height")
	expectAt(t, slice, 15, 20, white, "slice clipped left of the viewport")
	expectAt(t, slice, 45, 20, white, "slice clipped right of the viewport")

	none := render("none")
	expectAt(t, none, 25, 12, red, "none stretched")
	expectAt(t, none, 35, 28, blue, "none stretched")
}

// width and height default to the picture's intrinsic size.
func TestImageAutoSize(t *testing.T) {
	src := `<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10">
	  <image href="` + quadrants(t) + `" x="4" y="4"/>
	</svg>`
	img := renderSVG(t, src, 10, 10)
	expectAt(t, img, 4, 4, red, "intrinsic top left")
	expectAt(t, img, 5, 5, yellow, "intrinsic bottom right")
	expectAt(t, img, 7, 7, white, "past the intrinsic size")
}

// Opacity, transform and clip-path apply to the <image> as to a shape.
func TestImageOpacityTransformClip(t *testing.T) {
	solid := pngDataURI(t, 1, 1, func(int, int) color.RGBA { return blue })
	src := `<svg xmlns="http://www.w3.org/2000/svg" width="40" height="40">
	  <clipPath id="c"><rect x="0" y="0" width="10" height="20"/></clipPath>
	  <image href="` + solid + `" width="20" height="20" opacity="0.5" transform="translate(20 10)" clip-path="url(#c)"/>
	</svg>`
	img := renderSVG(t, src, 40, 40)
	expectAt(t, img, 25, 20, color.RGBA{128, 128, 255, 255}, "half-transparent, moved")
	expectAt(t, img, 35, 20, white, "clipped away")
	expectAt(t, img, 5, 20, white, "where it was before the transform")
}

// A filter on the <image> runs over the picture (here: to gray).
func TestImageFilter(t *testing.T) {
	solid := pngDataURI(t, 1, 1, func(int, int) color.RGBA { return red })
	src := `<svg ` + filterHdr + ` width="20" height="20">
	  <filter id="g"><feColorMatrix type="saturate" values="0"/></filter>
	  <image href="` + solid + `" width="20" height="20" filter="url(#g)"/>
	</svg>`
	img, _ := renderFilterSVG(t, src, 20, 20)
	got := img.RGBAAt(10, 10)
	if got.R != got.G || got.G != got.B || got.R == 255 {
		t.Errorf("filtered = %+v, want a gray", got)
	}
}

// An SVG document in a data: URI is drawn as vectors, mapped by its viewBox
// and clipped to the image viewport.
func TestImageSVGDocument(t *testing.T) {
	inner := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10">` +
		`<rect x="-10" y="0" width="15" height="10" fill="red"/></svg>`
	for name, href := range map[string]string{
		"base64":  "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(inner)),
		"percent": "data:image/svg+xml," + strings.NewReplacer("<", "%3C", ">", "%3E", `"`, "%22", "#", "%23", " ", "%20").Replace(inner),
	} {
		t.Run(name, func(t *testing.T) {
			src := `<svg xmlns="http://www.w3.org/2000/svg" width="60" height="40">
			  <image href="` + href + `" x="20" y="0" width="40" height="40" preserveAspectRatio="none"/>
			</svg>`
			img := renderSVG(t, src, 60, 40)
			expectAt(t, img, 30, 20, red, "left half of the document")
			expectAt(t, img, 50, 20, white, "right half of the document")
			expectAt(t, img, 10, 20, white, "overflow left of the viewport")
		})
	}
}

// An external href or an undecodable picture skips the element with a log.
func TestImageSkipped(t *testing.T) {
	for name, href := range map[string]string{
		"external":  "picture.png",
		"undecoded": "data:image/png;base64,AAAA",
	} {
		t.Run(name, func(t *testing.T) {
			src := `<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10">
			  <image href="` + href + `" width="10" height="10"/>
			</svg>`
			var logs []string
			img := renderSVGLogs(t, src, 10, 10, &logs)
			expectAt(t, img, 5, 5, white, "nothing drawn")
			if len(logs) == 0 || !strings.Contains(strings.Join(logs, "\n"), "<image>") {
				t.Errorf("logs = %q, want a note on the skipped <image>", logs)
			}
		})
	}
}

// renderSVGLogs is renderSVG, collecting the parser's log lines into logs.
func renderSVGLogs(t *testing.T, src string, w, h int, logs *[]string) *image.RGBA {
	t.Helper()
	doc, err := svg.Parse([]byte(src), func(f string, a ...any) { *logs = append(*logs, fmt.Sprintf(f, a...)) })
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	stddraw.Draw(img, img.Bounds(), image.NewUniform(color.White), image.Point{}, stddraw.Src)
	New(doc).DrawVector(raster.New(img), render.Identity)
	return img
}
