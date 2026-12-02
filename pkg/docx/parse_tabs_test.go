package docx

import (
	"reflect"
	"testing"
)

// TestParseTabStopLeader pins w:tab's w:val, w:pos and w:leader, read verbatim.
func TestParseTabStopLeader(t *testing.T) {
	d := mustParse(t, docHeader+`<w:body><w:p><w:pPr><w:tabs>
<w:tab w:val="right" w:leader="dot" w:pos="9072"/><w:tab w:val="clear" w:pos="708"/><w:tab w:val="decimal" w:pos="3000"/>
</w:tabs></w:pPr><w:r><w:t>x</w:t></w:r></w:p></w:body></w:document>`)
	got := d.Body[0].Paragraph.Props.TabStops
	want := []TabStop{{PosTwips: 9072, Align: "right", Leader: "dot"}, {PosTwips: 708, Align: "clear"}, {PosTwips: 3000, Align: "decimal"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("tab stops = %+v, want %+v", got, want)
	}
}

// TestParseDefaultTabStop pins w:defaultTabStop, and that a missing, malformed
// or non-positive value reads as unspecified rather than failing.
func TestParseDefaultTabStop(t *testing.T) {
	const open = `<w:settings xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">`
	for in, want := range map[string]Twips{
		open + `<w:zoom w:percent="100"/><w:defaultTabStop w:val="708"/></w:settings>`: 708,
		open + `<w:defaultTabStop w:val="0"/></w:settings>`:                            0,
		open + `<w:defaultTabStop w:val="x"/></w:settings>`:                            0,
		open + `</w:settings>`: 0,
		`<not xml`:             0,
	} {
		if got := parseDefaultTabStop([]byte(in)); got != want {
			t.Errorf("parseDefaultTabStop(%q) = %d, want %d", in, got, want)
		}
	}
}
