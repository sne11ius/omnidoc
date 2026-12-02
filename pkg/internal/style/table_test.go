package style

import (
	"image/color"
	"testing"

	"github.com/nathanstitt/omnidoc/pkg/docx"
)

func fill(r, g, b uint8) docx.CellProps {
	return docx.CellProps{Shading: docx.Shading{Fill: color.RGBA{R: r, G: g, B: b, A: 0xff}, HasFill: true}}
}

// tableStyleDoc is a document whose table style "T" (based on the default
// "Base") has a fill per conditional format, so a cell's fill names the
// format that won it. It mirrors the WordCraft probe the precedence was
// checked against.
func tableStyleDoc() *docx.Document {
	line := docx.Border{Style: "single", SizeEighthPt: 4}
	return &docx.Document{Styles: &docx.Styles{
		DefaultTableID: "Base",
		ByID: map[string]*docx.Style{
			"Base": {ID: "Base", Type: "table", Table: docx.TableProps{
				CellMargins: docx.CellMargins{Left: 50, HasLeft: true},
			}},
			"T": {ID: "T", Type: "table", BasedOn: "Base",
				Para: docx.ParagraphProps{SpacingAfter: 0, HasSpacingAfter: true, Justify: docx.JustifyCenter, HasJustify: true},
				Run:  docx.RunProps{Italic: true, HasItalic: true},
				Table: docx.TableProps{
					Borders:     docx.BoxBorders{Top: line, InsideH: line},
					CellMargins: docx.CellMargins{Top: 20, HasTop: true},
				},
				Conditional: map[string]*docx.TableStyleCond{
					"firstRow":  {Run: docx.RunProps{Bold: true, HasBold: true}, Cell: fill(0xff, 0, 0)},
					"lastRow":   {Cell: fill(0x80, 0, 0x80)},
					"firstCol":  {Cell: fill(0, 0xaa, 0)},
					"band1Horz": {Cell: fill(0xff, 0xff, 0)},
					"band2Horz": {Cell: fill(0, 0xff, 0xff)},
					"nwCell":    {Cell: docx.CellProps{Borders: docx.BoxBorders{Left: line}}},
				},
			},
		},
	}}
}

func gridTable(rows, cols int, look *docx.TableLook) *docx.Table {
	tb := &docx.Table{Props: docx.TableProps{StyleID: "T", Look: look}}
	for range rows {
		var row docx.TableRow
		for range cols {
			row.Cells = append(row.Cells, docx.TableCell{GridSpan: 1})
		}
		tb.Rows = append(tb.Rows, row)
	}
	return tb
}

// TestTableConditionalPrecedence pins which conditional format wins each cell:
// first/last row over first column over row bands, banding counted from the
// first body row, and Word's default look (0x04A0) without a w:tblLook.
func TestTableConditionalPrecedence(t *testing.T) {
	r := NewResolver(tableStyleDoc(), nil)
	red, purple, green := color.RGBA{0xff, 0, 0, 0xff}, color.RGBA{0x80, 0, 0x80, 0xff}, color.RGBA{0, 0xaa, 0, 0xff}
	yellow, cyan := color.RGBA{0xff, 0xff, 0, 0xff}, color.RGBA{0, 0xff, 0xff, 0xff}
	none := color.RGBA{}
	for _, c := range []struct {
		name string
		look *docx.TableLook
		want [5][2]color.RGBA // [row][col] fill of a 5x2 table
	}{
		{"firstRow firstColumn lastRow", &docx.TableLook{FirstRow: true, LastRow: true, FirstColumn: true, NoVBand: true},
			[5][2]color.RGBA{{red, red}, {green, yellow}, {green, cyan}, {green, yellow}, {purple, purple}}},
		{"no tblLook: Word's 04A0", nil,
			[5][2]color.RGBA{{red, red}, {green, yellow}, {green, cyan}, {green, yellow}, {green, cyan}}},
		{"no header: banding from row 0", &docx.TableLook{NoVBand: true},
			[5][2]color.RGBA{{yellow, yellow}, {cyan, cyan}, {yellow, yellow}, {cyan, cyan}, {yellow, yellow}}},
		{"banding off", &docx.TableLook{FirstRow: true, NoHBand: true, NoVBand: true},
			[5][2]color.RGBA{{red, red}, {none, none}, {none, none}, {none, none}, {none, none}}},
	} {
		tf := r.Table(gridTable(5, 2, c.look))
		for row := range 5 {
			for col := range 2 {
				got := tf.Cell(row, col, 1, 1, docx.CellProps{}).Props.Shading.Fill
				if got != c.want[row][col] {
					t.Errorf("%s: cell (%d,%d) fill = %v, want %v", c.name, row, col, got, c.want[row][col])
				}
			}
		}
	}
}

