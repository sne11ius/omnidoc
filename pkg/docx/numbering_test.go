package docx

import "testing"

func TestParseNumbering(t *testing.T) {
	n, err := parseNumbering([]byte(`<?xml version="1.0"?>
<w:numbering xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:abstractNum w:abstractNumId="0">
    <w:lvl w:ilvl="0"><w:numFmt w:val="bullet"/><w:lvlText w:val="&#8226;"/></w:lvl>
    <w:lvl w:ilvl="1"><w:numFmt w:val="decimal"/><w:lvlText w:val="%2."/></w:lvl>
  </w:abstractNum>
  <w:num w:numId="1"><w:abstractNumId w:val="0"/></w:num>
</w:numbering>`))
	if err != nil {
		t.Fatalf("parseNumbering: %v", err)
	}
	lvl0, ok := n.Level(1, 0)
	if !ok {
		t.Fatalf("Level(1,0) not found")
	}
	if lvl0.Format != NumFmtBullet {
		t.Fatalf("lvl0 format = %v, want bullet", lvl0.Format)
	}
	lvl1, ok := n.Level(1, 1)
	if !ok || lvl1.Format != NumFmtDecimal {
		t.Fatalf("lvl1 = %+v, want decimal", lvl1)
	}
	if lvl1.Text != "%2." {
		t.Fatalf("lvl1 text = %q, want %%2.", lvl1.Text)
	}
}

func TestParseNumPr(t *testing.T) {
	doc := mustParse(t, `<?xml version="1.0"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>
<w:p><w:pPr><w:numPr><w:ilvl w:val="1"/><w:numId w:val="3"/></w:numPr></w:pPr><w:r><w:t>item</w:t></w:r></w:p>
</w:body></w:document>`)
	pp := doc.Body[0].Paragraph.Props
	if !pp.HasNum {
		t.Fatalf("HasNum = false, want true")
	}
	if pp.NumID != 3 || pp.ILvl != 1 {
		t.Fatalf("numPr = (numId %d, ilvl %d), want (3, 1)", pp.NumID, pp.ILvl)
	}
}

// TestParseLevelSuffixAndTabs pins w:suff and the level's own w:tabs, read
// verbatim, beside its indent.
func TestParseLevelSuffixAndTabs(t *testing.T) {
	n, err := parseNumbering([]byte(`<?xml version="1.0"?>
<w:numbering xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:abstractNum w:abstractNumId="0">
    <w:lvl w:ilvl="0"><w:numFmt w:val="decimal"/><w:suff w:val="space"/><w:lvlText w:val="%1."/>
      <w:pPr><w:tabs><w:tab w:val="num" w:pos="720"/></w:tabs><w:ind w:left="720" w:hanging="360"/></w:pPr></w:lvl>
    <w:lvl w:ilvl="1"><w:numFmt w:val="bullet"/><w:lvlText w:val="-"/></w:lvl>
  </w:abstractNum>
  <w:num w:numId="1"><w:abstractNumId w:val="0"/></w:num>
</w:numbering>`))
	if err != nil {
		t.Fatal(err)
	}
	l0, _ := n.Level(1, 0)
	if l0.Suffix != "space" || len(l0.TabStops) != 1 || l0.TabStops[0] != (TabStop{PosTwips: 720, Align: "num"}) ||
		l0.IndentLeft != 720 || l0.Hanging != 360 {
		t.Errorf("level 0 = %+v", l0)
	}
	if l1, _ := n.Level(1, 1); l1.Suffix != "" || l1.TabStops != nil {
		t.Errorf("level 1 without w:suff or tabs = %+v", l1)
	}
}
