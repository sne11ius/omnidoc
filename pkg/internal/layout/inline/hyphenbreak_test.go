package inline

import (
	"strings"
	"testing"
)

// runeGlyphs is mkGlyphs with source runes, which the hyphen rules read: one glyph
// per rune, advance 1, spaces carrying no runes as the shaper emits them.
func runeGlyphs(s string) []Glyph {
	var out []Glyph
	for _, r := range s {
		g := Glyph{Advance: 1, AscentPt: 8, DescentPt: 2}
		if r == ' ' {
			g.Space = true
		} else {
			g.Runes = []rune{r}
		}
		out = append(out, g)
	}
	return out
}

// lineTexts breaks s at width w and returns each line's text (a space shows as " ").
func lineTexts(s string, w float64) []string {
	var out []string
	for _, ln := range Break(runeGlyphs(s), w, w) {
		var sb strings.Builder
		for _, g := range ln.Glyphs {
			if g.Space {
				sb.WriteByte(' ')
			}
			sb.WriteString(string(g.Runes))
		}
		out = append(out, sb.String())
	}
	return out
}

// TestBreakAfterHyphen covers the UAX #14 rules for hyphens and dashes: a break is
// taken after a hyphen inside a word (keeping the hyphen on the line) and competes
// with spaces by position; never before a hyphen (LB21); not between a hyphen-minus
// and a digit (LB25); not after a word-initial hyphen (LB20.1); not after a hyphen
// following a Hebrew letter unless another one follows (LB21a); not before closing
// punctuation, a quotation mark or a no-break character; and after an en dash even
// before a digit (BA, not HY).
func TestBreakAfterHyphen(t *testing.T) {
	for _, tc := range []struct {
		in   string
		w    float64
		want []string
	}{
		{"www.baeckerei-muster.example", 20, []string{"www.baeckerei-", "muster.example"}},
		{"see www.baeckerei-muster.example", 20, []string{"see www.baeckerei-", "muster.example"}},
		{"a-b c-d", 6, []string{"a-b c-", "d"}},                // the later of space and hyphen wins
		{"aa--bb", 4, []string{"aa--", "bb"}},                  // LB21: not between the hyphens
		{"abc -5 more", 5, []string{"abc", "-5", "more"}},      // LB25 and LB20.1: "-5" is one unit
		{"year 2020-2021", 10, []string{"year", "2020-2021"}},  // LB25: HY × NU
		{"year 2020–2021", 10, []string{"year 2020–", "2021"}}, // en dash is BA: may break
		{"xx -foo", 5, []string{"xx", "-foo"}},                 // LB20.1: word-initial hyphen
		{"שלום-abcd", 6, []string{"שלום-abcd"}},                // LB21a: Hebrew + hyphen binds
		{"שלום-עולם", 6, []string{"שלום-", "עולם"}},            // … unless a Hebrew letter follows
		{"abc-) def", 4, []string{"abc-)", "def"}},             // LB13: no break before ")"
		{"abc- d", 4, []string{"abc- d"}},                      // LB12a: no break before NBSP
		{"rock-’n’-roll", 6, []string{"rock-’n’-", "roll"}},    // LB19: not before the apostrophe
		{"non‑breaking", 5, []string{"non‑breaking"}},          // U+2011 is GL, never a break
	} {
		got := lineTexts(tc.in, tc.w)
		if strings.Join(got, "|") != strings.Join(tc.want, "|") {
			t.Errorf("%q at width %v: lines %q, want %q", tc.in, tc.w, got, tc.want)
		}
	}
}

// TestHyphenBreakRespectsNoWrap: inside white-space: nowrap a hyphen is no
// opportunity, like a space.
func TestHyphenBreakRespectsNoWrap(t *testing.T) {
	g := runeGlyphs("abc-def")
	for i := range g {
		g[i].NoWrap = true
	}
	if lines := Break(g, 4, 4); len(lines) != 1 {
		t.Errorf("nowrap text broke into %d lines, want 1", len(lines))
	}
}

// TestWordPunctuationRuleWinsForDOCX pins the precedence between the two in-word
// rules: text carrying Word's measured punctuation rule (PunctBreaks, DOCX) breaks
// "x-1" after the hyphen as Word does, while other text keeps UAX #14, which holds
// a hyphen-minus to a following digit (LB25).
func TestWordPunctuationRuleWinsForDOCX(t *testing.T) {
	text := func(gs []Glyph) []string {
		var out []string
		for _, ln := range Break(gs, 5.5, 5.5) {
			var sb strings.Builder
			for _, g := range ln.Glyphs {
				sb.WriteString(string(g.Runes))
			}
			out = append(out, sb.String())
		}
		return out
	}
	if got := strings.Join(text(runeGlyphs("aaaa-1bbb")), "|"); got != "aaaa-1bbb" {
		t.Errorf("UAX #14 text: lines %q, want no break in \"-1\"", got)
	}
	gs := runeGlyphs("aaaa-1bbb")
	for i := range gs {
		gs[i].PunctBreaks = true
	}
	if got := strings.Join(text(gs), "|"); got != "aaaa-|1bbb" {
		t.Errorf("Word-rule text: lines %q, want a break after the hyphen", got)
	}
	// And the other way round: UAX #14 breaks after a figure dash (BA), Word does not.
	if got := strings.Join(text(runeGlyphs("aaa\u2012bbbb")), "|"); got != "aaa\u2012|bbbb" {
		t.Errorf("UAX #14 text: lines %q, want a break after the figure dash", got)
	}
	gs = runeGlyphs("aaa\u2012bbbb")
	for i := range gs {
		gs[i].PunctBreaks = true
	}
	if got := strings.Join(text(gs), "|"); got != "aaa\u2012bbbb" {
		t.Errorf("Word-rule text: lines %q, want no break after the figure dash", got)
	}
}
