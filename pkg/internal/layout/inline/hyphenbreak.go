package inline

import "unicode"

// Break opportunities after hyphens and dashes (UAX #14).
//
// Besides spaces, the line breaking algorithm lets a line end after a hyphen inside a
// word: "baeckerei-muster" may break as "baeckerei-" / "muster", which is what Word
// and every browser do with a long compound or host name. In UAX #14 terms the
// hyphen-minus is class HY and the other hyphens and dashes handled here are BA
// ("break after"); a break AFTER them is allowed by the default rule LB31 unless one
// of these rules forbids it:
//
//   - LB21 (× BA, × HY): never break BEFORE a hyphen, so "a--b" breaks only after the
//     last one, and a hyphen never starts a line.
//   - LB25 (HY × NU): no break between a hyphen-minus and a digit, so "-5", "x-1" and
//     "2020-2021" stay together. (An en dash before a digit is BA, not HY, and may
//     break: the rule names HY only.)
//   - LB20.1 ((sot | SP | GL …) (HY | HH) × (AL | HL)): a hyphen that starts a word
//     ("-foo", " ‐bar") is a prefix, not a break point.
//   - LB21a (HL (HY | HH) × [^HL]): after a Hebrew letter, a hyphen is part of the word.
//   - LB12a, LB13, LB19 and LB7: no break before a no-break character (GL), closing
//     punctuation (CL, CP), "!"/"?" (EX), infix separators (IS), "/" (SY), a quotation
//     mark (QU, the apostrophe included), or a space (the space is its own
//     break opportunity).
//
// Like a space, the opportunity is ORDINARY — taken greedily, not as a last resort —
// and, unlike a space, it consumes nothing: the hyphen stays at the end of the line.
// The soft hyphen U+00AD is also class BA: it is invisible and zero-width unless a
// line breaks at it, and then shows as a hyphen (CSS `hyphens: manual`, see
// hideSoftHyphens and endAtSoftHyphen). The non-breaking hyphen U+2011 is GL and
// never breaks.

// breakAfterClass reports whether r is a hyphen or dash a line may break after: HY
// (U+002D), or one of the BA dashes — U+058A ARMENIAN HYPHEN, U+2010 HYPHEN, U+2012
// FIGURE DASH, U+2013 EN DASH.
func breakAfterClass(r rune) bool {
	switch r {
	case '-', 0x058A, 0x2010, 0x2012, 0x2013:
		return true
	}
	return false
}

// noBreakBefore reports whether a line may not break immediately before r after a
// hyphen (LB7 is handled by the caller, which sees the space glyph itself).
func noBreakBefore(r rune) bool {
	switch {
	case breakAfterClass(r): // LB21
		return true
	case r == 0x00A0, r == 0x2007, r == 0x2011, r == 0x202F, r == 0x2060, r == 0xFEFF: // GL, WJ (LB11, LB12a)
		return true
	case r == '!' || r == '?': // EX (LB13)
		return true
	case r == ',' || r == '.' || r == ':' || r == ';': // IS (LB13)
		return true
	case r == '/': // SY (LB13)
		return true
	case unicode.Is(unicode.Pe, r): // CL, CP (LB13)
		return true
	case unicode.In(r, unicode.Pi, unicode.Pf) || r == '"' || r == '\'': // QU (LB19)
		return true
	}
	return false
}

// isHebrewLetter reports whether r is UAX #14 class HL.
func isHebrewLetter(r rune) bool {
	return unicode.Is(unicode.Hebrew, r) && unicode.IsLetter(r)
}

// lastRune and firstRune return a glyph's last/first source rune, and false when it
// has none (whitespace, an atomic box, a synthesized glyph).
func lastRune(g Glyph) (rune, bool) {
	if g.Atomic != nil || g.Break || len(g.Runes) == 0 {
		return 0, false
	}
	return g.Runes[len(g.Runes)-1], true
}

func firstRune(g Glyph) (rune, bool) {
	if g.Atomic != nil || g.Break || len(g.Runes) == 0 {
		return 0, false
	}
	return g.Runes[0], true
}