// TestTableCellBordersAndMargins pins the edge resolution: the table's outer
// border on the boundary, its inside border between rows, a conditional
// format's own edge, and a cell's direct edge over all of them. Margins come
// from the cell, else the style chain, else the spec's 115-twip default.
func TestTableCellBordersAndMargins(t *testing.T) {
	r := NewResolver(tableStyleDoc(), nil)
	tf := r.Table(gridTable(3, 2, &docx.TableLook{FirstRow: true, FirstColumn: true}))
	line := docx.Border{Style: "single", SizeEighthPt: 4}
	thick := docx.Border{Style: "single", SizeEighthPt: 12}

	nw := tf.Cell(0, 0, 1, 1, docx.CellProps{}).Props
	if nw.Borders.Top != line || nw.Borders.Left != line || nw.Borders.Bottom != line || nw.Borders.Right != (docx.Border{}) {
		t.Errorf("top-left borders = %+v, want top (outer), left (nwCell), bottom (insideH), no right", nw.Borders)
	}
	last := tf.Cell(2, 1, 1, 1, docx.CellProps{Borders: docx.BoxBorders{Top: thick}}).Props
	if last.Borders.Top != thick || last.Borders.Bottom != (docx.Border{}) {
		t.Errorf("bottom-right borders = %+v, want its own top, no bottom (style has none)", last.Borders)
	}
	m := nw.Margins
	if m.Top != 20 || m.Left != 50 || m.Right != 115 || m.Bottom != 0 || !m.HasTop || !m.HasRight {
		t.Errorf("margins = %+v, want top 20 (style), left 50 (base style), right 115 (default), bottom 0", m)
	}
	own := tf.Cell(1, 1, 1, 1, docx.CellProps{Margins: docx.CellMargins{Left: 0, HasLeft: true}}).Props.Margins
	if own.Left != 0 {
		t.Errorf("cell tcMar left = %v, want its own 0 over the style's 50", own.Left)
	}
}

// TestTableLayerCascade pins the cell content's cascade: the table style's
// paragraph and run properties sit above the document defaults and below the
// paragraph style and direct formatting, and a conditional format's run
// properties reach only the cells it selects.
func TestTableLayerCascade(t *testing.T) {
	d := tableStyleDoc()
	d.Styles.DocDefaultPara = docx.ParagraphProps{SpacingAfter: 160, HasSpacingAfter: true}
	d.Styles.ByID["Left"] = &docx.Style{ID: "Left", Type: "paragraph",
		Para: docx.ParagraphProps{Justify: docx.JustifyLeft, HasJustify: true}}
	r := NewResolver(d, nil)
	tf := r.Table(gridTable(2, 1, nil))
	head := tf.Cell(0, 0, 1, 1, docx.CellProps{})
	body := tf.Cell(1, 0, 1, 1, docx.CellProps{})
	hr, br := r.WithTableLayer(head.Para, head.Run), r.WithTableLayer(body.Para, body.Run)

	if p := br.EffectiveParagraph(docx.ParagraphProps{}); p.SpaceAfterPt != 0 || p.Justify != docx.JustifyCenter {
		t.Errorf("cell paragraph = after %v / jc %v, want the table style's 0 / center over the doc default", p.SpaceAfterPt, p.Justify)
	}
	if p := br.EffectiveParagraph(docx.ParagraphProps{StyleID: "Left"}); p.Justify != docx.JustifyLeft {
		t.Errorf("paragraph style jc = %v, want left over the table style", p.Justify)
	}
	if run := hr.EffectiveRun(docx.ParagraphProps{}, docx.RunProps{}); !run.Bold || !run.Italic {
		t.Errorf("header run = bold %v italic %v, want both (firstRow + whole table)", run.Bold, run.Italic)
	}
	if run := br.EffectiveRun(docx.ParagraphProps{}, docx.RunProps{}); run.Bold {
		t.Error("body run is bold, want firstRow's bold only in the first row")
	}
	if run := r.EffectiveRun(docx.ParagraphProps{}, docx.RunProps{}); run.Italic {
		t.Error("outside the table the run is italic, want no table layer")
	}
}

// TestTableMissingStyleLogs pins the degradation for a w:tblStyle that names no
// style: the table is drawn without one, and it is logged.
func TestTableMissingStyleLogs(t *testing.T) {
	var logged string
	r := NewResolver(tableStyleDoc(), func(f string, a ...any) { logged = f })
	tb := gridTable(1, 1, nil)
	tb.Props.StyleID = "Nope"
	tf := r.Table(tb)
	if logged == "" {
		t.Error("missing table style was not logged")
	}
	if got := tf.Cell(0, 0, 1, 1, docx.CellProps{}).Props.Shading; got != (docx.Shading{}) {
		t.Errorf("cell shading = %+v, want none", got)
	}
}
