package style

import (
	"image/color"
	"testing"
	"time"

	"github.com/nathanstitt/omnidoc/pkg/docx"
)

func TestDirectOverridesDocDefault(t *testing.T) {
	d := &docx.Document{
		Styles: &docx.Styles{
			DocDefaultRun: docx.RunProps{SizeHalfPts: 20, HasSize: true},
			ByID:          map[string]*docx.Style{},
		},
	}
	r := NewResolver(d, nil)

	// No direct size -> inherits docDefault 20 half-points = 10pt.
	if got := r.EffectiveRun(docx.ParagraphProps{}, docx.RunProps{}).SizePt; got != 10 {
		t.Errorf("inherited size = %vpt, want 10", got)
	}
	// Direct size wins.
	run := docx.RunProps{SizeHalfPts: 28, HasSize: true}
	if got := r.EffectiveRun(docx.ParagraphProps{}, run).SizePt; got != 14 {
		t.Errorf("direct size = %vpt, want 14", got)
	}
}

func TestBasedOnInheritance(t *testing.T) {
	// Normal(size 22, family Calibri) <- Body(bold) <- Quote(italic).
	d := &docx.Document{
		Styles: &docx.Styles{
			ByID: map[string]*docx.Style{
				"Normal": {ID: "Normal", Type: "paragraph", Run: docx.RunProps{
					SizeHalfPts: 22, HasSize: true, Family: "Calibri",
				}},
				"Body": {ID: "Body", Type: "paragraph", BasedOn: "Normal", Run: docx.RunProps{
					Bold: true, HasBold: true,
				}},
				"Quote": {ID: "Quote", Type: "paragraph", BasedOn: "Body", Run: docx.RunProps{
					Italic: true, HasItalic: true,
				}},
			},
		},
	}
	r := NewResolver(d, nil)

	eff := r.EffectiveRun(docx.ParagraphProps{StyleID: "Quote"}, docx.RunProps{})
	if !eff.Bold {
		t.Error("Quote should inherit bold from Body")
	}
	if !eff.Italic {
		t.Error("Quote should be italic")
	}
	if eff.SizePt != 11 {
		t.Errorf("Quote size = %vpt, want 11 (inherited from Normal)", eff.SizePt)
	}
	if eff.Family != "Calibri" {
		t.Errorf("Quote family = %q, want Calibri (inherited)", eff.Family)
	}
}

func TestBasedOnCycleTerminates(t *testing.T) {
	// A <- B <- A : a deliberate cycle. NewResolver must not loop forever.
	d := &docx.Document{
		Styles: &docx.Styles{
			ByID: map[string]*docx.Style{
				"A": {ID: "A", Type: "paragraph", BasedOn: "B", Run: docx.RunProps{
					Bold: true, HasBold: true,
				}},
				"B": {ID: "B", Type: "paragraph", BasedOn: "A", Run: docx.RunProps{
					Italic: true, HasItalic: true,
				}},
			},
		},
	}
	done := make(chan struct{})
	var r *Resolver
	go func() {
		r = NewResolver(d, nil)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("NewResolver did not terminate on a basedOn cycle")
	}
	// Both styles' own props still resolve (the cycle is just truncated).
	eff := r.EffectiveRun(docx.ParagraphProps{StyleID: "A"}, docx.RunProps{})
	if !eff.Bold {
		t.Error("style A should still carry its own bold")
	}
}

func TestParagraphAlignmentAndIndent(t *testing.T) {
	d := &docx.Document{Styles: &docx.Styles{ByID: map[string]*docx.Style{}}}
	r := NewResolver(d, nil)
	p := docx.ParagraphProps{
		Justify: docx.JustifyCenter, HasJustify: true,
		IndentLeft: 720, HasIndentLeft: true, // 0.5in = 36pt
	}
	eff := r.EffectiveParagraph(p)
	if eff.Justify != docx.JustifyCenter {
		t.Error("want centered")
	}
	if eff.IndentLeftPt != 36 {
		t.Errorf("indent = %vpt, want 36", eff.IndentLeftPt)
	}
}

