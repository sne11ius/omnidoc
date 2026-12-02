package cssbox

import (
	"image/color"
	"testing"

	"github.com/nathanstitt/omnidoc/pkg/docx"
	gcss "github.com/nathanstitt/omnidoc/pkg/internal/css"
	lcssbox "github.com/nathanstitt/omnidoc/pkg/internal/layout/cssbox"
	"github.com/nathanstitt/omnidoc/pkg/internal/style"
)

func lowerDoc(t *testing.T, d *docx.Document) *lcssbox.Box {
	t.Helper()
	return Lower(d, style.NewResolver(d, nil))
}

func TestLowerTableStructure(t *testing.T) {
	d := &docx.Document{
		Section: docx.SectionProps{PageW: 12240, PageH: 15840, MarginLeft: 1440, MarginRight: 1440, MarginTop: 1440, MarginBottom: 1440},
		Body: []docx.Block{{Table: &docx.Table{
			Grid: []docx.Twips{2000, 3000},
			Rows: []docx.TableRow{
				{Cells: []docx.TableCell{
					{GridSpan: 1, Blocks: []docx.Block{{Paragraph: paraWith("A1")}}},
					{GridSpan: 1, Blocks: []docx.Block{{Paragraph: paraWith("B1")}}},
				}},
			},
		}}},
	}
	root := lowerDoc(t, d)
	body := root.Children[len(root.Children)-1]
	if len(body.Children) != 1 {
		t.Fatalf("body children = %d, want 1 table", len(body.Children))
	}
	tbl := body.Children[0]
	if tbl.Display != lcssbox.DisplayTable {
		t.Fatalf("table Display = %v, want DisplayTable", tbl.Display)
	}
	if len(tbl.Children) != 1 || tbl.Children[0].Display != lcssbox.DisplayTableRow {
		t.Fatalf("table child = %+v, want one DisplayTableRow", tbl.Children)
	}
	row := tbl.Children[0]
	if len(row.Children) != 2 {
		t.Fatalf("row cells = %d, want 2", len(row.Children))
	}
	cell := row.Children[0]
	if cell.Display != lcssbox.DisplayTableCell {
		t.Fatalf("cell Display = %v, want DisplayTableCell", cell.Display)
	}
	// cell content recursion: a paragraph block holding a text box "A1".
	if len(cell.Children) != 1 || len(cell.Children[0].Children) != 1 || cell.Children[0].Children[0].Text != "A1" {
		t.Fatalf("cell content = %+v, want paragraph->text A1", cell.Children)
	}
}

func TestLowerTableVMergeToRowSpan(t *testing.T) {
	d := &docx.Document{
		Section: docx.SectionProps{PageW: 12240, PageH: 15840, MarginLeft: 1440, MarginRight: 1440, MarginTop: 1440, MarginBottom: 1440},
		Body: []docx.Block{{Table: &docx.Table{
			Grid: []docx.Twips{2000},
			Rows: []docx.TableRow{
				{Cells: []docx.TableCell{{GridSpan: 1, VMerge: docx.VMergeRestart, Blocks: []docx.Block{{Paragraph: paraWith("m")}}}}},
				{Cells: []docx.TableCell{{GridSpan: 1, VMerge: docx.VMergeContinue, Blocks: []docx.Block{{Paragraph: paraWith("")}}}}},
			},
		}}},
	}
	root := lowerDoc(t, d)
	body := root.Children[len(root.Children)-1]
	tbl := body.Children[0]
	if len(tbl.Children) != 2 {
		t.Fatalf("table rows = %d, want 2", len(tbl.Children))
	}
	// row 0 keeps its cell with RowSpan 2; row 1's continue cell is dropped.
	if got := tbl.Children[0].Children[0].RowSpan; got != 2 {
		t.Fatalf("restart cell RowSpan = %d, want 2", got)
	}
	if n := len(tbl.Children[1].Children); n != 0 {
		t.Fatalf("continue row cells = %d, want 0 (dropped)", n)
	}
}

// paraWith is a test helper building a one-run paragraph (empty text -> no run).
func paraWith(text string) *docx.Paragraph {
	p := &docx.Paragraph{}
	if text != "" {
		p.Content = []docx.ParaChild{{Run: &docx.Run{Text: text}}}
	}
	return p
}

