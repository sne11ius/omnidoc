package inline

import (
	"image/color"
	"testing"

	layoutfont "github.com/nathanstitt/omnidoc/pkg/internal/layout/font"
)

func TestShapeHardBreakRun(t *testing.T) {
	faces := layoutfont.NewFaceCache()
	glyphs := Shape(faces, []Run{{Break: true}}, nil)
	if len(glyphs) != 1 {
		t.Fatalf("glyphs = %d, want 1", len(glyphs))
	}
	if !glyphs[0].Break {
		t.Errorf("expected a hard-break glyph (Break==true)")
	}
}

// A run naming a family the host does not have still SHAPES, using the face cache's
// bundled terminal fallback. It used to yield no glyphs at all, which rendered a page
// whose every font-family was unavailable as an empty box — a font failure that read
// as a layout failure. The substitution is logged by the face cache (see
// pkg/layout/font.TestResolveTerminalFallbackLogsOnce), not here.
func TestShapeMissingFamilyFallsBackToBundled(t *testing.T) {
	faces := layoutfont.NewFaceCache()
	glyphs := Shape(faces, []Run{{
		Text:   "hello",
		Family: "NoSuchFontXYZ",
		SizePt: 12,
		Color:  color.RGBA{A: 0xff},
	}}, nil)
	if len(glyphs) != len("hello") {
		t.Fatalf("glyphs = %d, want %d (missing family falls back to the bundled face)", len(glyphs), len("hello"))
	}
	// The glyphs must be drawable, not just present: real advances and real outlines.
	for i, g := range glyphs {
		if g.Advance <= 0 {
			t.Errorf("glyph %d has advance %v; want > 0", i, g.Advance)
		}
		if g.Outline == nil {
			t.Errorf("glyph %d has no outline; the fallback face produced no ink", i)
		}
	}
}

func TestShapeZeroAlphaColorBecomesOpaque(t *testing.T) {
	faces := layoutfont.NewFaceCache()
	glyphs := Shape(faces, []Run{{
		Text:   "A",
		Family: "Arial",
		SizePt: 12,
		Color:  color.RGBA{R: 10, G: 20, B: 30, A: 0}, // zero alpha => treated as opaque
	}}, nil)
	if len(glyphs) == 0 {
		t.Fatal("expected at least one glyph for 'A'")
	}
	if glyphs[0].Color.A != 0xff {
		t.Errorf("Color.A = %d, want 0xff (zero-alpha fixup)", glyphs[0].Color.A)
	}
}

func TestShapeSpaceRune(t *testing.T) {
	faces := layoutfont.NewFaceCache()
	glyphs := Shape(faces, []Run{{
		Text:   " ",
		Family: "Arial",
		SizePt: 12,
		Color:  color.RGBA{A: 0xff},
	}}, nil)
	if len(glyphs) != 1 {
		t.Fatalf("glyphs = %d, want 1 (one space)", len(glyphs))
	}
	if !glyphs[0].Space {
		t.Errorf("expected Space==true for a space rune")
	}
	if glyphs[0].Outline != nil {
		t.Errorf("expected a space to carry no outline")
	}
}

func TestShapeAtomicRun(t *testing.T) {
	faces := layoutfont.NewFaceCache()
	atom := &AtomicItem{WidthPt: 42, HeightPt: 10, BaselinePt: 8}
	glyphs := Shape(faces, []Run{{Atomic: atom}}, nil)
	if len(glyphs) != 1 {
		t.Fatalf("glyphs = %d, want 1 (one atomic box)", len(glyphs))
	}
	if glyphs[0].Atomic == nil {
		t.Fatalf("expected the glyph to carry its AtomicItem")
	}
	if glyphs[0].Advance != atom.WidthPt {
		t.Errorf("Advance = %v, want %v (atomic width)", glyphs[0].Advance, atom.WidthPt)
	}
}

// TestSoftHyphen: U+00AD is invisible and zero-width inside a line, and a line may
// break at it, which shows it as a hyphen on that line only.
func TestSoftHyphen(t *testing.T) {
	glyphs := Shape(layoutfont.NewFaceCache(), []Run{{Text: "ab\u00adcd", Family: "Arial", SizePt: 12}}, nil)
	plain := Shape(layoutfont.NewFaceCache(), []Run{{Text: "abcd", Family: "Arial", SizePt: 12}}, nil)
	if w, want := VisibleWidth(glyphs), VisibleWidth(plain); w != want {
		t.Fatalf("width with soft hyphen = %v, want %v", w, want)
	}
	if ln := Break(glyphs, 100, 100); len(ln) != 1 || ln[0].Glyphs[2].Outline != nil {
		t.Fatalf("a fitting line must keep the soft hyphen hidden: %d lines", len(ln))
	}
	lines := Break(glyphs, VisibleWidth(plain)*0.75, VisibleWidth(plain)*0.75)
	if len(lines) != 2 {
		t.Fatalf("want a break at the soft hyphen, got %d lines", len(lines))
	}
	end := lines[0].Glyphs[len(lines[0].Glyphs)-1]
	if end.Outline == nil || end.Advance <= 0 || string(end.Runes) != "-" {
		t.Errorf("line 1 must end in a visible hyphen, got %+v", end.Runes)
	}
	if glyphs[2].Outline != nil || glyphs[2].Advance != 0 {
		t.Error("breaking must not change the shaped glyphs")
	}
	line, _ := BreakNext(glyphs, VisibleWidth(plain)*0.75)
	if string(line[len(line)-1].Runes) != "-" || glyphs[2].Outline != nil {
		t.Error("BreakNext must show the hyphen on a copy")
	}
}