func TestDefaultsWhenNoStyles(t *testing.T) {
	d := &docx.Document{} // no Styles part
	r := NewResolver(d, nil)
	eff := r.EffectiveRun(docx.ParagraphProps{}, docx.RunProps{})
	if eff.SizePt != 11 || eff.Family != "Calibri" {
		t.Errorf("defaults = %vpt %q, want 11pt Calibri", eff.SizePt, eff.Family)
	}
	if eff.Color != (color.RGBA{A: 0xff}) {
		t.Errorf("default color = %v, want opaque black", eff.Color)
	}
}

// TestTabStopsCascade pins how tab stops combine down the cascade: a style adds
// to its basedOn parent's stops, a level's stop at an inherited position replaces
// it, a "clear" removes it, and the default tab stop comes from the document.
func TestTabStopsCascade(t *testing.T) {
	ts := func(pos int, align, leader string) docx.TabStop {
		return docx.TabStop{PosTwips: docx.Twips(pos), Align: align, Leader: leader}
	}
	d := &docx.Document{
		DefaultTabStop: 708,
		Styles: &docx.Styles{ByID: map[string]*docx.Style{
			"Base": {ID: "Base", Type: "paragraph", Para: docx.ParagraphProps{TabStops: []docx.TabStop{
				ts(4536, "center", ""), ts(9072, "right", "")}}},
			"TOC": {ID: "TOC", Type: "paragraph", BasedOn: "Base", Para: docx.ParagraphProps{TabStops: []docx.TabStop{
				ts(9072, "right", "dot"), ts(2000, "left", "")}}},
		}},
	}
	r := NewResolver(d, nil)
	eff := r.EffectiveParagraph(docx.ParagraphProps{StyleID: "TOC", TabStops: []docx.TabStop{
		ts(4536, "clear", ""), ts(3000, "decimal", "")}})
	want := []docx.TabStop{ts(2000, "left", ""), ts(3000, "decimal", ""), ts(9072, "right", "dot")}
	if len(eff.TabStops) != len(want) {
		t.Fatalf("stops = %+v, want %+v", eff.TabStops, want)
	}
	for i := range want {
		if eff.TabStops[i] != want[i] {
			t.Errorf("stop %d = %+v, want %+v", i, eff.TabStops[i], want[i])
		}
	}
	if eff.DefaultTabPt != 35.4 {
		t.Errorf("default tab = %vpt, want 35.4", eff.DefaultTabPt)
	}
	if got := NewResolver(&docx.Document{}, nil).EffectiveParagraph(docx.ParagraphProps{}).DefaultTabPt; got != 36 {
		t.Errorf("unset default tab = %vpt, want Word's 36", got)
	}
}

// TestParagraphBordersCascadePerEdge pins that w:pBdr cascades edge by edge
// down docDefaults → basedOn → direct, that an explicit nil edge removes an
// inherited one, and that w:shd cascades as a whole, including an explicit
// clear/auto that removes an inherited fill.
func TestParagraphBordersCascadePerEdge(t *testing.T) {
	navy := color.RGBA{0x14, 0x34, 0x66, 0xff}
	gold := color.RGBA{0xF5, 0xB4, 0x00, 0xff}
	pale := color.RGBA{0xEA, 0xEF, 0xF5, 0xff}
	thin := docx.Border{Style: "single", SizeEighthPt: 4, SpacePt: 4, Color: pale, HasColor: true}
	d := &docx.Document{Styles: &docx.Styles{
		DocDefaultPara: docx.ParagraphProps{Borders: &docx.BoxBorders{Bottom: thin}},
		ByID: map[string]*docx.Style{
			"Note": {ID: "Note", Type: "paragraph", Para: docx.ParagraphProps{
				Borders: &docx.BoxBorders{Top: thin, Left: docx.Border{Style: "single", SizeEighthPt: 28, SpacePt: 8, Color: navy, HasColor: true}},
				Shading: &docx.Shading{Fill: pale, HasFill: true},
			}},
			// Only the bar colour changes: the other edges and the fill inherit.
			"NoteRequired": {ID: "NoteRequired", Type: "paragraph", BasedOn: "Note", Para: docx.ParagraphProps{
				Borders: &docx.BoxBorders{Left: docx.Border{Style: "single", SizeEighthPt: 28, SpacePt: 8, Color: gold, HasColor: true}},
			}},
		},
	}}
	r := NewResolver(d, nil)

	eff := r.EffectiveParagraph(docx.ParagraphProps{StyleID: "NoteRequired"})
	if eff.Borders.Left.Color != gold || eff.Borders.Top != thin || eff.Borders.Bottom != thin {
		t.Errorf("borders = %+v, want gold left from NoteRequired, top from Note, bottom from docDefaults", eff.Borders)
	}
	if !eff.HasShading || eff.Shading != pale {
		t.Errorf("shading = %v %v, want inherited %v", eff.Shading, eff.HasShading, pale)
	}

	// Direct formatting removes the inherited top edge and the fill.
	eff = r.EffectiveParagraph(docx.ParagraphProps{
		StyleID: "NoteRequired",
		Borders: &docx.BoxBorders{Top: docx.Border{None: true}},
		Shading: &docx.Shading{},
	})
	if !eff.Borders.Top.None || eff.Borders.Left.Color != gold {
		t.Errorf("direct nil top: borders = %+v, want top none and gold left kept", eff.Borders)
	}
	if eff.HasShading {
		t.Errorf("direct clear/auto shading still paints %v", eff.Shading)
	}

	// The style table itself is not mutated by the per-edge merge.
	if d.Styles.ByID["Note"].Para.Borders.Bottom != (docx.Border{}) {
		t.Errorf("merge mutated the Note style: %+v", d.Styles.ByID["Note"].Para.Borders)
	}
}

