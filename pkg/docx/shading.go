package docx

import (
	"image/color"
	"strconv"
	"strings"
)

// Effective resolves a w:shd to the single colour Word paints: the pattern
// colour (Color, "auto" = black) laid over the Fill at the pattern's ink
// coverage, so "solid" is the pattern colour and "pct25" a quarter of it over
// the fill. A fill of "auto" under a pattern mixes against white paper. ok is
// false when nothing is painted ("nil", or "clear" over an "auto" fill).
//
// exact is false for the stripe and cross-hatch patterns and for unknown
// values: those paint as the average colour of the pattern rather than as
// lines, which keeps the tone right but not the texture.
func (s Shading) Effective() (c color.RGBA, ok, exact bool) {
	cover, exact := shdCoverage(s.Pattern)
	if s.Pattern == "nil" {
		return color.RGBA{}, false, true
	}
	if cover == 0 {
		return s.Fill, s.HasFill, exact
	}
	bg := color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	if s.HasFill {
		bg = s.Fill
	}
	fg := color.RGBA{A: 0xff}
	if s.HasColor {
		fg = s.Color
	}
	mix := func(a, b uint8) uint8 { return uint8(float64(a)*(1-cover) + float64(b)*cover + 0.5) }
	return color.RGBA{R: mix(bg.R, fg.R), G: mix(bg.G, fg.G), B: mix(bg.B, fg.B), A: 0xff}, true, exact
}

// shdCoverage is the fraction of the area an ST_Shd pattern inks in the
// pattern colour. The percentage patterns are exact by definition (pct12,
// pct37, pct62 and pct87 are the half-percent steps 12.5 … 87.5); the line
// patterns are given the share of the area their lines cover.
func shdCoverage(pattern string) (cover float64, exact bool) {
	switch pattern {
	case "", "clear", "nil":
		return 0, true
	case "solid":
		return 1, true
	case "pct12", "pct37", "pct62", "pct87":
		n, _ := strconv.Atoi(pattern[3:])
		return (float64(n) + 0.5) / 100, true
	case "horzStripe", "vertStripe", "diagStripe", "reverseDiagStripe":
		return 0.5, false
	case "horzCross", "diagCross":
		return 0.75, false
	case "thinHorzStripe", "thinVertStripe", "thinDiagStripe", "thinReverseDiagStripe":
		return 0.25, false
	case "thinHorzCross", "thinDiagCross":
		return 0.4375, false
	}
	if n, err := strconv.Atoi(strings.TrimPrefix(pattern, "pct")); err == nil && strings.HasPrefix(pattern, "pct") && n >= 0 && n <= 100 {
		return float64(n) / 100, true
	}
	return 0, false
}
