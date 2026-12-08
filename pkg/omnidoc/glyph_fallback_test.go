package omnidoc

import (
	"context"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	gendocx "github.com/nathanstitt/omnidoc/testdata/gen/docx"
)

// gold is the status colour the squares are drawn in; sizePt the run size.
var gold = color.RGBA{0xF5, 0xB4, 0x00, 0xff}

const squareSizePt = 40

// squaresDocx is one 40pt paragraph: squares (gold) in family, then plain text.
func squaresDocx(family, squares string) []byte {
	rPr := `<w:rFonts w:ascii="` + family + `" w:hAnsi="` + family + `"/><w:sz w:val="80"/>`
	doc := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p>` +
		`<w:r><w:rPr>` + rPr + `<w:color w:val="F5B400"/></w:rPr><w:t xml:space="preserve">` + squares + ` </w:t></w:r>` +
		`<w:r><w:rPr>` + rPr + `</w:rPr><w:t>ok</w:t></w:r></w:p>` +
		`<w:sectPr><w:pgSz w:w="6000" w:h="2000"/><w:pgMar w:top="400" w:bottom="400" w:left="400" w:right="400"/></w:sectPr>` +
		`</w:body></w:document>`
	return gendocx.New().SetDocument(doc).Bytes()
}

// dejaVuDir is a fallback-font directory holding the test DejaVu Sans, which
// draws ■ and □ (no bundled face does).
func dejaVuDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "gen", "fonts", "DejaVuSans.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "DejaVuSans.ttf"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// goldHeight is the height in pixels (72 DPI, so points) of the gold ink on
// page 0.
func goldHeight(t *testing.T, doc *Document) int {
	t.Helper()
	img, err := doc.RasterizePage(context.Background(), 0, RasterOptions{DPI: 72, BundledFonts: true})
	if err != nil {
		t.Fatal(err)
	}
	rgba := img.(*image.RGBA)
	top, bottom := -1, -1
	b := rgba.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if c := rgba.RGBAAt(x, y); absU8(c.R, gold.R) <= 8 && absU8(c.G, gold.G) <= 8 && absU8(c.B, gold.B) <= 8 {
				if top < 0 {
					top = y
				}
				bottom = y
			}
		}
	}
	if top < 0 {
		t.Fatal("no gold ink: the squares lost their run colour or did not draw")
	}
	return bottom - top + 1
}

// A ■ the run's face lacks must come from a face that has it, at that font's
// own size, before the bullet-sized synthetic shape: per-character fallback
// first, the synthesized marker only as the last resort.
func TestDOCXSquareFallsBackToRealGlyph(t *testing.T) {
	t.Parallel()
	dir := dejaVuDir(t)
	// The bundled look-alike for Calibri has neither ■ nor □.
	both, err := OpenDOCXBytes(squaresDocx("Calibri", "■□"), WithFallbackFontDir(dir))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []string{"■", "□"} {
		if fam := faceFamilyOf(t, both, r); fam != "DejaVu Sans" {
			t.Errorf("%s drawn by %q, want DejaVu Sans from the fallback directory", r, fam)
		}
	}
	doc, err := OpenDOCXBytes(squaresDocx("Calibri", "■"), WithFallbackFontDir(dir))
	if err != nil {
		t.Fatal(err)
	}
	if h := goldHeight(t, doc); h < squareSizePt/2 {
		t.Errorf("■ is %dpx tall at %dpt, want DejaVu's glyph (over half an em), in gold", h, squareSizePt)
	}

	// With no face that has it, ■ still draws: the synthetic bullet square,
	// 0.315 em on a side (12.6px at 40pt). Fully gold rows at 72 DPI come to
	// 11 to 13 depending on where the baseline falls, hence the range.
	bare, err := OpenDOCXBytes(squaresDocx("Calibri", "■"))
	if err != nil {
		t.Fatal(err)
	}
	if h := goldHeight(t, bare); h > squareSizePt*35/100 || h < squareSizePt*25/100 {
		t.Errorf("last-resort ■ is %dpx tall, want the 0.315em synthetic square (~%dpx)", h, squareSizePt*315/1000)
	}
}

// A caller's provider face that has ■ draws it directly (the report case: the
// house face mapped for the template's family).
func TestDOCXSquareFromProviderFace(t *testing.T) {
	t.Parallel()
	p := &familyProvider{files: map[string]string{"Segoe UI": "SourceSans3-Regular.otf"}}
	doc, err := OpenDOCXBytes(squaresDocx("Segoe UI", "■"), WithSystemFontProvider(p))
	if err != nil {
		t.Fatal(err)
	}
	if fam := faceFamilyOf(t, doc, "■"); fam != "Source Sans 3" {
		t.Errorf("■ drawn by %q, want the provider's Source Sans 3", fam)
	}
	// Source Sans 3 draws ■ at 0.42 em, above the 0.35 em synthetic square.
	if h := goldHeight(t, doc); h < squareSizePt*4/10 {
		t.Errorf("■ is %dpx tall at %dpt, want the face's own glyph in gold", h, squareSizePt)
	}
}

// HTML shares the shaper, so the same text falls back the same way there.
func TestHTMLSquareFallsBackToRealGlyph(t *testing.T) {
	t.Parallel()
	src := `<p style="font: 40pt Helvetica; margin: 4pt"><span style="color:#F5B400">■</span> ok</p>`
	doc, err := OpenHTMLBytes([]byte(src), WithBundledFonts(), WithFallbackFontDir(dejaVuDir(t)))
	if err != nil {
		t.Fatal(err)
	}
	if h := goldHeight(t, doc); h < squareSizePt/2 {
		t.Errorf("HTML ■ is %dpx tall at %dpt, want the fallback font's real glyph", h, squareSizePt)
	}
}

// TestDOCXGlyphFallbackGolden is the visual entry: gold ■ and □ in a family
// whose bundled look-alike lacks both, drawn by the fallback directory's
// DejaVu Sans at its own size. Regenerate with -update and eyeball
// docx-glyph-fallback.png.
func TestDOCXGlyphFallbackGolden(t *testing.T) {
	t.Parallel()
	doc, err := OpenDOCXBytes(squaresDocx("Calibri", "■□▪"), WithFallbackFontDir(dejaVuDir(t)))
	if err != nil {
		t.Fatal(err)
	}
	img, err := doc.RasterizePage(context.Background(), 0, RasterOptions{DPI: goldenDPI, BundledFonts: true})
	if err != nil {
		t.Fatal(err)
	}
	got := img.(*image.RGBA)
	path := filepath.Join("testdata", "golden", "docx-glyph-fallback.png")
	if *update {
		writePNG(t, path, got)
		return
	}
	want := readPNG(t, path)
	if want == nil {
		t.Fatalf("missing golden %s; run: go test ./pkg/omnidoc -run TestDOCXGlyphFallbackGolden -update", path)
	}
	if diff, n := compareImages(want, got); diff {
		t.Errorf("render differs from golden %s: %d pixels beyond tolerance", path, n)
	}
}
