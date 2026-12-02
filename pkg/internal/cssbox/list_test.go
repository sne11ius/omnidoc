package cssbox

import (
	"strings"
	"testing"

	"github.com/nathanstitt/omnidoc/pkg/docx"
	lcssbox "github.com/nathanstitt/omnidoc/pkg/internal/layout/cssbox"
)

func numberedDoc() *docx.Document {
	num, _ := docxParseNumbering()
	return &docx.Document{
		Section:   docx.SectionProps{PageW: 12240, PageH: 15840, MarginLeft: 1440, MarginRight: 1440, MarginTop: 1440, MarginBottom: 1440},
		Numbering: num,
		Body: []docx.Block{
			listItemBlock(1, 0, "first"),
			listItemBlock(1, 0, "second"),
		},
	}
}

func listItemBlock(numID, ilvl int, text string) docx.Block {
	return docx.Block{Paragraph: &docx.Paragraph{
		Props:   docx.ParagraphProps{NumID: numID, ILvl: ilvl, HasNum: true},
		Content: []docx.ParaChild{{Run: &docx.Run{Text: text}}},
	}}
}

func TestLowerDecimalListNumbersIncrement(t *testing.T) {
	d := numberedDoc()
	root := lowerDoc(t, d)
	body := root.Children[len(root.Children)-1]
	// Consecutive list items are grouped under one container box.
	if len(body.Children) != 1 {
		t.Fatalf("body children = %d, want 1 list container", len(body.Children))
	}
	list := body.Children[0]
	if len(list.Children) != 2 {
		t.Fatalf("list children = %d, want 2 list items", len(list.Children))
	}
	i0, i1 := list.Children[0], list.Children[1]
	if i0.Display != lcssbox.DisplayListItem {
		t.Fatalf("item0 Display = %v, want DisplayListItem", i0.Display)
	}
	if i0.Marker == nil || i0.Marker.Text != "1. " {
		t.Fatalf("item0 Marker = %+v, want '1. '", i0.Marker)
	}
	if i1.Marker == nil || i1.Marker.Text != "2. " {
		t.Fatalf("item1 Marker = %+v, want '2. '", i1.Marker)
	}
}

func TestLowerBulletListMarker(t *testing.T) {
	// numId 2 -> a bullet abstract; build a numbering with a bullet level.
	num, _ := docxParseBulletNumbering()
	d := &docx.Document{
		Section:   docx.SectionProps{PageW: 12240, PageH: 15840, MarginLeft: 1440, MarginRight: 1440, MarginTop: 1440, MarginBottom: 1440},
		Numbering: num,
		Body:      []docx.Block{listItemBlock(2, 0, "bulleted")},
	}
	root := lowerDoc(t, d)
	body := root.Children[len(root.Children)-1]
	if got := body.Children[0].Children[0].Marker.Text; got != "• " {
		t.Fatalf("bullet marker = %q, want '• '", got)
	}
}

func TestLowerListPrependsMarkerText(t *testing.T) {
	// A decimal-numbered item must render its marker: the list-item box's FIRST
	// child is a real inline text box carrying the marker "1.", followed by the
	// level's default suffix, a preserved tab (the DOCX path skips the HTML
	// resolveCounters pass, so the marker has to be lowered as children here).
	num, _ := docxParseNumbering()
	d := &docx.Document{
		Section:   docx.SectionProps{PageW: 12240, PageH: 15840, MarginLeft: 1440, MarginRight: 1440, MarginTop: 1440, MarginBottom: 1440},
		Numbering: num,
		Body:      []docx.Block{listItemBlock(1, 0, "First item")},
	}
	root := lowerDoc(t, d)
	body := root.Children[len(root.Children)-1]
	item := body.Children[0].Children[0]
	if item.Display != lcssbox.DisplayListItem {
		t.Fatalf("item Display = %v, want DisplayListItem", item.Display)
	}
	if len(item.Children) < 2 {
		t.Fatalf("item children = %d, want the marker box + content", len(item.Children))
	}
	marker := item.Children[0]
	if marker.Kind != lcssbox.BoxText {
		t.Fatalf("marker Kind = %v, want BoxText", marker.Kind)
	}
	if marker.Display != lcssbox.DisplayInline {
		t.Fatalf("marker Display = %v, want DisplayInline", marker.Display)
	}
	if marker.Text != "1." {
		t.Fatalf("marker Text = %q, want %q", marker.Text, "1.")
	}
	if tab := item.Children[1]; tab.Text != "\t" || tab.Style.WhiteSpace != "pre-wrap" {
		t.Fatalf("marker suffix = %q (%s), want a preserved tab", tab.Text, tab.Style.WhiteSpace)
	}
	// The item content ("First item") must still be present as a later child.
	var haveContent bool
	for _, c := range item.Children[1:] {
		if c.Kind == lcssbox.BoxText && c.Text == "First item" {
			haveContent = true
			break
		}
	}
	if !haveContent {
		t.Fatalf("item content %q missing after the prepended marker; children = %+v", "First item", item.Children)
	}
}

