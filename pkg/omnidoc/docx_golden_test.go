package omnidoc

import (
	"bytes"
	"context"
	"flag"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	gendocx "github.com/nathanstitt/omnidoc/testdata/gen/docx"
)

// update regenerates the committed golden PNGs instead of comparing:
// go test ./pkg/omnidoc -run TestDOCXGolden -update
var update = flag.Bool("update", false, "regenerate DOCX golden PNG fixtures")

// goldenDPI keeps goldens small and quick to eyeball in review, matching the PDF
// golden DPI.
const goldenDPI = 72

const (
	pixelTolerance       = 4
	maxDifferingFraction = 0.002 // 0.2%
)

// TestDOCXGolden lays out and rasterizes the first page of every core DOCX
// fixture end to end (parse → cascade → lower → reflow → paint → raster) and
// compares it to a committed PNG. It also checks the fixture's declared page
// count. Run with -update to regenerate the goldens and eyeball the diffs.
func TestDOCXGolden(t *testing.T) {
	t.Parallel()
	dir := filepath.Join("testdata", "golden")
	if *update {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range gendocx.Core {
		t.Run(f.Name, func(t *testing.T) {
			doc, err := OpenDOCXBytes(f.Bytes())
			if err != nil {
				t.Fatalf("OpenDOCXBytes: %v", err)
			}
			if doc.PageCount() != f.Pages {
				t.Errorf("page count = %d, want %d", doc.PageCount(), f.Pages)
			}
			img, err := doc.RasterizePage(context.Background(), 0, RasterOptions{DPI: goldenDPI, BundledFonts: true})
			if err != nil {
				t.Fatalf("RasterizePage: %v", err)
			}
			got, ok := img.(*image.RGBA)
			if !ok {
				t.Fatalf("rasterized image is %T, want *image.RGBA", img)
			}

			path := filepath.Join(dir, "docx-"+f.Name+".png")
			if *update {
				writePNG(t, path, got)
				t.Logf("updated %s", path)
				return
			}
			want := readPNG(t, path)
			if want == nil {
				t.Fatalf("missing golden %s; run: go test ./pkg/omnidoc -run TestDOCXGolden -update", path)
			}
			if diff, n := compareImages(want, got); diff {
				t.Errorf("render differs from golden %s: %d pixels beyond tolerance (max %d)",
					path, n, int(maxDifferingFraction*float64(got.Bounds().Dx()*got.Bounds().Dy())))
			}
		})
	}
}

// TestDOCXHeaderFooterDistance checks where the header-footer fixture's black
// header and footer text land: Word hangs the header from the header distance
// (w:header=720, 36pt below the page top) and stands the footer on the footer
// distance (36pt above the page bottom), rather than centering each in its
// 72pt margin band. Letter at 72 DPI is 792pt tall; the slack is the gap between
// a line box's edge and its ink (cap height above, descender room below).
func TestDOCXHeaderFooterDistance(t *testing.T) {
	t.Parallel()
	var fixture gendocx.CoreFixture
	for _, f := range gendocx.Core {
		if f.Name == "header-footer" {
			fixture = f
		}
	}
	doc, err := OpenDOCXBytes(fixture.Bytes())
	if err != nil {
		t.Fatalf("OpenDOCXBytes: %v", err)
	}
	img, err := doc.RasterizePage(context.Background(), 0, RasterOptions{DPI: goldenDPI, BundledFonts: true})
	if err != nil {
		t.Fatalf("RasterizePage: %v", err)
	}
	rgba := img.(*image.RGBA)
	inkRows := func(y0, y1 int) (top, bottom int) {
		top, bottom = -1, -1
		for y := y0; y < y1; y++ {
			for x := 0; x < rgba.Bounds().Dx(); x++ {
				if p := rgba.RGBAAt(x, y); p.R < 128 && p.G < 128 && p.B < 128 {
					if top < 0 {
						top = y
					}
					bottom = y
					break
				}
			}
		}
		return top, bottom
	}
	if top, _ := inkRows(0, 72); top < 36 || top > 44 {
		t.Errorf("header ink starts at y=%d, want 36..44 (hung from the 36pt header distance)", top)
	}
	if _, bottom := inkRows(720, 792); bottom < 748 || bottom > 756 {
		t.Errorf("footer ink ends at y=%d, want 748..756 (standing on the 36pt footer distance)", bottom)
	}
}

// TestDOCXTallHeaderFooterPushBody checks the header-footer-tall fixture by its
// three text colours: the header and footer each reach 36pt past their margins,
// and the body must start below the header's ink and end above the footer's
// instead of running underneath them.
func TestDOCXTallHeaderFooterPushBody(t *testing.T) {
	t.Parallel()
	var fixture gendocx.CoreFixture
	for _, f := range gendocx.Core {
		if f.Name == "header-footer-tall" {
			fixture = f
		}
	}
	doc, err := OpenDOCXBytes(fixture.Bytes())
	if err != nil {
		t.Fatalf("OpenDOCXBytes: %v", err)
	}
	img, err := doc.RasterizePage(context.Background(), 0, RasterOptions{DPI: goldenDPI, BundledFonts: true})
	if err != nil {
		t.Fatalf("RasterizePage: %v", err)
	}
	rgba := img.(*image.RGBA)
	extent := func(c color.RGBA) (top, bottom int) {
		top, bottom = -1, -1
		b := rgba.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			if countColour(rgba, y, y+1, c) > 0 {
				if top < 0 {
					top = y
				}
				bottom = y
			}
		}
		return top, bottom
	}
	hTop, hBottom := extent(gendocx.TallHeader)
	bTop, bBottom := extent(gendocx.TallBody)
	fTop, _ := extent(gendocx.TallFooter)
	if hTop < 0 || bTop < 0 || fTop < 0 {
		t.Fatalf("missing ink: header %d, body %d, footer %d", hTop, bTop, fTop)
	}
	if bTop <= hBottom {
		t.Errorf("body ink starts at y=%d, inside the header (ends y=%d)", bTop, hBottom)
	}
	if bBottom >= fTop {
		t.Errorf("body ink ends at y=%d, inside the footer (starts y=%d)", bBottom, fTop)
	}
}