// tableDoc wraps a Table in a Document with a Letter section, mirroring the other
// table tests.
func tableDoc(tb *docx.Table) *docx.Document {
	return &docx.Document{
		Section: docx.SectionProps{PageW: 12240, PageH: 15840, MarginLeft: 1440, MarginRight: 1440, MarginTop: 1440, MarginBottom: 1440},
		Body:    []docx.Block{{Table: tb}},
	}
}

// firstTable lowers d and returns its single table box (body is the last child of
// the root wrapper).
func firstTable(t *testing.T, d *docx.Document) *lcssbox.Box {
	t.Helper()
	root := lowerDoc(t, d)
	body := root.Children[len(root.Children)-1]
	if len(body.Children) == 0 {
		t.Fatalf("body has no children, want a table")
	}
	return body.Children[0]
}

func TestLowerTableStyleMapping(t *testing.T) {
	red := color.RGBA{R: 0xFF, A: 0xFF}
	tblFill := color.RGBA{R: 0xDD, G: 0xDD, B: 0xDD, A: 0xFF}
	cellFill := color.RGBA{R: 0xEE, G: 0xEE, B: 0xEE, A: 0xFF}
	tb := &docx.Table{
		Grid: []docx.Twips{5000},
		Props: docx.TableProps{
			WidthDxa: 5000,
			Borders:  docx.BoxBorders{Top: docx.Border{SizeEighthPt: 8, Color: red, HasColor: true}},
			Shading:  docx.Shading{Fill: tblFill, HasFill: true},
		},
		Rows: []docx.TableRow{{Cells: []docx.TableCell{{
			GridSpan: 1,
			Props:    docx.CellProps{VAlign: docx.VAlignCenter, Shading: docx.Shading{Fill: cellFill, HasFill: true}},
			Blocks:   []docx.Block{{Paragraph: paraWith("A1")}},
		}}}},
	}
	tbl := firstTable(t, tableDoc(tb))

	// Table width: 5000 dxa -> 250pt, in points.
	if want := (gcss.Length{Value: docx.Twips(5000).Points(), Unit: gcss.UnitPt}); tbl.Style.Width != want {
		t.Errorf("table Width = %+v, want %+v", tbl.Style.Width, want)
	}
	if tbl.Style.Width.Value != 250 {
		t.Errorf("table Width value = %v, want 250", tbl.Style.Width.Value)
	}
	if tbl.Style.BorderCollapse != "collapse" {
		t.Errorf("table BorderCollapse = %q, want collapse", tbl.Style.BorderCollapse)
	}
	if tbl.Style.BackgroundColor != tblFill {
		t.Errorf("table BackgroundColor = %+v, want %+v", tbl.Style.BackgroundColor, tblFill)
	}

	// The table's top border lands on the top row's cells (sz 8 eighths ->
	// 1.0pt, solid, red), not on the table box, so a cell can override it.
	cell := tbl.Children[0].Children[0]
	if tbl.Style.BorderTopStyle != "" && tbl.Style.BorderTopStyle != "none" {
		t.Errorf("table box BorderTopStyle = %q, want none (drawn by the cells)", tbl.Style.BorderTopStyle)
	}
	if cell.Style.BorderTopWidth != (gcss.Length{Value: 1.0, Unit: gcss.UnitPt}) {
		t.Errorf("cell BorderTopWidth = %+v, want 1pt", cell.Style.BorderTopWidth)
	}
	if cell.Style.BorderTopStyle != "solid" {
		t.Errorf("cell BorderTopStyle = %q, want solid", cell.Style.BorderTopStyle)
	}
	if cell.Style.BorderTopColor != red {
		t.Errorf("cell BorderTopColor = %+v, want %+v", cell.Style.BorderTopColor, red)
	}
	// No style or table sets cell margins: Word's built-in 108 twips (5.4pt)
	// left and right, inside the cell's width (border-box, as w:tcW is).
	if cell.Style.PaddingLeft.Value != 5.4 || cell.Style.PaddingRight.Value != 5.4 || cell.Style.PaddingTop.Value != 0 {
		t.Errorf("cell padding = %v/%v/%v, want 5.4 left/right, 0 top", cell.Style.PaddingLeft, cell.Style.PaddingRight, cell.Style.PaddingTop)
	}
	if cell.Style.BoxSizing != "border-box" {
		t.Errorf("cell BoxSizing = %q, want border-box", cell.Style.BoxSizing)
	}
	if cell.Style.VerticalAlign != "middle" {
		t.Errorf("cell VerticalAlign = %q, want middle", cell.Style.VerticalAlign)
	}
	if cell.Style.BackgroundColor != cellFill {
		t.Errorf("cell BackgroundColor = %+v, want %+v", cell.Style.BackgroundColor, cellFill)
	}
}

