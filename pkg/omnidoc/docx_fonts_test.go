package omnidoc

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	pkgfont "github.com/nathanstitt/omnidoc/pkg/internal/font"
	gendocx "github.com/nathanstitt/omnidoc/testdata/gen/docx"
)

// familyProvider is a caller's own provider that maps a document's family
// names to font files, the way an application substitutes its house typeface
// for the family a template names. It records every styled request.
type familyProvider struct {
	files map[string]string // "family" or "family/bold" / "family/italic" -> committed test font
	mu    sync.Mutex
	asked []string
}

func (p *familyProvider) LoadStyled(family string, bold, italic bool) ([]byte, bool) {
	key := family
	switch {
	case bold:
		key += "/bold"
	case italic:
		key += "/italic"
	}
	p.mu.Lock()
	p.asked = append(p.asked, key)
	p.mu.Unlock()
	name, ok := p.files[key]
	if !ok {
		return nil, false
	}
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "gen", "fonts", name))
	return b, err == nil
}

func (*familyProvider) LoadLocal(string) ([]byte, bool) { return nil, false }

// fontsDocx is one paragraph per (family, toggles) pair: rFonts on the run, plus
// w:b / w:i when asked for.
func fontsDocx(lines ...[3]string) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>`)
	for _, l := range lines {
		family, toggles, text := l[0], l[1], l[2]
		b.WriteString(`<w:p><w:r><w:rPr><w:rFonts w:ascii="` + family + `" w:hAnsi="` + family + `"/>`)
		if strings.Contains(toggles, "b") {
			b.WriteString(`<w:b/>`)
		}
		if strings.Contains(toggles, "i") {
			b.WriteString(`<w:i/>`)
		}
		b.WriteString(`<w:sz w:val="36"/></w:rPr><w:t xml:space="preserve">` + text + `</w:t></w:r></w:p>`)
	}
	b.WriteString(`<w:sectPr><w:pgSz w:w="8000" w:h="4000"/>` +
		`<w:pgMar w:top="400" w:bottom="400" w:left="400" w:right="400"/></w:sectPr></w:body></w:document>`)
	return gendocx.New().SetDocument(b.String()).Bytes()
}

// faceOf returns the face that drew the first glyph of text on page 0.
func faceOf(t *testing.T, doc *Document, text string) *pkgfont.Face {
	t.Helper()
	want := []rune(text)[0]
	for _, it := range doc.r.(*reflowRenderer).pages.Pages[0].Items {
		if g := it.Glyph; g.Face != nil && slices.Contains(g.Runes, want) {
			return g.Face
		}
	}
	t.Fatalf("no glyph for %q on page 0", text)
	return nil
}

// faceFamilyOf is the declared family of the face that drew text.
func faceFamilyOf(t *testing.T, doc *Document, text string) string {
	t.Helper()
	name, _ := faceOf(t, doc, text).FamilyName()
	return name
}

// isBundled reports whether face is the bundled look-alike for family.
func isBundled(t *testing.T, face *pkgfont.Face, family string) bool {
	t.Helper()
	want, ok := pkgfont.LoadStandard(family, pkgfont.Style{})
	if !ok {
		t.Fatalf("no bundled face for %q", family)
	}
	a, _ := face.ProgramBytes()
	b, _ := want.ProgramBytes()
	return bytes.Equal(a, b)
}

// A DOCX run resolves its w:rFonts family through the caller's provider, in the
// run's bold/italic face, before the bundled substitutes; a family the provider
// lacks falls back to the bundle and says so.
func TestDOCXFontProviderResolvesRunFamilies(t *testing.T) {
	p := &familyProvider{files: map[string]string{
		"House Sans":        "SourceSans3-Regular.otf", // CFF-flavoured OpenType
		"House Sans/bold":   "Roboto-Regular.ttf",
		"House Sans/italic": "DejaVuSans.ttf",
	}}
	var logs []string
	doc, err := OpenDOCXBytes(fontsDocx(
		[3]string{"House Sans", "", "Regular"},
		[3]string{"House Sans", "b", "Bold"},
		[3]string{"House Sans", "i", "Italic"},
		[3]string{"Calibri", "", "Calibri"},
	), WithSystemFontProvider(p), WithLogf(func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) }))
	if err != nil {
		t.Fatalf("OpenDOCXBytes: %v", err)
	}
	for text, want := range map[string]string{
		"Regular": "Source Sans 3",
		"Bold":    "Roboto",
		"Italic":  "DejaVu Sans",
	} {
		if got := faceFamilyOf(t, doc, text); got != want {
			t.Errorf("%q drew in %q, want the provider's %q", text, got, want)
		}
	}
	for _, key := range []string{"House Sans", "House Sans/bold", "House Sans/italic", "Calibri"} {
		if !slices.Contains(p.asked, key) {
			t.Errorf("the provider was never asked for %q; asked %q", key, p.asked)
		}
	}
	if !isBundled(t, faceOf(t, doc, "Calibri"), "Calibri") {
		t.Error("Calibri did not draw in the bundled look-alike")
	}
	if !slices.ContainsFunc(logs, func(l string) bool { return strings.Contains(l, `provider has no "Calibri"`) }) {
		t.Errorf("the fallback for Calibri was not logged: %q", logs)
	}
}

// Without options DOCX stays bundled-only: no provider is consulted and the
// family the document names resolves to the bundled look-alike, as before.
func TestDOCXWithoutFontOptionsIsBundledOnly(t *testing.T) {
	for _, opts := range [][]OpenOption{nil, {WithBundledFonts()}} {
		doc, err := OpenDOCXBytes(fontsDocx([3]string{"Calibri", "", "Regular"}), opts...)
		if err != nil {
			t.Fatalf("OpenDOCXBytes: %v", err)
		}
		if !isBundled(t, faceOf(t, doc, "Regular"), "Calibri") {
			t.Errorf("with options %d, Calibri did not draw in the bundled look-alike", len(opts))
		}
	}
}

// localOnly has LoadLocal but no LoadStyled: DOCX has no local() sources, so it
// can resolve nothing there, and the open says so rather than ignoring it.
type localOnly struct{}

func (localOnly) LoadLocal(string) ([]byte, bool) { return nil, false }

func TestDOCXLogsAProviderItCannotUse(t *testing.T) {
	var logs []string
	_, err := OpenDOCXBytes(fontsDocx([3]string{"Calibri", "", "x"}),
		WithSystemFontProvider(localOnly{}), WithLogf(func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) }))
	if err != nil {
		t.Fatalf("OpenDOCXBytes: %v", err)
	}
	if !slices.ContainsFunc(logs, func(l string) bool { return strings.Contains(l, "has no LoadStyled") }) {
		t.Errorf("an unusable provider was not logged: %q", logs)
	}
}

// WithFallbackFontDir reaches DOCX per-character fallback: box-drawing
// characters the bundle lacks come from the directory's font.
func TestDOCXWithFallbackFontDir(t *testing.T) {
	src := fontsDocx([3]string{"Calibri", "", "Box ─░▲"})
	missing := func(opts ...OpenOption) int {
		var n int
		opts = append(opts, WithLogf(func(f string, a ...any) {
			if strings.Contains(fmt.Sprintf(f, a...), "no glyph for") {
				n++
			}
		}))
		if _, err := OpenDOCXBytes(src, opts...); err != nil {
			t.Fatalf("OpenDOCXBytes: %v", err)
		}
		return n
	}
	if missing() == 0 {
		t.Fatal("precondition: the bundle already covers ─░▲, pick other characters")
	}
	dir := t.TempDir()
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "gen", "fonts", "DejaVuSans.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "Extra.ttf"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	if n := missing(WithFallbackFontDir(dir)); n != 0 {
		t.Errorf("%d characters still missing with the fonts directory", n)
	}
}

// TestDOCXFontProviderGolden is the visual entry: each line names a family the
// caller's provider maps to a committed font (TrueType, CFF OpenType), one line
// asks for bold and italic of a mapped family, and the last names a family the
// provider lacks, which draws in the bundled look-alike. Regenerate with
// -update and eyeball docx-font-provider.png.
func TestDOCXFontProviderGolden(t *testing.T) {
	t.Parallel()
	p := &familyProvider{files: map[string]string{
		"House Sans":        "SourceSans3-Regular.otf",
		"House Sans/bold":   "Roboto-Regular.ttf",
		"House Mono":        "Inconsolata-Regular.ttf",
		"House Sans/italic": "DejaVuSans.ttf",
	}}
	doc, err := OpenDOCXBytes(fontsDocx(
		[3]string{"House Sans", "", "House Sans: Source Sans 3 (CFF)"},
		[3]string{"House Sans", "b", "House Sans bold: Roboto"},
		[3]string{"House Sans", "i", "House Sans italic: DejaVu Sans"},
		[3]string{"House Mono", "", "House Mono: Inconsolata"},
		[3]string{"Calibri", "", "Calibri: bundled look-alike"},
	), WithSystemFontProvider(p))
	if err != nil {
		t.Fatalf("OpenDOCXBytes: %v", err)
	}
	img, err := doc.RasterizePage(context.Background(), 0, RasterOptions{DPI: goldenDPI, BundledFonts: true})
	if err != nil {
		t.Fatalf("RasterizePage: %v", err)
	}
	got, ok := img.(*image.RGBA)
	if !ok {
		t.Fatalf("rasterized image is %T, want *image.RGBA", img)
	}
	path := filepath.Join("testdata", "golden", "docx-font-provider.png")
	if *update {
		writePNG(t, path, got)
		t.Logf("updated %s", path)
		return
	}
	want := readPNG(t, path)
	if want == nil {
		t.Fatalf("missing golden %s; run: go test ./pkg/omnidoc -run TestDOCXFontProviderGolden -update", path)
	}
	if diff, n := compareImages(want, got); diff {
		t.Errorf("render differs from golden %s: %d pixels beyond tolerance", path, n)
	}
}
