package docx

import (
	"image/color"
	"testing"
)

func TestParseTableGridRowsCells(t *testing.T) {
	doc := mustParse(t, `<?xml version="1.0"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>
<w:tbl>
  <w:tblGrid><w:gridCol w:w="2000"/><w:gridCol w:w="3000"/></w:tblGrid>
  <w:tr>
    <w:tc><w:p><w:r><w:t>A1</w:t></w:r></w:p></w:tc>
    <w:tc><w:p><w:r><w:t>B1</w:t></w:r></w:p></w:tc>
  </w:tr>
  <w:tr>
    <w:tc><w:tcPr><w:gridSpan w:val="2"/></w:tcPr><w:p><w:r><w:t>span</w:t></w:r></w:p></w:tc>
  </w:tr>
</w:tbl>
</w:body></w:document>`)
	if len(doc.Body) != 1 || doc.Body[0].Table == nil {
		t.Fatalf("body = %+v, want 1 table block", doc.Body)
	}
	tb := doc.Body[0].Table
	if len(tb.Grid) != 2 || tb.Grid[0] != 2000 || tb.Grid[1] != 3000 {
		t.Fatalf("grid = %v, want [2000 3000]", tb.Grid)
	}
	if len(tb.Rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(tb.Rows))
	}
	if len(tb.Rows[0].Cells) != 2 {
		t.Fatalf("row0 cells = %d, want 2", len(tb.Rows[0].Cells))
	}
	// cell content recursion: the cell holds a paragraph block with text "A1".
	c := tb.Rows[0].Cells[0]
	if len(c.Blocks) != 1 || c.Blocks[0].Paragraph == nil {
		t.Fatalf("cell A1 blocks = %+v, want 1 paragraph", c.Blocks)
	}
	if got := c.Blocks[0].Paragraph.Content[0].Run.Text; got != "A1" {
		t.Fatalf("cell A1 text = %q, want A1", got)
	}
	// gridSpan
	if got := tb.Rows[1].Cells[0].GridSpan; got != 2 {
		t.Fatalf("span cell GridSpan = %d, want 2", got)
	}
}

func TestParseTableProps(t *testing.T) {
	doc := mustParse(t, `<?xml version="1.0"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>
<w:tbl>
  <w:tblPr>
    <w:tblW w:type="dxa" w:w="5000"/>
    <w:jc w:val="center"/>
    <w:tblBorders>
      <w:top w:sz="8" w:color="FF0000"/>
      <w:bottom w:sz="8" w:color="FF0000"/>
    </w:tblBorders>
  </w:tblPr>
  <w:tr>
    <w:tc>
      <w:tcPr>
        <w:tcW w:type="dxa" w:w="2500"/>
        <w:vAlign w:val="center"/>
        <w:shd w:fill="EEEEEE"/>
      </w:tcPr>
      <w:p><w:r><w:t>c</w:t></w:r></w:p>
    </w:tc>
  </w:tr>
</w:tbl>
</w:body></w:document>`)
	tb := doc.Body[0].Table
	if tb.Props.WidthDxa != 5000 {
		t.Fatalf("table WidthDxa = %d, want 5000", tb.Props.WidthDxa)
	}
	if tb.Props.Justify != JustifyCenter {
		t.Fatalf("table Justify = %v, want center", tb.Props.Justify)
	}
	if tb.Props.Borders.Top.None || tb.Props.Borders.Top.SizeEighthPt != 8 {
		t.Fatalf("table top border = %+v, want sz 8", tb.Props.Borders.Top)
	}
	if !tb.Props.Borders.Top.HasColor || tb.Props.Borders.Top.Color.R != 0xFF {
		t.Fatalf("table top border color = %+v, want red", tb.Props.Borders.Top)
	}
	cell := tb.Rows[0].Cells[0]
	if cell.Props.WidthDxa != 2500 {
		t.Fatalf("cell WidthDxa = %d, want 2500", cell.Props.WidthDxa)
	}
	if cell.Props.VAlign != VAlignCenter {
		t.Fatalf("cell VAlign = %v, want center", cell.Props.VAlign)
	}
	if !cell.Props.Shading.HasFill || cell.Props.Shading.Fill.R != 0xEE {
		t.Fatalf("cell shading = %+v, want #EEEEEE", cell.Props.Shading)
	}
}

func TestParseTableVMerge(t *testing.T) {
	doc := mustParse(t, `<?xml version="1.0"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>
<w:tbl>
  <w:tr><w:tc><w:tcPr><w:vMerge w:val="restart"/></w:tcPr><w:p/></w:tc></w:tr>
  <w:tr><w:tc><w:tcPr><w:vMerge w:val="continue"/></w:tcPr><w:p/></w:tc></w:tr>
</w:tbl>
</w:body></w:document>`)
	tb := doc.Body[0].Table
	if tb.Rows[0].Cells[0].VMerge != VMergeRestart {
		t.Fatalf("row0 VMerge = %v, want restart", tb.Rows[0].Cells[0].VMerge)
	}
	if tb.Rows[1].Cells[0].VMerge != VMergeContinue {
		t.Fatalf("row1 VMerge = %v, want continue", tb.Rows[1].Cells[0].VMerge)
	}
}