// docxParseNumbering builds the numbering a one-level decimal list parses to:
// abstract definition 0 with "%1." markers, instantiated as numId 1. It is
// constructed through the public model rather than parsed, so this package does
// not need a parse hook exported from pkg/docx.
func docxParseNumbering() (*docx.Numbering, error) {
	return numberingWith(1, docx.NumLevel{Format: docx.NumFmtDecimal, Text: "%1."}), nil
}

// docxParseBulletNumbering is docxParseNumbering's bullet counterpart: a
// "•" bullet level instantiated as numId 2.
func docxParseBulletNumbering() (*docx.Numbering, error) {
	return numberingWith(2, docx.NumLevel{Format: docx.NumFmtBullet, Text: "\u2022"}), nil
}

// numberingWith returns a Numbering whose abstract definition 0 has lvl as its
// level 0, referenced by the single instance numID.
func numberingWith(numID int, lvl docx.NumLevel) *docx.Numbering {
	n := docx.NewNumbering()
	n.Abstract[0] = map[int]docx.NumLevel{0: lvl}
	n.Instances[numID] = docx.NumInstance{AbstractID: 0}
	return n
}

// TestListMarkerSuffix pins w:suff: the default and "tab" follow the marker
// with a preserved tab, "space" with a space, "nothing" with nothing; the
// level's indent and tab stops reach the paragraph under its direct formatting.
func TestListMarkerSuffix(t *testing.T) {
	for suff, want := range map[string][]string{
		"":        {"1.", "\t"},
		"tab":     {"1.", "\t"},
		"space":   {"1. "},
		"nothing": {"1."},
	} {
		num := numberingWith(1, docx.NumLevel{Format: docx.NumFmtDecimal, Text: "%1.", Suffix: suff,
			IndentLeft: 720, HasIndentLeft: true, Hanging: 360, HasHanging: true,
			TabStops: []docx.TabStop{{PosTwips: 1440, Align: "num"}}})
		d := &docx.Document{Section: docx.SectionProps{PageW: 12240, PageH: 15840}, Numbering: num,
			Body: []docx.Block{listItemBlock(1, 0, "item")}}
		item := bodyOf(lowerDoc(t, d)).Children[0].Children[0]
		var got []string
		for _, c := range item.Children[:len(want)] {
			got = append(got, c.Text)
		}
		if strings.Join(got, "|") != strings.Join(want, "|") || item.Children[len(want)].Text != "item" {
			t.Errorf("suff %q: marker boxes %q, want %q then the item text", suff, got, want)
		}
		st := item.Style
		if st.MarginLeft.Value != 36 || st.TextIndent.Value != -18 {
			t.Errorf("suff %q: level indent not applied: margin-left %v, text-indent %v", suff, st.MarginLeft, st.TextIndent)
		}
		if ts := st.TabStops; ts == nil || len(ts.Stops) != 2 || ts.Stops[1].Pos != 36 {
			t.Errorf("suff %q: tab stops = %+v, want the hanging stop at 0 and the level's at 36pt", suff, ts)
		}
	}
	// Direct formatting beats the level.
	num := numberingWith(1, docx.NumLevel{Format: docx.NumFmtDecimal, Text: "%1.", IndentLeft: 720, HasIndentLeft: true})
	blk := listItemBlock(1, 0, "item")
	blk.Paragraph.Props.IndentLeft, blk.Paragraph.Props.HasIndentLeft = 1440, true
	d := &docx.Document{Section: docx.SectionProps{PageW: 12240, PageH: 15840}, Numbering: num, Body: []docx.Block{blk}}
	if ml := bodyOf(lowerDoc(t, d)).Children[0].Children[0].Style.MarginLeft.Value; ml != 72 {
		t.Errorf("direct w:ind under a level indent: margin-left %v, want 72", ml)
	}
}