func TestLowerTableColSpan(t *testing.T) {
	tb := &docx.Table{
		Grid: []docx.Twips{2000, 2000, 2000},
		Rows: []docx.TableRow{{Cells: []docx.TableCell{{
			GridSpan: 3,
			Blocks:   []docx.Block{{Paragraph: paraWith("wide")}},
		}}}},
	}
	tbl := firstTable(t, tableDoc(tb))
	cell := tbl.Children[0].Children[0]
	if cell.ColSpan != 3 {
		t.Errorf("cell ColSpan = %d, want 3", cell.ColSpan)
	}
}

func TestLowerTablePercentageWidth(t *testing.T) {
	// OOXML pct is fiftieths of a percent, so 5000 == 100%.
	tb := &docx.Table{
		Grid:  []docx.Twips{5000},
		Props: docx.TableProps{WidthPct: 5000},
		Rows:  []docx.TableRow{{Cells: []docx.TableCell{{GridSpan: 1, Blocks: []docx.Block{{Paragraph: paraWith("A1")}}}}}},
	}
	tbl := firstTable(t, tableDoc(tb))
	if tbl.Style.Width.Unit != gcss.UnitPercent {
		t.Errorf("table Width unit = %v, want UnitPercent", tbl.Style.Width.Unit)
	}
	if tbl.Style.Width.Value != 100 {
		t.Errorf("table Width value = %v, want 100", tbl.Style.Width.Value)
	}
}

func TestComputeRowSpansMultiColumn(t *testing.T) {
	// 2 columns x 2 rows; the SECOND column vertically merges (restart then
	// continue) while the FIRST column has normal cells in both rows. This proves
	// computeRowSpans matches the continue cell to the restart by grid COLUMN, not
	// by cell index (both merged cells are index 1 in their row).
	tb := &docx.Table{
		Grid: []docx.Twips{2000, 2000},
		Rows: []docx.TableRow{
			{Cells: []docx.TableCell{
				{GridSpan: 1, Blocks: []docx.Block{{Paragraph: paraWith("r0c0")}}},
				{GridSpan: 1, VMerge: docx.VMergeRestart, Blocks: []docx.Block{{Paragraph: paraWith("merge")}}},
			}},
			{Cells: []docx.TableCell{
				{GridSpan: 1, Blocks: []docx.Block{{Paragraph: paraWith("r1c0")}}},
				{GridSpan: 1, VMerge: docx.VMergeContinue, Blocks: []docx.Block{{Paragraph: paraWith("")}}},
			}},
		},
	}
	tbl := firstTable(t, tableDoc(tb))
	if len(tbl.Children) != 2 {
		t.Fatalf("table rows = %d, want 2", len(tbl.Children))
	}
	// Row 0: both cells kept; the 2nd (merged) cell spans 2 rows.
	row0 := tbl.Children[0]
	if len(row0.Children) != 2 {
		t.Fatalf("row 0 cells = %d, want 2", len(row0.Children))
	}
	if got := row0.Children[1].RowSpan; got != 2 {
		t.Errorf("row 0 col 1 RowSpan = %d, want 2", got)
	}
	// Row 1: the continue cell (col 1) is dropped; only the normal col-0 cell stays.
	row1 := tbl.Children[1]
	if len(row1.Children) != 1 {
		t.Fatalf("row 1 cells = %d, want 1 (continue dropped)", len(row1.Children))
	}
	if txt := row1.Children[0].Children[0].Children[0].Text; txt != "r1c0" {
		t.Errorf("row 1 surviving cell text = %q, want r1c0", txt)
	}
}

