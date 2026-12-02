package omnidoc

import (
	"context"
	"image"
	"image/color"
	"testing"

	gendocx "github.com/nathanstitt/omnidoc/testdata/gen/docx"
)

// TestDOCXParagraphFramesColours samples the paragraph-frames fixture for the
// exact colours its borders and shading must paint, and checks that grouped
// paragraphs paint as ONE box: a single unbroken bar and a fill with no white
// gap between the paragraphs (while shading alone does leave that gap). The golden pins the picture; this pins what the
// picture must contain, so a wrong colour cannot be blessed by -update.
//
// Geometry (72 DPI, 1px = 1pt, left margin 72pt): the Note bar is 3.5pt wide at
// indent 8.5 − space 8 − width 3.5 = −3pt, so it covers x 69..72.5; the Draft
// bar is 3pt at 8.5 − 6 − 3 = −0.5pt, covering 71.5..74.5. Every box reaches
// the right content edge at x 540, so x 535 lies in the fill of each one.
func TestDOCXParagraphFramesColours(t *testing.T) {
	t.Parallel()
	var fixture gendocx.CoreFixture
	for _, f := range gendocx.Core {
		if f.Name == "paragraph-frames" {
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
	var (
		navy     = color.RGBA{0x14, 0x34, 0x66, 0xff}
		gold     = color.RGBA{0xF5, 0xB4, 0x00, 0xff}
		pale     = color.RGBA{0xEA, 0xEF, 0xF5, 0xff}
		yellow   = color.RGBA{0xFF, 0xF6, 0xD6, 0xff}
		green    = color.RGBA{0xE2, 0xEF, 0xD9, 0xff}
		pct25Red = color.RGBA{0xEF, 0xBF, 0xBF, 0xff} // 25% of C00000 over white
	)

	navyRuns := columnRuns(rgba, 71, navy)
	if len(navyRuns) != 1 || navyRuns[0][1]-navyRuns[0][0] < 50 {
		t.Fatalf("navy bar runs at x=71: %v, want one unbroken bar over three paragraphs", navyRuns)
	}
	for y := navyRuns[0][0]; y < navyRuns[0][1]; y++ {
		if c := rgba.RGBAAt(535, y); !nearRGBA(c, pale) {
			t.Fatalf("Note box fill at (535,%d) = %v, want %v: the gap between grouped paragraphs is not filled", y, c, pale)
		}
	}
	goldRuns := columnRuns(rgba, 71, gold)
	if len(goldRuns) != 1 || goldRuns[0][1]-goldRuns[0][0] < 30 {
		t.Fatalf("gold bar runs at x=71: %v, want one unbroken NoteRequired bar across its between border", goldRuns)
	}
	// The Draft bar sits 2.5pt further right, the only gold at x=73.
	if runs := columnRuns(rgba, 73, gold); len(runs) != 1 || !anyNear(rgba, 535, runs[0], yellow) {
		t.Errorf("draft notice: gold runs at x=73 %v, want one beside the %v fill", runs, yellow)
	}
	// Shading alone does not group: two fills with a white gap between.
	if runs := columnRuns(rgba, 535, green); len(runs) != 2 || runs[1][0]-runs[0][1] < 5 {
		t.Errorf("shading-only pair: green runs at x=535 %v, want two separated by the 6pt spacing", runs)
	}
	if runs := columnRuns(rgba, 535, pct25Red); len(runs) != 1 {
		t.Errorf("pct25 pattern: runs of %v at x=535 = %v, want one", pct25Red, runs)
	}
}

// columnRuns returns the [start,end) row ranges where column x is near want.
func columnRuns(img *image.RGBA, x int, want color.RGBA) [][2]int {
	var runs [][2]int
	start := -1
	b := img.Bounds()
	for y := b.Min.Y; y <= b.Max.Y; y++ {
		in := y < b.Max.Y && nearRGBA(img.RGBAAt(x, y), want)
		switch {
		case in && start < 0:
			start = y
		case !in && start >= 0:
			runs = append(runs, [2]int{start, y})
			start = -1
		}
	}
	return runs
}

func anyNear(img *image.RGBA, x int, rows [2]int, want color.RGBA) bool {
	for y := rows[0]; y < rows[1]; y++ {
		if nearRGBA(img.RGBAAt(x, y), want) {
			return true
		}
	}
	return false
}

func nearRGBA(a, b color.RGBA) bool {
	const tol = 6
	return absU8(a.R, b.R) <= tol && absU8(a.G, b.G) <= tol && absU8(a.B, b.B) <= tol
}