// hyphenBreakBefore reports whether a line may break immediately before glyphs[i]
// because glyphs[i-1] ends in a hyphen or dash (see the rules above). i must be in
// (0, len(glyphs)).
func hyphenBreakBefore(glyphs []Glyph, i int) bool {
	if isSoftHyphen(glyphs[i-1]) {
		_, ok := firstRune(glyphs[i])
		return ok || glyphs[i].Atomic != nil
	}
	// Text that carries Word's measured punctuation rule (Glyph.PunctBreaks, set by
	// the DOCX lowering) breaks after hyphens by that rule instead, which differs from
	// UAX #14: Word breaks "-1", for one. punctbreak.go decides for such glyphs.
	if glyphs[i-1].PunctBreaks {
		return false
	}
	prev, ok := lastRune(glyphs[i-1])
	if !ok || !breakAfterClass(prev) {
		return false
	}
	next, ok := firstRune(glyphs[i])
	if !ok && glyphs[i].Atomic == nil {
		return false // a space (LB7: it is the opportunity), a hard break, or no identity
	}
	if ok && noBreakBefore(next) {
		return false
	}
	if ok && prev == '-' && unicode.IsDigit(next) { // LB25
		return false
	}
	// What precedes the hyphen: nothing, a space or a no-break character makes it
	// word-initial (LB20.1); a Hebrew letter binds it (LB21a).
	var before rune
	haveBefore := false
	if len(glyphs[i-1].Runes) > 1 {
		before, haveBefore = glyphs[i-1].Runes[len(glyphs[i-1].Runes)-2], true
	} else if i >= 2 {
		before, haveBefore = lastRune(glyphs[i-2])
		if glyphs[i-2].Atomic != nil {
			before, haveBefore = 0xFFFC, true // an atomic box is an object, not a word start
		}
	}
	wordInitial := !haveBefore || before == 0x00A0 || before == 0x202F || before == 0x2007
	if wordInitial && (prev == '-' || prev == 0x2010) && ok && unicode.IsLetter(next) { // LB20.1
		return false
	}
	if haveBefore && isHebrewLetter(before) && (prev == '-' || prev == 0x2010) && (!ok || !isHebrewLetter(next)) { // LB21a
		return false
	}
	return true
}

// lastHyphenBreakBefore returns the largest index in (after, idx] before which a
// hyphen break may be taken, or -1. after bounds the backward scan: the caller passes
// the position of a break it already has, since only a LATER hyphen break can beat it.
// As for every other opportunity, a NoWrap glyph on either side (white-space: nowrap)
// suppresses it.
func lastHyphenBreakBefore(glyphs []Glyph, idx, after int) int {
	if idx >= len(glyphs) {
		idx = len(glyphs) - 1
	}
	if after < 0 {
		after = 0
	}
	for i := idx; i > after; i-- {
		if glyphs[i].NoWrap || glyphs[i-1].NoWrap {
			continue
		}
		if hyphenBreakBefore(glyphs, i) {
			return i
		}
	}
	return -1
}

// isSoftHyphen reports whether g is a U+00AD SOFT HYPHEN.
func isSoftHyphen(g Glyph) bool { return len(g.Runes) == 1 && g.Runes[0] == 0x00AD }

// hideSoftHyphens makes every soft hyphen invisible and zero-width.
func hideSoftHyphens(glyphs []Glyph) []Glyph {
	for i := range glyphs {
		if isSoftHyphen(glyphs[i]) {
			glyphs[i].Outline, glyphs[i].Advance = nil, 0
		}
	}
	return glyphs
}

// endAtSoftHyphen returns line with a trailing soft hyphen drawn as a hyphen, as a
// copy, so the shared shaping result keeps it hidden for any later layout.
func endAtSoftHyphen(line []Glyph) []Glyph {
	n := len(line)
	if n == 0 || !isSoftHyphen(line[n-1]) || line[n-1].Face == nil {
		return line
	}
	outline, adv, ok := line[n-1].Face.Glyph('-')
	if !ok {
		return line
	}
	line = append([]Glyph(nil), line...)
	g := &line[n-1]
	g.Outline, g.Advance, g.Runes = outline, adv*g.SizePt, []rune{'-'}
	if gid, ok := g.Face.GID('-'); ok {
		g.GID = gid
	}
	return line
}