func TestComputeRowSpansGridSpanOffset(t *testing.T) {
	// Row 0: [gridSpan=2 cell][vMerge-restart cell] -> the restart cell sits at
	// grid column 2. Row 1: [normal][normal][vMerge-continue] -> the continue cell
	// sits at grid column 2. The continue must match the restart above by column,
	// which only works if the gridSpan advances the column tracking.
	tb := &docx.Table{
		Grid: []docx.Twips{1500, 1500, 1500},
		Rows: []docx.TableRow{
			{Cells: []docx.TableCell{
				{GridSpan: 2, Blocks: []docx.Block{{Paragraph: paraWith("span2")}}},
				{GridSpan: 1, VMerge: docx.VMergeRestart, Blocks: []docx.Block{{Paragraph: paraWith("merge")}}},
			}},
			{Cells: []docx.TableCell{
				{GridSpan: 1, Blocks: []docx.Block{{Paragraph: paraWith("r1c0")}}},
				{GridSpan: 1, Blocks: []docx.Block{{Paragraph: paraWith("r1c1")}}},
				{GridSpan: 1, VMerge: docx.VMergeContinue, Blocks: []docx.Block{{Paragraph: paraWith("")}}},
			}},
		},
	}
	tbl := firstTable(t, tableDoc(tb))
	// Row 0's 2nd (restart) cell spans 2 rows.
	if got := tbl.Children[0].Children[1].RowSpan; got != 2 {
		t.Errorf("restart cell RowSpan = %d, want 2", got)
	}
	// Row 1 keeps 2 cells; the 3rd (continue) cell is dropped.
	row1 := tbl.Children[1]
	if len(row1.Children) != 2 {
		t.Fatalf("row 1 cells = %d, want 2 (continue dropped)", len(row1.Children))
	}
}

// TestLowerTableJustify pins table alignment (w:jc on w:tblPr, here from the
// table style): centered as two auto margins, right-aligned as an auto left one.
func TestLowerTableJustify(t *testing.T) {
	for _, c := range []struct {
		jc          docx.Justify
		left, right gcss.LengthUnit
	}{
		{docx.JustifyCenter, gcss.UnitAuto, gcss.UnitAuto},
		{docx.JustifyRight, gcss.UnitAuto, gcss.UnitPx},
	} {
		tb := &docx.Table{Grid: []docx.Twips{2000}, Props: docx.TableProps{StyleID: "S", WidthDxa: 2000},
			Rows: []docx.TableRow{{Cells: []docx.TableCell{{GridSpan: 1}}}}}
		d := tableDoc(tb)
		d.Styles = &docx.Styles{ByID: map[string]*docx.Style{"S": {ID: "S", Type: "table", Table: docx.TableProps{Justify: c.jc}}}}
		tbl := firstTable(t, d)
		if tbl.Style.MarginLeft.Unit != c.left || tbl.Style.MarginRight.Unit != c.right {
			t.Errorf("jc %v: margins %v / %v, want units %v / %v", c.jc, tbl.Style.MarginLeft, tbl.Style.MarginRight, c.left, c.right)
		}
	}
}

