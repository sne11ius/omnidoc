package inline

import "unicode"

// Word's break opportunities inside a word.
//
// CSS breaks only at spaces here, and Word breaks at more: inside a token like
// `3f2b8c1e-9a4d-4e7b` or `{"key":{"etag":…}}` it takes punctuation positions before
// it falls back to breaking between characters. Word does not document the rule, and
// it is not UAX #14 (which keeps "-1" together, breaks after "/" before a letter, and
// breaks after "?"), so the table below is MEASURED: WordCraft, the reference renderer,
// laid out "xx" + p + n + "yyy…" in a cell too narrow for it, for every pair of
// printable ASCII marks plus a letter and a digit (36 × 36), and for the common Unicode
// dashes and quotes after a letter. Whether the first line ended after "xx"+p is the
// answer for the pair. The pairs fall into a few classes of the first character:
//
//   - '-', '!', '|', U+2010 HYPHEN, U+2013 EN DASH, U+2014 EM DASH, U+2026 ELLIPSIS:
//     break before anything except a closing mark (closer below), and '-' before
//     '/' too;
//   - '}': the same, except also not before '$', '%', '+' or '\';
//   - '/', '?': break before anything except a closer, a letter, a digit or '_';
//   - ',', ':', ';': break only before an opening bracket or '$', '%', '+', '\';
//     '.' the same except before '(';
//   - '$', '%', '+', '\': break only before another of those four;
//   - ')', ']': break only before an opening bracket;
//   - everything else, letters, digits, quotes and '_' included: never.
//
// A closer is ! " ' ) , - . / : ; ? ] | } and the typographic quotes.

// closer reports whether a break must not come before r.
func closer(r rune) bool {
	switch r {
	case '!', '"', '\'', ')', ',', '-', '.', '/', ':', ';', '?', ']', '|', '}',
		'\u201C', '\u201D', '\u2018', '\u2019', '\u00AB', '\u00BB', '\u201E':
		return true
	}
	return false
}

func opening(r rune) bool { return r == '(' || r == '[' || r == '{' }

func affix(r rune) bool { return r == '$' || r == '%' || r == '+' || r == '\\' }

// punctPairBreaks reports whether Word may break between p and n (see above).
func punctPairBreaks(p, n rune) bool {
	switch p {
	case '-':
		return !closer(n) || n == '/'
	case '!', '|', '\u2010', '\u2013', '\u2014', '\u2026':
		return !closer(n)
	case '}':
		return !closer(n) && !affix(n)
	case '/', '?':
		return !closer(n) && n != '_' && !unicode.IsLetter(n) && !unicode.IsDigit(n)
	case ',', ':', ';':
		return opening(n) || affix(n)
	case '.':
		return n == '[' || n == '{' || affix(n)
	case '$', '%', '+', '\\':
		return affix(n)
	case ')', ']':
		return opening(n)
	}
	return false
}

// punctBreakBefore reports whether the line may break between glyphs[i-1] and
// glyphs[i] at a Word opportunity. Both glyphs must have opted in (PunctBreaks), wrap
// (not NoWrap) and carry rune identity; i must be in 1..len-1.
func punctBreakBefore(glyphs []Glyph, i int) bool {
	prev, next := glyphs[i-1], glyphs[i]
	if !prev.PunctBreaks || !next.PunctBreaks || prev.NoWrap || next.NoWrap ||
		len(prev.Runes) == 0 || len(next.Runes) == 0 {
		return false
	}
	return punctPairBreaks(prev.Runes[len(prev.Runes)-1], next.Runes[0])
}

// lastPunctBreakBefore returns the largest i in 1..idx such that the line may break
// before glyphs[i] at a Word punctuation opportunity, or -1.
func lastPunctBreakBefore(glyphs []Glyph, idx int) int {
	for i := idx; i >= 1; i-- {
		if punctBreakBefore(glyphs, i) {
			return i
		}
	}
	return -1
}
