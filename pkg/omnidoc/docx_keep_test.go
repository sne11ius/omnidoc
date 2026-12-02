package omnidoc

import (
	"context"
	"image"
	"image/color"
	"testing"

	gendocx "github.com/nathanstitt/omnidoc/testdata/gen/docx"
)

// TestDOCXKeepWithNextPages checks, by colour, which page each case of the
// keep-with-next fixture lands on. The expected pages are WordCraft's for the
// same document: each case starts a page whose filler leaves its paragraph a few
// lines at the foot.
func TestDOCXKeepWithNextPages(t *testing.T) {
	t.Parallel()
	var fixture gendocx.CoreFixture
	for _, f := range gendocx.Core {
		if f.Name == "keep-with-next" {
			fixture = f
		}
	}
	doc, err := OpenDOCXBytes(fixture.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if doc.PageCount() != 10 {
		t.Fatalf("pages = %d, want 10", doc.PageCount())
	}
	// has reports whether page i (0-based) shows ink of colour c, at 144 DPI so
	// bold 10pt text has cores of the exact colour.
	has := func(i int, c color.RGBA) bool {
		img, err := doc.RasterizePage(context.Background(), i, RasterOptions{DPI: 144, BundledFonts: true})
		if err != nil {
			t.Fatal(err)
		}
		rgba := img.(*image.RGBA)
		b := rgba.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				if p := rgba.RGBAAt(x, y); absU8(p.R, c.R) <= 6 && absU8(p.G, c.G) <= 6 && absU8(p.B, c.B) <= 6 {
					return true
				}
			}
		}
		return false
	}
	for _, c := range []struct {
		name string
		col  color.RGBA
		page int
		want bool
	}{
		{"keepNext heading left at the page foot", gendocx.KeepHeading, 0, false},
		{"keepNext heading with its paragraph", gendocx.KeepHeading, 1, true},
		{"widow control off: one line stays", gendocx.KeepNoWidow, 2, true},
		{"widow control off: the rest follows", gendocx.KeepNoWidow, 3, true},
		{"keepLines paragraph split", gendocx.KeepLinesPara, 4, false},
		{"keepLines paragraph whole", gendocx.KeepLinesPara, 5, true},
		{"keepNext chain left at the page foot", gendocx.KeepChain, 6, false},
		{"keepNext chain with its paragraph", gendocx.KeepChain, 7, true},
		{"table header row", gendocx.KeepTblHeader, 8, true},
		{"table header row repeated", gendocx.KeepTblHeader, 9, true},
	} {
		if got := has(c.page, c.col); got != c.want {
			t.Errorf("%s: page %d has its colour = %v, want %v", c.name, c.page+1, got, c.want)
		}
	}
}
