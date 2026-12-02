package font

import (
	"encoding/binary"
)

// LineMetrics returns the face's line ascent and descent in em, as Word measures a
// line: ascent is everything above the baseline (usWinAscent plus the external
// leading), descent everything below (usWinDescent); together they are the height of
// a single-spaced line. ok is false when the face carries no such metrics (a classic
// Type1 or bare CFF program, a font collection), and the caller falls back to the
// glyph extents.
//
// Word lays out text with the Windows GDI text metrics, whose derivation from the
// font tables Microsoft documents for TEXTMETRIC and the OpenType OS/2 table:
//
//	tmAscent          = usWinAscent
//	tmDescent         = usWinDescent
//	tmExternalLeading = max(0, hhea.lineGap - ((usWinAscent + usWinDescent) - (hhea.ascender - hhea.descender)))
//
// A single line is tmAscent + tmDescent + tmExternalLeading, with the leading above
// the text. That reproduces Word's published single-spacing heights (Arial and Times
// New Roman 1.15 em, Calibri 1.22 em, Courier New 1.133 em) and WordCraft's baselines
// to the hundredth of a point. A bundled substitute reports the metrics of the font it
// is metric-compatible with (see standard.Substitute), not its own.
func (f *Face) LineMetrics() (ascent, descent float64, ok bool) {
	return f.lineAscent, f.lineDescent, f.lineAscent+f.lineDescent > 0
}

// sfntLineMetrics computes LineMetrics' values from an sfnt's head, hhea and OS/2
// tables; ok is false when any is missing or malformed. An sfnt without OS/2 (legal
// on the Mac) takes the hhea ascender plus line gap and descender instead, which is
// what the GDI values reduce to for a font whose OS/2 mirrors its hhea.
func sfntLineMetrics(sfnt []byte) (ascent, descent float64, ok bool) {
	tables, _, err := ParseSFNTTables(sfnt)
	if err != nil {
		return 0, 0, false
	}
	head, hhea, os2 := tables["head"], tables["hhea"], tables["OS/2"]
	if len(head) < 20 || len(hhea) < 10 {
		return 0, 0, false
	}
	upm := float64(binary.BigEndian.Uint16(head[18:]))
	if upm <= 0 {
		return 0, 0, false
	}
	hAsc := float64(int16(binary.BigEndian.Uint16(hhea[4:])))
	hDesc := float64(int16(binary.BigEndian.Uint16(hhea[6:])))
	gap := float64(int16(binary.BigEndian.Uint16(hhea[8:])))
	winAsc, winDesc := hAsc, -hDesc
	if len(os2) >= 78 {
		winAsc = float64(binary.BigEndian.Uint16(os2[74:]))
		winDesc = float64(binary.BigEndian.Uint16(os2[76:]))
	}
	ext := max(0, gap-((winAsc+winDesc)-(hAsc-hDesc)))
	if winAsc+winDesc <= 0 {
		return 0, 0, false
	}
	return (winAsc + ext) / upm, winDesc / upm, true
}

// setLineMetrics fills f's line metrics from an sfnt program; a no-op otherwise.
func (f *Face) setLineMetrics(sfnt []byte) {
	if a, d, ok := sfntLineMetrics(sfnt); ok {
		f.lineAscent, f.lineDescent = a, d
	}
}