// TestParseTableStyle covers a table style's own w:tblPr/w:tcPr/w:pPr/w:rPr and
// its w:tblStylePr conditional formats, plus the default table style marker.
func TestParseTableStyle(t *testing.T) {
	st, err := parseStyles([]byte(`<?xml version="1.0"?>
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
<w:style w:type="table" w:default="1" w:styleId="TableNormal"><w:name w:val="Normal Table"/></w:style>
<w:style w:type="table" w:styleId="Grid"><w:basedOn w:val="TableNormal"/>
  <w:pPr><w:spacing w:after="0"/></w:pPr>
  <w:rPr><w:sz w:val="18"/></w:rPr>
  <w:tblPr><w:tblStyleRowBandSize w:val="2"/>
    <w:tblBorders><w:top w:val="single" w:sz="4" w:color="C9D3E0"/><w:insideH w:val="single" w:sz="4" w:color="C9D3E0"/><w:insideV w:val="nil"/></w:tblBorders>
    <w:tblCellMar><w:top w:w="60" w:type="dxa"/><w:start w:w="70" w:type="dxa"/><w:bottom w:w="0" w:type="nil"/></w:tblCellMar>
  </w:tblPr>
  <w:tcPr><w:vAlign w:val="center"/></w:tcPr>
  <w:tblStylePr w:type="firstRow"><w:rPr><w:b/><w:color w:val="FFFFFF"/></w:rPr>
    <w:tcPr><w:shd w:val="clear" w:color="auto" w:fill="143466"/></w:tcPr></w:tblStylePr>
  <w:tblStylePr w:type="band2Horz"><w:tblPr/><w:tcPr><w:tcBorders><w:bottom w:val="single" w:sz="12"/></w:tcBorders></w:tcPr></w:tblStylePr>
</w:style>
</w:styles>`))
	if err != nil {
		t.Fatalf("parseStyles: %v", err)
	}
	if st.DefaultTableID != "TableNormal" {
		t.Errorf("DefaultTableID = %q, want TableNormal", st.DefaultTableID)
	}
	g := st.ByID["Grid"]
	if g.Type != "table" || g.BasedOn != "TableNormal" || !g.Para.HasSpacingAfter || g.Run.SizeHalfPts != 18 {
		t.Errorf("Grid own pPr/rPr = %+v / %+v", g.Para, g.Run)
	}
	if g.Table.RowBandSize != 2 || g.Table.Borders.InsideH.SizeEighthPt != 4 || !g.Table.Borders.InsideV.None {
		t.Errorf("Grid tblPr = %+v", g.Table)
	}
	if m := g.Table.CellMargins; m.Top != 60 || m.Left != 70 || !m.HasBottom || m.Bottom != 0 || m.HasRight {
		t.Errorf("Grid tblCellMar = %+v, want top 60, left 70 (w:start), bottom nil = 0, right unset", m)
	}
	if g.Cell.VAlign != VAlignCenter {
		t.Errorf("Grid tcPr vAlign = %v, want center", g.Cell.VAlign)
	}
	fr := g.Conditional["firstRow"]
	if fr == nil || !fr.Run.Bold || fr.Cell.Shading.Fill != (color.RGBA{0x14, 0x34, 0x66, 0xff}) {
		t.Errorf("firstRow = %+v", fr)
	}
	if b := g.Conditional["band2Horz"]; b == nil || b.Cell.Borders.Bottom.SizeEighthPt != 12 {
		t.Errorf("band2Horz = %+v (its tblPr skipped, tcPr kept)", b)
	}
}

// TestParseTableLookAndCellProps covers a table's w:tblStyle and w:tblLook (the
// attribute form, and the older hexadecimal w:val), and a cell's w:tcMar and
// explicit default shading/alignment.
func TestParseTableLookAndCellProps(t *testing.T) {
	doc := mustParse(t, `<?xml version="1.0"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>
<w:tbl><w:tblPr><w:tblStyle w:val="Grid"/><w:jc w:val="left"/>
  <w:tblLook w:val="04A0" w:firstRow="1" w:lastRow="0" w:firstColumn="0" w:lastColumn="1" w:noHBand="0" w:noVBand="1"/></w:tblPr>
  <w:tr><w:tc><w:tcPr><w:shd w:val="clear" w:fill="auto"/><w:tcMar><w:left w:w="0" w:type="dxa"/></w:tcMar><w:vAlign w:val="top"/></w:tcPr><w:p/></w:tc></w:tr>
</w:tbl>
<w:tbl><w:tblPr><w:tblLook w:val="0620"/></w:tblPr><w:tr><w:tc><w:p/></w:tc></w:tr></w:tbl>
</w:body></w:document>`)
	p := doc.Body[0].Table.Props
	if p.StyleID != "Grid" || !p.HasJustify {
		t.Errorf("tblPr = %+v, want style Grid and an explicit left jc", p)
	}
	if want := (TableLook{FirstRow: true, LastColumn: true, NoVBand: true}); p.Look == nil || *p.Look != want {
		t.Errorf("attribute tblLook = %+v, want %+v (attributes over val)", p.Look, want)
	}
	if want := (TableLook{FirstRow: true, NoHBand: true, NoVBand: true}); *doc.Body[1].Table.Props.Look != want {
		t.Errorf("hex tblLook 0620 = %+v, want %+v", *doc.Body[1].Table.Props.Look, want)
	}
	c := doc.Body[0].Table.Rows[0].Cells[0].Props
	if !c.HasShading || !c.HasVAlign || !c.Margins.HasLeft || c.Margins.Left != 0 {
		t.Errorf("tcPr = %+v, want explicit clear shading, explicit top vAlign, tcMar left 0", c)
	}
}
