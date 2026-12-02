package omnidoc

import (
	"context"
	"image"
	"image/color"
	"testing"

	gendocx "github.com/nathanstitt/omnidoc/testdata/gen/docx"
)

// greyBox returns the bounding box, on page 0 at 72 DPI (1px = 1pt), of the
// rows and columns holding a run of at least 20 pixels within ±4 of c. The run
// length keeps antialiased text edges, which pass through every grey, out.
func greyBox(t *testing.T, doc *Document, c color.RGBA) image.Rectangle {
	t.Helper()
	img, err := doc.RasterizePage(context.Background(), 0, RasterOptions{DPI: 72, BundledFonts: true})
	if err != nil {
		t.Fatal(err)
	}
	rgba := img.(*image.RGBA)
	is := func(x, y int) bool {
		p := rgba.RGBAAt(x, y)
		return absU8(p.R, c.R) <= 4 && absU8(p.G, c.G) <= 4 && absU8(p.B, c.B) <= 4
	}
	var box image.Rectangle
	b := rgba.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		run := 0
		for x := b.Min.X; x < b.Max.X; x++ {
			if !is(x, y) {
				run = 0
				continue
			}
			if run++; run >= 20 {
				box = box.Union(image.Rect(x-run+1, y, x+1, y+1))
			}
		}
	}
	for x := b.Min.X; x < b.Max.X; x++ {
		run := 0
		for y := b.Min.Y; y < b.Max.Y; y++ {
			if !is(x, y) {
				run = 0
				continue
			}
			if run++; run >= 20 {
				box = box.Union(image.Rect(x, y-run+1, x+1, y+1))
			}
		}
	}
	return box
}

// A DOCX picture that cannot be shown keeps its size and paints the grey
// placeholder (#D0D0D0) a Word-compatible renderer shows, whether its bytes
// do not decode or its media part is missing.
func TestDOCXBrokenPicturePlaceholder(t *testing.T) {
	t.Parallel()
	grey := color.RGBA{0xD0, 0xD0, 0xD0, 0xff}
	cases := []struct {
		name string
		src  []byte
		w, h int // the picture's extent in points
	}{
		{"undecodable", gendocx.Core[brokenImageIndex(t)].Bytes(), 216, 108},
		{"missing part", gendocx.MissingImagePartDocx(), 144, 72},
	}
	for _, c := range cases {
		doc, err := OpenDOCXBytes(c.src)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		box := greyBox(t, doc, grey)
		if dx, dy := box.Dx()-c.w, box.Dy()-c.h; dx < -1 || dx > 1 || dy < -1 || dy > 1 {
			t.Errorf("%s: grey placeholder %v (%dx%d), want the picture's %dx%d", c.name, box, box.Dx(), box.Dy(), c.w, c.h)
		}
	}
}

func brokenImageIndex(t *testing.T) int {
	for i, f := range gendocx.Core {
		if f.Name == "broken-image" {
			return i
		}
	}
	t.Fatal("no broken-image core fixture")
	return -1
}

// An HTML <img> that fails to load draws Chromium's fallback frame: a 1px
// silver border at the image's size with the inside left empty.
func TestHTMLBrokenImageFrame(t *testing.T) {
	t.Parallel()
	silver := color.RGBA{0xC0, 0xC0, 0xC0, 0xff}
	doc, err := OpenHTMLBytes([]byte(`<body style="margin:10pt"><img src="data:image/png;base64,AAAA" width="120" height="60"></body>`), WithBundledFonts())
	if err != nil {
		t.Fatal(err)
	}
	box := greyBox(t, doc, silver)
	if box.Dx() != 120 || box.Dy() != 60 {
		t.Errorf("silver frame %v (%dx%d), want 120x60", box, box.Dx(), box.Dy())
	}
	img, _ := doc.RasterizePage(context.Background(), 0, RasterOptions{DPI: 72, BundledFonts: true})
	mid := img.(*image.RGBA).RGBAAt(box.Min.X+60, box.Min.Y+30)
	if mid != (color.RGBA{0xff, 0xff, 0xff, 0xff}) {
		t.Errorf("frame interior = %v, want white (a frame, not a fill)", mid)
	}
}
