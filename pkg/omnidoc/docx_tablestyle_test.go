package omnidoc

import (
	"context"
	"image"
	"image/color"
	"testing"

	gendocx "github.com/nathanstitt/omnidoc/testdata/gen/docx"
)

// TestDOCXTableStyleColours samples the table-style fixture for what its table
// styles must paint. Geometry (72 DPI, 1px = 1pt): both tables start at the
// 72pt margin with three 120pt columns, so x 186 is inside the first column
// and x 426 inside the third, right of their short texts.
//
// The banded table's rows, top to bottom, must take their fill from the
// winning conditional format: header row over first column, total row over
// first column, first column over the row bands, and the bands counted from
// the first body row. The rules-only table must draw its header's thick navy
// rule across the full width and right-align its last column inside the cell
// margin (108 twips = 5.4pt from the cell edge at x 432).
func TestDOCXTableStyleColours(t *testing.T) {
	t.Parallel()
	var fixture gendocx.CoreFixture
	for _, f := range gendocx.Core {
		if f.Name == "table-style" {
			fixture = f
		}
	}
	doc, err := OpenDOCXBytes(fixture.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	img, err := doc.RasterizePage(context.Background(), 0, RasterOptions{DPI: 72, BundledFonts: true})
	if err != nil {
		t.Fatal(err)
	}
	rgba := img.(*image.RGBA)

	fills := []color.RGBA{gendocx.TblHeader, gendocx.TblTotal, gendocx.TblFirstC, gendocx.TblBand1, gendocx.TblBand2}
	sequence := func(x int) []color.RGBA {
		var seq []color.RGBA
		for y := 0; y < rgba.Bounds().Dy(); y++ {
			for _, c := range fills {
				if nearRGBA(rgba.RGBAAt(x, y), c) && (len(seq) == 0 || seq[len(seq)-1] != c) {
					seq = append(seq, c)
				}
			}
		}
		return seq
	}
	check := func(name string, x int, want []color.RGBA) {
		got := sequence(x)
		if len(got) != len(want) {
			t.Errorf("%s: fills top to bottom = %v, want %v", name, got, want)
			return
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("%s: fills top to bottom = %v, want %v", name, got, want)
				return
			}
		}
	}
	h, tot, fc, b1, b2 := gendocx.TblHeader, gendocx.TblTotal, gendocx.TblFirstC, gendocx.TblBand1, gendocx.TblBand2
	// The rules table's navy header rule also crosses both columns, so it ends
	// each sequence.
	check("first column", 186, []color.RGBA{h, fc, tot, h})
	check("third column", 426, []color.RGBA{h, b1, b2, b1, tot, h})

	// The rules table's header rule: 3pt navy across the whole 360pt table.
	rule := 0
	for y := 230; y < rgba.Bounds().Dy(); y++ {
		n := 0
		for x := 72; x < 432; x++ {
			if nearRGBA(rgba.RGBAAt(x, y), gendocx.TblHeader) {
				n++
			}
		}
		if n >= 355 {
			rule++
		}
	}
	if rule < 2 {
		t.Errorf("rules table: %d full-width navy rows, want the 3pt header rule", rule)
	}

	// The right-aligned "Chapter" numbers end at the cell's right margin.
	right := -1
	for y := 230; y < rgba.Bounds().Dy(); y++ {
		for x := 380; x < 440; x++ {
			if p := rgba.RGBAAt(x, y); p.R < 100 && p.G < 100 && p.B < 100 && x > right {
				right = x
			}
		}
	}
	if right < 422 || right > 427 {
		t.Errorf("right-aligned column ink ends at x=%d, want 422..427 (cell edge 432 less its 5.4pt margin)", right)
	}
}
