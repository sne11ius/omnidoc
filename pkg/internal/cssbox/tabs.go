package cssbox

import (
	"sort"
	"strings"

	gcss "github.com/nathanstitt/omnidoc/pkg/internal/css"
	lcssbox "github.com/nathanstitt/omnidoc/pkg/internal/layout/cssbox"
	"github.com/nathanstitt/omnidoc/pkg/internal/style"
)

// tabStops maps a paragraph's resolved tab stops onto the layout engine's
// (gcss.TabStops). Word measures stops from the text margin, while the engine
// measures from the paragraph's content box, which starts at the left indent;
// every position therefore moves left by the indent, and the default-stop grid
// starts at the margin. A hanging first line (negative first-line indent) also
// stops at the left indent, as in Word, which is what lines up the text after a
// hanging label or a list marker's tab.
func tabStops(eff style.EffectiveParagraph) *gcss.TabStops {
	ts := &gcss.TabStops{Interval: eff.DefaultTabPt, Origin: -eff.IndentLeftPt}
	if ts.Interval <= 0 {
		ts.Interval = 36
	}
	for _, s := range eff.TabStops {
		var align string
		switch s.Align {
		case "", "left", "start", "num":
			align = "left"
		case "right", "end":
			align = "right"
		case "center", "decimal":
			align = s.Align
		default: // "clear" (already applied by the cascade) and "bar", which draws a rule and is no stop
			continue
		}
		ts.Stops = append(ts.Stops, gcss.TabStop{Pos: s.PosTwips.Points() - eff.IndentLeftPt, Align: align, Leader: leaderRune(s.Leader)})
	}
	if eff.FirstLinePt < 0 {
		ts.Stops = append(ts.Stops, gcss.TabStop{Pos: 0, Align: "left"})
		sort.SliceStable(ts.Stops, func(i, j int) bool { return ts.Stops[i].Pos < ts.Stops[j].Pos })
	}
	return ts
}

// leaderRune is the glyph repeated for a w:leader value (0 for none). "heavy",
// a thick rule, is drawn as an underscore row.
func leaderRune(leader string) rune {
	switch leader {
	case "dot":
		return '.'
	case "hyphen":
		return '-'
	case "underscore", "heavy":
		return '_'
	case "middleDot":
		return '·'
	}
	return 0
}

// splitTabs lowers run text through mk (a run or link text box builder), with
// every tab as its own box whose white-space preserves it: the engine places a
// preserved tab on the paragraph's tab stops, while in collapsing white-space
// it would read as a plain space.
func splitTabs(text string, mk func(string) *lcssbox.Box) []*lcssbox.Box {
	if !strings.Contains(text, "\t") {
		return []*lcssbox.Box{mk(text)}
	}
	var out []*lcssbox.Box
	for i, part := range strings.Split(text, "\t") {
		if i > 0 {
			tab := mk("\t")
			tab.Style.WhiteSpace = "pre-wrap"
			out = append(out, tab)
		}
		if part != "" {
			out = append(out, mk(part))
		}
	}
	return out
}
