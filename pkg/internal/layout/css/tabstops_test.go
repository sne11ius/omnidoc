package css

import (
	"context"
	"math"
	"strings"
	"testing"

	gcss "github.com/nathanstitt/omnidoc/pkg/internal/css"
	"github.com/nathanstitt/omnidoc/pkg/internal/layout/cssbox"
	"github.com/nathanstitt/omnidoc/pkg/internal/layout/inline"
)

// tabPara lays out one paragraph, 400pt wide, whose text splits at '\t' into
// ordinary text and preserved tabs (the shape the DOCX lowering produces), with
// ts as its tab stops. It returns the laid-out lines.
func tabPara(t *testing.T, text string, ts *gcss.TabStops, align string) []LineFragment {
	t.Helper()
	st := gcss.InitialStyle()
	st.FontFamily, st.FontSizePt, st.TextAlign = "sans-serif", 10, align
	st.TabStops = ts
	para := &cssbox.Box{Kind: cssbox.BoxBlock, Display: cssbox.DisplayBlock, Formatting: cssbox.InlineFC, Style: st}
	for i, part := range strings.Split(text, "\t") {
		if i > 0 {
			ts := st
			ts.WhiteSpace = "pre-wrap"
			para.Children = append(para.Children, &cssbox.Box{Kind: cssbox.BoxText, Display: cssbox.DisplayInline, Style: ts, Text: "\t"})
		}
		if part != "" {
			para.Children = append(para.Children, &cssbox.Box{Kind: cssbox.BoxText, Display: cssbox.DisplayInline, Style: st, Text: part})
		}
	}
	root := &cssbox.Box{Kind: cssbox.BoxBlock, Display: cssbox.DisplayBlock, Formatting: cssbox.BlockFC, Style: gcss.InitialStyle(), Children: []*cssbox.Box{para}}
	frag := New(nil, nil, nil).layoutTree(context.Background(), root, 400)
	return frag.Children[0].Lines
}

// glyphAt returns the line index and fragment of the nth occurrence of r.
func glyphAt(t *testing.T, lines []LineFragment, r rune, nth int) (int, GlyphFragment) {
	t.Helper()
	for li, l := range lines {
		for _, g := range l.Glyphs {
			if len(g.Runes) == 1 && g.Runes[0] == r {
				if nth == 0 {
					return li, g
				}
				nth--
			}
		}
	}
	t.Fatalf("glyph %q not laid out", r)
	return 0, GlyphFragment{}
}

func near(a, b float64) bool { return math.Abs(a-b) < 0.01 }

// TestTabStopAlignments pins where text after a tab lands for each stop kind.
func TestTabStopAlignments(t *testing.T) {
	stops := func(s ...gcss.TabStop) *gcss.TabStops { return &gcss.TabStops{Stops: s, Interval: 36} }

	_, b := glyphAt(t, tabPara(t, "a\tB", stops(gcss.TabStop{Pos: 100, Align: "left"}), "left"), 'B', 0)
	if !near(b.X, 100) {
		t.Errorf("left stop: B at %.2f, want 100", b.X)
	}

	_, z := glyphAt(t, tabPara(t, "a\tWXYZ", stops(gcss.TabStop{Pos: 300, Align: "right"}), "left"), 'Z', 0)
	if !near(z.X+z.AdvancePt, 300) {
		t.Errorf("right stop: text ends at %.2f, want 300", z.X+z.AdvancePt)
	}

	lines := tabPara(t, "a\tWXYZ", stops(gcss.TabStop{Pos: 200, Align: "center"}), "left")
	_, w := glyphAt(t, lines, 'W', 0)
	_, z = glyphAt(t, lines, 'Z', 0)
	if mid := (w.X + z.X + z.AdvancePt) / 2; !near(mid, 200) {
		t.Errorf("center stop: text centered on %.2f, want 200", mid)
	}

	_, dot := glyphAt(t, tabPara(t, "a\t1234.50", stops(gcss.TabStop{Pos: 200, Align: "decimal"}), "left"), '.', 0)
	if !near(dot.X, 200) {
		t.Errorf("decimal stop: '.' at %.2f, want 200", dot.X)
	}
	_, comma := glyphAt(t, tabPara(t, "a\t12,50", stops(gcss.TabStop{Pos: 200, Align: "decimal"}), "left"), ',', 0)
	if !near(comma.X, 200) {
		t.Errorf("decimal stop without '.': ',' at %.2f, want 200", comma.X)
	}
}

