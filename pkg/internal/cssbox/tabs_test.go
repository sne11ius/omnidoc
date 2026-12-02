package cssbox

import (
	"reflect"
	"testing"

	"github.com/nathanstitt/omnidoc/pkg/docx"
	gcss "github.com/nathanstitt/omnidoc/pkg/internal/css"
	"github.com/nathanstitt/omnidoc/pkg/internal/style"
)

// TestTabStopsFromMargin pins the mapping onto the engine: positions move from
// the margin to the content box (left by the indent), the default grid starts at
// the margin, the Word alignment and leader names map, a bar stop is no stop,
// and a hanging first line stops at the left indent.
func TestTabStopsFromMargin(t *testing.T) {
	eff := style.EffectiveParagraph{
		IndentLeftPt: 36, FirstLinePt: -18, DefaultTabPt: 35.4,
		TabStops: []docx.TabStop{
			{PosTwips: 360, Align: "start"},
			{PosTwips: 2880, Align: "bar"},
			{PosTwips: 4320, Align: "decimal", Leader: "middleDot"},
			{PosTwips: 9360, Align: "end", Leader: "dot"},
		},
	}
	got := tabStops(eff)
	want := &gcss.TabStops{Interval: 35.4, Origin: -36, Stops: []gcss.TabStop{
		{Pos: -18, Align: "left"},
		{Pos: 0, Align: "left"},
		{Pos: 180, Align: "decimal", Leader: '·'},
		{Pos: 432, Align: "right", Leader: '.'},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("tabStops =\n %+v\nwant\n %+v", got, want)
	}
}

// TestRunTabsBecomePreservedBoxes pins that a run's tab lowers to its own
// white-space-preserving box (which the engine places on the stops), the text
// around it keeps normal white-space, and the paragraph carries its stops.
func TestRunTabsBecomePreservedBoxes(t *testing.T) {
	d := &docx.Document{Body: []docx.Block{{Paragraph: &docx.Paragraph{
		Props:   docx.ParagraphProps{TabStops: []docx.TabStop{{PosTwips: 9360, Align: "right"}}},
		Content: []docx.ParaChild{{Run: &docx.Run{Text: "Name\tPage\t"}}},
	}}}}
	para := bodyOf(Lower(d, style.NewResolver(d, nil))).Children[0]
	var got []string
	for _, c := range para.Children {
		got = append(got, c.Text+"|"+c.Style.WhiteSpace)
	}
	want := []string{"Name|normal", "\t|pre-wrap", "Page|normal", "\t|pre-wrap"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("children = %q, want %q", got, want)
	}
	if ts := para.Style.TabStops; ts == nil || len(ts.Stops) != 1 || ts.Stops[0].Pos != 468 {
		t.Errorf("paragraph tab stops = %+v, want one at 468pt", ts)
	}
}