// TestCharacterStyleCascade pins w:rStyle's place in the run cascade: over the
// paragraph style, under direct formatting, and down its own basedOn chain.
func TestCharacterStyleCascade(t *testing.T) {
	d := &docx.Document{Styles: &docx.Styles{ByID: map[string]*docx.Style{
		"Body": {ID: "Body", Type: "paragraph", Run: docx.RunProps{SizeHalfPts: 20, HasSize: true, Bold: true, HasBold: true}},
		"Link": {ID: "Link", Type: "character", Run: docx.RunProps{Underline: true, HasUnderline: true, Bold: false, HasBold: true}},
		"Emph": {ID: "Emph", Type: "character", BasedOn: "Link", Run: docx.RunProps{Italic: true, HasItalic: true}},
	}}}
	r := NewResolver(d, nil)
	para := docx.ParagraphProps{StyleID: "Body"}
	got := r.EffectiveRun(para, docx.RunProps{StyleID: "Emph"})
	if !got.Underline || !got.Italic || got.Bold || got.SizePt != 10 || got.StyleID != "Emph" {
		t.Errorf("Emph run = %+v, want underline (basedOn Link) + italic, bold off over the paragraph style, 10pt kept", got)
	}
	if got := r.EffectiveRun(para, docx.RunProps{StyleID: "Link", Underline: false, HasUnderline: true}); got.Underline {
		t.Error("direct w:u=none lost to the character style")
	}
}

// TestPaginationCascade pins the pagination controls' cascade: keepNext from a
// style, turned off directly, and widow control on unless the cascade sets it
// off (Word's default).
func TestPaginationCascade(t *testing.T) {
	d := &docx.Document{Styles: &docx.Styles{
		DocDefaultPara: docx.ParagraphProps{WidowControl: false, HasWidowControl: true},
		ByID: map[string]*docx.Style{
			"Heading": {ID: "Heading", Type: "paragraph", Para: docx.ParagraphProps{
				KeepNext: true, HasKeepNext: true, KeepLines: true, HasKeepLines: true,
				WidowControl: true, HasWidowControl: true}},
		},
	}}
	r := NewResolver(d, nil)
	if e := r.EffectiveParagraph(docx.ParagraphProps{StyleID: "Heading"}); !e.KeepNext || !e.KeepLines || !e.WidowControl {
		t.Errorf("Heading = %+v, want keepNext, keepLines and widow control from the style", e)
	}
	if e := r.EffectiveParagraph(docx.ParagraphProps{StyleID: "Heading", HasKeepNext: true}); e.KeepNext {
		t.Error("direct keepNext val=0 lost to the style")
	}
	if e := r.EffectiveParagraph(docx.ParagraphProps{}); e.WidowControl || e.KeepNext {
		t.Errorf("plain paragraph = %+v, want widow control off (docDefaults) and no keepNext", e)
	}
	if e := NewResolver(&docx.Document{}, nil).EffectiveParagraph(docx.ParagraphProps{}); !e.WidowControl {
		t.Error("widow control is off with nothing set, want Word's default on")
	}
}
