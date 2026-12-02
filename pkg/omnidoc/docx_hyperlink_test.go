package omnidoc

import (
	"context"
	"image"
	"image/color"
	"testing"

	gendocx "github.com/nathanstitt/omnidoc/testdata/gen/docx"
)

// TestDOCXHyperlinkFormatting checks the hyperlink fixture by colour: a link
// looks the way its runs say, as in Word. The Hyperlink character style paints
// its blue with an underline (a horizontal blue run as wide as most of the
// words), the in-document link keeps its own navy without one, and nothing is
// painted in the #0000EE that links used to be forced into. At 216 DPI (3px per
// point) the strokes and the underline have cores of the exact colour.
func TestDOCXHyperlinkFormatting(t *testing.T) {
	t.Parallel()
	var fixture gendocx.CoreFixture
	for _, f := range gendocx.Core {
		if f.Name == "hyperlink" {
			fixture = f
		}
	}
	doc, err := OpenDOCXBytes(fixture.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	img, err := doc.RasterizePage(context.Background(), 0, RasterOptions{DPI: 216, BundledFonts: true})
	if err != nil {
		t.Fatal(err)
	}
	rgba := img.(*image.RGBA)
	// longestRow is the longest horizontal run of c on any row, and how many
	// pixels of c there are in all.
	longestRow := func(c color.RGBA) (longest, total int) {
		b := rgba.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			run := 0
			for x := b.Min.X; x < b.Max.X; x++ {
				if p := rgba.RGBAAt(x, y); absU8(p.R, c.R) <= 6 && absU8(p.G, c.G) <= 6 && absU8(p.B, c.B) <= 6 {
					run++
					total++
					longest = max(longest, run)
				} else {
					run = 0
				}
			}
		}
		return longest, total
	}
	if l, n := longestRow(gendocx.LinkStyleBlue); n == 0 || l < 240 {
		t.Errorf("Hyperlink-style link: %d blue pixels, longest row run %d, want blue text with its underline (run >= 240)", n, l)
	}
	if l, n := longestRow(gendocx.LinkOwnNavy); n == 0 || l >= 120 {
		t.Errorf("own-formatted link: %d navy pixels, longest row run %d, want navy text and no underline (run < 120)", n, l)
	}
	if _, n := longestRow(color.RGBA{R: 0x00, G: 0x00, B: 0xEE, A: 0xFF}); n != 0 {
		t.Errorf("%d pixels in the forced link blue #0000EE, want none", n)
	}
}