// countColour counts the pixels in rows [y0, y1) within pixelTolerance of c.
func countColour(img *image.RGBA, y0, y1 int, c color.RGBA) int {
	n := 0
	b := img.Bounds()
	for y := max(y0, b.Min.Y); y < min(y1, b.Max.Y); y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			p := img.RGBAAt(x, y)
			if absU8(p.R, c.R) <= pixelTolerance && absU8(p.G, c.G) <= pixelTolerance && absU8(p.B, c.B) <= pixelTolerance {
				n++
			}
		}
	}
	return n
}

func compareImages(want, got *image.RGBA) (differ bool, beyond int) {
	if want.Bounds() != got.Bounds() {
		return true, -1
	}
	b := want.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			wc := want.RGBAAt(x, y)
			gc := got.RGBAAt(x, y)
			if absU8(wc.R, gc.R) > pixelTolerance ||
				absU8(wc.G, gc.G) > pixelTolerance ||
				absU8(wc.B, gc.B) > pixelTolerance ||
				absU8(wc.A, gc.A) > pixelTolerance {
				beyond++
			}
		}
	}
	total := b.Dx() * b.Dy()
	return beyond > int(maxDifferingFraction*float64(total)), beyond
}

func absU8(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

func writePNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode %s: %v", path, err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func readPNG(t *testing.T, path string) *image.RGBA {
	t.Helper()
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	rgba, ok := img.(*image.RGBA)
	if !ok {
		rgba = image.NewRGBA(img.Bounds())
		b := img.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				rgba.Set(x, y, img.At(x, y))
			}
		}
	}
	return rgba
}