// TestTabStopDefaults pins the default stops: every Interval from Origin, used
// only right of the last custom stop, and a tab never staying on a stop the pen
// already sits on.
func TestTabStopDefaults(t *testing.T) {
	ts := &gcss.TabStops{Interval: 36, Origin: -20}
	_, b := glyphAt(t, tabPara(t, "a\tB\tC", ts, "left"), 'B', 0)
	if !near(b.X, 16) {
		t.Errorf("first default stop: B at %.2f, want 16 (-20 + 36)", b.X)
	}
	_, c := glyphAt(t, tabPara(t, "a\tB\tC", ts, "left"), 'C', 0)
	if !near(c.X, 52) {
		t.Errorf("second default stop: C at %.2f, want 52", c.X)
	}
	ts = &gcss.TabStops{Interval: 36, Stops: []gcss.TabStop{{Pos: 50, Align: "left"}}}
	_, c = glyphAt(t, tabPara(t, "a\tB\tC", ts, "left"), 'C', 0)
	if !near(c.X, 72) {
		t.Errorf("default stop after a custom one: C at %.2f, want 72", c.X)
	}
	_, b = glyphAt(t, tabPara(t, "\t\tB", &gcss.TabStops{Interval: 36}, "left"), 'B', 0)
	if !near(b.X, 72) {
		t.Errorf("two tabs from the margin: B at %.2f, want 72", b.X)
	}
}

// TestTabStopsPerLine pins that a tab on a wrapped line is placed from that
// line's start, not from where shaping put it in the paragraph.
func TestTabStopsPerLine(t *testing.T) {
	long := strings.Repeat("word ", 20) // 16 words fill a 400pt line at 10pt; 4 wrap
	lines := tabPara(t, long+"x\tB", &gcss.TabStops{Interval: 1000, Stops: []gcss.TabStop{{Pos: 300, Align: "left"}}}, "left")
	li, b := glyphAt(t, lines, 'B', 0)
	if li == 0 || !near(b.X, 300) {
		t.Errorf("B on line %d at %.2f, want a wrapped line at 300", li, b.X)
	}
}

// TestTabStopLeaderAndJustify pins the dot leader, which fills the gap and ends
// where the text after the tab starts, and that justification stretches only the
// spaces after a line's last tab.
func TestTabStopLeaderAndJustify(t *testing.T) {
	ts := &gcss.TabStops{Interval: 36, Stops: []gcss.TabStop{{Pos: 390, Align: "right", Leader: '.'}}}
	lines := tabPara(t, "Chapter one\t7", ts, "left")
	dots := 0
	var lastDot GlyphFragment
	for _, g := range lines[0].Glyphs {
		if len(g.Runes) == 1 && g.Runes[0] == '.' {
			dots, lastDot = dots+1, g
		}
	}
	_, seven := glyphAt(t, lines, '7', 0)
	if dots < 20 || !near(lastDot.X+lastDot.AdvancePt, seven.X) || !near(seven.X+seven.AdvancePt, 390) {
		t.Errorf("leader: %d dots ending at %.2f, 7 at %.2f..%.2f; want a full row ending at the 7, which ends at 390",
			dots, lastDot.X+lastDot.AdvancePt, seven.X, seven.X+seven.AdvancePt)
	}

	// Two justified lines: the first line's words before the tab keep natural
	// spacing; the words after it stretch to the right edge.
	text := "a b\t" + strings.Repeat("word ", 40)
	plain := tabPara(t, text, &gcss.TabStops{Interval: 36, Stops: []gcss.TabStop{{Pos: 100, Align: "left"}}}, "left")
	just := tabPara(t, text, &gcss.TabStops{Interval: 36, Stops: []gcss.TabStop{{Pos: 100, Align: "left"}}}, "justify")
	_, bPlain := glyphAt(t, plain, 'b', 0)
	_, bJust := glyphAt(t, just, 'b', 0)
	if !near(bPlain.X, bJust.X) {
		t.Errorf("justify moved text before the tab: b at %.2f, unjustified %.2f", bJust.X, bPlain.X)
	}
	last := just[0].Glyphs[len(just[0].Glyphs)-1]
	if !near(last.X+last.AdvancePt, 400) {
		t.Errorf("justified line ends at %.2f, want 400", last.X+last.AdvancePt)
	}
}

// TestRightTabAtLineEdge pins that text right-aligned on a stop at the very end of
// the line stays on that line. The advances here (24 x 5.56pt, the width of a
// 10pt digit) sum to slightly more than their exact value in floating point, which
// pushed the page number of a footer onto a line of its own.
func TestRightTabAtLineEdge(t *testing.T) {
	var gs []inline.Glyph
	for i := 0; i < 24; i++ {
		gs = append(gs, inline.Glyph{Advance: 5.56})
	}
	gs = append(gs, inline.Glyph{Tab: true, Space: true}, inline.Glyph{Advance: 0.3}, inline.Glyph{Advance: 0.7})
	const w = 425.2
	resolveTabs(gs, &gcss.TabStops{Interval: 36, Stops: []gcss.TabStop{{Pos: w, Align: "right"}}}, 0, w)
	if line, rest := inline.BreakNextWrap(gs, w, true); len(rest) != 0 {
		t.Errorf("the text after the tab wrapped: %d glyphs on the line, %d after", len(line), len(rest))
	}
}