// TestLowerTableBordersInsideMargins pins Word's cell geometry: a cell margin is
// measured from the gridline and the border is drawn over it, so a border must
// not add to the row height. The collapsed CSS border puts half of the wider
// shared edge inside each cell, so that half comes off the padding: here a
// 1.5pt rule under the header takes 0.75pt off the 3pt margins on both sides of
// it, a 0.5pt inside rule 0.25pt, and an edge without a border nothing.
func TestLowerTableBordersInsideMargins(t *testing.T) {
	thin := docx.Border{Style: "single", SizeEighthPt: 4}
	tb := &docx.Table{Grid: []docx.Twips{2000}, Props: docx.TableProps{StyleID: "S"}}
	for range 3 {
		tb.Rows = append(tb.Rows, docx.TableRow{Cells: []docx.TableCell{{GridSpan: 1}}})
	}
	d := tableDoc(tb)
	d.Styles = &docx.Styles{ByID: map[string]*docx.Style{"S": {ID: "S", Type: "table",
		Table: docx.TableProps{Borders: docx.BoxBorders{InsideH: thin},
			CellMargins: docx.CellMargins{Top: 60, Bottom: 60, HasTop: true, HasBottom: true}},
		Conditional: map[string]*docx.TableStyleCond{"firstRow": {Cell: docx.CellProps{
			Borders: docx.BoxBorders{Bottom: docx.Border{Style: "single", SizeEighthPt: 12}}}}},
	}}}
	tbl := firstTable(t, d)
	pad := func(row int) (top, bottom float64) {
		cs := tbl.Children[row].Children[0].Style
		return cs.PaddingTop.Value, cs.PaddingBottom.Value
	}
	for row, want := range [][2]float64{{3, 2.25}, {2.25, 2.75}, {2.75, 3}} {
		if top, bottom := pad(row); top != want[0] || bottom != want[1] {
			t.Errorf("row %d padding top/bottom = %v/%v, want %v/%v", row, top, bottom, want[0], want[1])
		}
	}
}

// TestLowerPaginationControls pins how Word's pagination controls lower onto CSS
// fragmentation: keepNext as break-after: avoid, keepLines as break-inside:
// avoid, widow control as widows/orphans 2 (1 when off); the leading w:tblHeader
// rows as a header group the paginator repeats; w:cantSplit as break-inside:
// avoid and a keepNext row as break-after: avoid on the row's cells.
func TestLowerPaginationControls(t *testing.T) {
	keep := &docx.Paragraph{Props: docx.ParagraphProps{KeepNext: true, HasKeepNext: true, KeepLines: true, HasKeepLines: true}}
	loose := &docx.Paragraph{Props: docx.ParagraphProps{HasWidowControl: true}}
	cell := func(p *docx.Paragraph) docx.TableCell {
		return docx.TableCell{GridSpan: 1, Blocks: []docx.Block{{Paragraph: p}}}
	}
	tb := &docx.Table{Grid: []docx.Twips{2000}, Rows: []docx.TableRow{
		{Props: docx.RowProps{IsHeader: true}, Cells: []docx.TableCell{cell(paraWith("head"))}},
		{Props: docx.RowProps{CantSplit: true}, Cells: []docx.TableCell{cell(keep)}},
		{Props: docx.RowProps{IsHeader: true}, Cells: []docx.TableCell{cell(paraWith("late header"))}},
	}}
	d := tableDoc(tb)
	d.Body = append([]docx.Block{{Paragraph: keep}, {Paragraph: loose}}, d.Body...)
	body := lowerDoc(t, d).Children[0]

	k, l := body.Children[0].Style, body.Children[1].Style
	if k.BreakAfter != "avoid" || k.BreakInside != "avoid" || k.Widows != 2 || k.Orphans != 2 {
		t.Errorf("keepNext+keepLines paragraph = after %q inside %q widows %d orphans %d, want avoid/avoid/2/2",
			k.BreakAfter, k.BreakInside, k.Widows, k.Orphans)
	}
	if l.BreakAfter == "avoid" || l.Widows != 1 || l.Orphans != 1 {
		t.Errorf("widow control off = after %q widows %d orphans %d, want no avoid, 1/1", l.BreakAfter, l.Widows, l.Orphans)
	}
	tbl := body.Children[2]
	if len(tbl.Children) != 3 || tbl.Children[0].Display != lcssbox.DisplayTableHeaderGroup || len(tbl.Children[0].Children) != 1 {
		t.Fatalf("table children = %d, first %v: want a one-row header group then two rows", len(tbl.Children), tbl.Children[0].Display)
	}
	c := tbl.Children[1].Children[0].Style
	if c.BreakInside != "avoid" || c.BreakAfter != "avoid" {
		t.Errorf("cantSplit keepNext row cell = inside %q after %q, want avoid/avoid", c.BreakInside, c.BreakAfter)
	}
	if tbl.Children[2].Display != lcssbox.DisplayTableRow {
		t.Errorf("a header row after a body row = %v, want an ordinary row", tbl.Children[2].Display)
	}
}
