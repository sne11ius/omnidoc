package inline

import (
	"strings"
	"testing"
)

// wordCraftPairs is WordCraft's answer for every ordered pair of these 36
// characters, measured as described in punctbreak.go: row p, column n, 'A' when
// Word breaks between p and n. A change to the table must come with a new
// measurement.
const wordCraftPairs = `!"#$%&'()*+,-./:;<=>?@[\]^_` + "`" + `{|}~a1`

var wordCraftRows = []string{
	"..AAAA.A.AA......AAA.AAA.AAAA..AAA", // !
	"..................................", // "
	"..................................", // #
	"...AA.....A............A..........", // $
	"...AA.....A............A..........", // %
	"..................................", // &
	"..................................", // '
	"..................................", // (
	".......A..............A.....A.....", // )
	"..................................", // *
	"...AA.....A............A..........", // +
	"...AA..A..A...........AA....A.....", // ,
	"..AAAA.A.AA...A..AAA.AAA.AAAA..AAA", // -
	"...AA.....A...........AA....A.....", // .
	"..AAAA.A.AA......AAA.AAA.A.AA..A..", // /
	"...AA..A..A...........AA....A.....", // :
	"...AA..A..A...........AA....A.....", // ;
	"..................................", // <
	"..................................", // =
	"..................................", // >
	"..AAAA.A.AA......AAA.AAA.A.AA..A..", // ?
	"..................................", // @
	"..................................", // [
	"...AA.....A............A..........", // \
	".......A..............A.....A.....", // ]
	"..................................", // ^
	"..................................", // _
	"..................................", // `
	"..................................", // {
	"..AAAA.A.AA......AAA.AAA.AAAA..AAA", // |
	"..A..A.A.A.......AAA.AA..AAAA..AAA", // }
	"..................................", // ~
	"..................................", // a
	"..................................", // 1
}

func TestPunctPairBreaksMatchesWordCraft(t *testing.T) {
	chars := []rune(wordCraftPairs)
	for i, p := range chars {
		for j, n := range chars {
			want := wordCraftRows[i][j] == 'A'
			if got := punctPairBreaks(p, n); got != want {
				t.Errorf("break between %q and %q = %v, WordCraft %v", p, n, got, want)
			}
		}
	}
	// The Unicode dashes break before a letter; quotes and the non-breaking
	// hyphen do not.
	for _, r := range "‐–—…" {
		if !punctPairBreaks(r, 'y') {
			t.Errorf("no break after %q", r)
		}
	}
	for _, r := range "‑«»„“·•" {
		if punctPairBreaks(r, 'y') {
			t.Errorf("break after %q", r)
		}
	}
}

// glyphsOf shapes s crudely: one glyph per rune, 1pt wide, with rune identity and
// the given opt-in.
func glyphsOf(s string, punct bool) []Glyph {
	var gs []Glyph
	for _, r := range s {
		gs = append(gs, Glyph{Advance: 1, Runes: []rune{r}, Space: r == ' ', PunctBreaks: punct, WordBreak: WordBreakAnywhere})
	}
	return gs
}

func punctLineTexts(lines []Line) []string {
	var out []string
	for _, l := range lines {
		var b strings.Builder
		for _, g := range l.Glyphs {
			b.WriteString(string(g.Runes))
		}
		out = append(out, b.String())
	}
	return out
}

// A punctuation opportunity is an ordinary one: taken before a character break,
// after a later space loses to it only by position, and absent unless opted in.
func TestBreakAtPunctuation(t *testing.T) {
	for _, c := range []struct {
		text  string
		punct bool
		width float64
		want  []string
	}{
		{"3f2b8c1e-9a4d-4e7b", true, 12, []string{"3f2b8c1e-", "9a4d-4e7b"}},
		{"3f2b8c1e-9a4d-4e7b", false, 12, []string{"3f2b8c1e-9a4", "d-4e7b"}},
		{`"x":{"etag":1}`, true, 8, []string{`"x":`, `{"etag":`, `1}`}},
		{"ab-cd ef", true, 7, []string{"ab-cd", "ef"}},
	} {
		got := punctLineTexts(Break(glyphsOf(c.text, c.punct), c.width, c.width))
		if strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("%q punct=%v width %v: %q, want %q", c.text, c.punct, c.width, got, c.want)
		}
	}
}
