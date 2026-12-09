package cssbox

import (
	"github.com/nathanstitt/omnidoc/pkg/docx"
	gcss "github.com/nathanstitt/omnidoc/pkg/internal/css"
	lcssbox "github.com/nathanstitt/omnidoc/pkg/internal/layout/cssbox"
	"github.com/nathanstitt/omnidoc/pkg/internal/style"
)

// lowerTable lowers a DOCX table into a cssbox DisplayTable subtree the CSS table
// layout engine consumes. Rows become DisplayTableRow boxes; cells become
// DisplayTableCell boxes carrying ColSpan (w:gridSpan) and RowSpan (derived from
// w:vMerge). Cell content lowers recursively via lowerBlocks. The table style
// (style.Resolver.Table) resolves each cell's borders, shading, margins and
// vertical alignment, and the paragraph/run layer its content cascades from.
func lowerTable(tb *docx.Table, r *style.Resolver, num *docx.Numbering, rels map[string]docx.Relationship, pn *pageNumbering) *lcssbox.Box {
	tf := r.Table(tb)
	table := &lcssbox.Box{
		Kind: lcssbox.BoxBlock, Display: lcssbox.DisplayTable, Formatting: lcssbox.TableFC,
		Style: tableStyle(tf.Props, r.Logf),
	}
	rowSpans := computeRowSpans(tb)

	// Pass 1: format every cell and record which grid slots it covers, so pass 2
	// can see the borders it shares with its neighbours.
	type placed struct {
		row, col, rowSpan, colSpan int
		rowSpanAttr                int // the lowered RowSpan (0 = no vMerge)
		cell                       *docx.TableCell
		cf                         style.CellFormat
	}
	var cells []placed
	var rows [][]int // per row, the indexes into cells of the cells it starts
	owner := map[[2]int]int{}
	for ri := range tb.Rows {
		rows = append(rows, nil)
		col := 0
		for ci := range tb.Rows[ri].Cells {
			cell := &tb.Rows[ri].Cells[ci]
			span := max(cell.GridSpan, 1)
			gridCol := col
			col += span
			if cell.VMerge == docx.VMergeContinue {
				continue // covered by the restart cell's RowSpan
			}
			rowSpan := rowSpans[cellKey{ri, ci}]
			p := placed{ri, gridCol, max(rowSpan, 1), span, rowSpan, cell, tf.Cell(ri, gridCol, rowSpan, span, cell.Props)}
			for dr := range p.rowSpan {
				for dc := range span {
					owner[[2]int{ri + dr, gridCol + dc}] = len(cells)
				}
			}
			rows[ri] = append(rows[ri], len(cells))
			cells = append(cells, p)
		}
	}

	// Pass 2: lower. Word measures a cell margin from the gridline and draws the
	// border over it, so a border adds nothing to the row height or the text
	// inset. The collapsed CSS border puts half of the wider of two shared edges
	// inside each cell, so that half comes off the cell's padding.
	edge := func(i int, side func(docx.BoxBorders) docx.Border) float64 {
		return edgeWidth(side(cells[i].cf.Props.Borders))
	}
	top := func(b docx.BoxBorders) docx.Border { return b.Top }
	bottom := func(b docx.BoxBorders) docx.Border { return b.Bottom }
	left := func(b docx.BoxBorders) docx.Border { return b.Left }
	right := func(b docx.BoxBorders) docx.Border { return b.Right }
	shared := func(i int, own, other func(docx.BoxBorders) docx.Border, slots [][2]int) float64 {
		w := edge(i, own)
		for _, s := range slots {
			if j, ok := owner[s]; ok && j != i {
				w = max(w, edge(j, other))
			}
		}
		return w
	}
	// The leading w:tblHeader rows form the table's header group, which the
	// paginator repeats at the top of every page the table continues on, as Word
	// does. A header row after a body row is an ordinary row (Word repeats only the
	// leading run).
	var header *lcssbox.Box
	for ri := range tb.Rows {
		row := tb.Rows[ri]
		rowBox := &lcssbox.Box{
			Kind: lcssbox.BoxBlock, Display: lcssbox.DisplayTableRow, Formatting: lcssbox.TableFC,
			Style: gcss.InitialStyle(),
		}
		// A row whose paragraphs keep with the next one stays on the page of the
		// row below (Word's way to keep a table together), and a w:cantSplit row
		// keeps its content on one page; both are carried by the row's cells.
		keepNext := false
		for _, i := range rows[ri] {
			keepNext = keepNext || cellKeepsWithNext(cells[i].cell, r.WithTableLayer(cells[i].cf.Para, cells[i].cf.Run))
		}
		for _, i := range rows[ri] {
			p := cells[i]
			var above, below, before, after [][2]int
			for dc := range p.colSpan {
				above = append(above, [2]int{p.row - 1, p.col + dc})
				below = append(below, [2]int{p.row + p.rowSpan, p.col + dc})
			}
			for dr := range p.rowSpan {
				before = append(before, [2]int{p.row + dr, p.col - 1})
				after = append(after, [2]int{p.row + dr, p.col + p.colSpan})
			}
			cs := cellStyle(p.cf.Props, r.Logf)
			inset := func(pad *gcss.Length, w float64) { pad.Value = max(0, pad.Value-w/2) }
			inset(&cs.PaddingTop, shared(i, top, bottom, above))
			inset(&cs.PaddingBottom, shared(i, bottom, top, below))
			inset(&cs.PaddingLeft, shared(i, left, right, before))
			inset(&cs.PaddingRight, shared(i, right, left, after))
			cellBox := &lcssbox.Box{
				Kind: lcssbox.BoxBlock, Display: lcssbox.DisplayTableCell, Formatting: lcssbox.BlockFC,
				Style:   cs,
				ColSpan: p.colSpan,
				RowSpan: p.rowSpanAttr,
			}
			// A w:tblHeader row's cells carry the bold flag on the CELL box — the
			// signal the conversion writers' header detection reads (rendering is
			// unaffected: run bold comes from run properties, which override).
			if tb.Rows[ri].Props.IsHeader {
				cellBox.Style.Bold = true
			}
			if keepNext {
				cellBox.Style.BreakAfter = "avoid"
			}
			if row.Props.CantSplit {
				cellBox.Style.BreakInside = "avoid"
			}
			cellBox.Children = lowerBlocks(p.cell.Blocks, r.WithTableLayer(p.cf.Para, p.cf.Run), num, rels, newListCounter(), pn)
			rowBox.Children = append(rowBox.Children, cellBox)
		}
		if row.Props.IsHeader && ri == headerRows(header) {
			if header == nil {
				header = &lcssbox.Box{
					Kind: lcssbox.BoxBlock, Display: lcssbox.DisplayTableHeaderGroup, Formatting: lcssbox.TableFC,
					Style: gcss.InitialStyle(),
				}
				table.Children = append(table.Children, header)
			}
			header.Children = append(header.Children, rowBox)
			continue
		}
		table.Children = append(table.Children, rowBox)
	}
	return table
}

// edgeWidth is the width in points a border edge draws (as applyEdge sets it),
// or 0 when it draws nothing.
func edgeWidth(e docx.Border) float64 {
	if !edgeVisible(e) {
		return 0
	}
	_, factor, _ := borderCSS(e.Style)
	return float64(e.SizeEighthPt) / 8 * factor
}

// headerRows is the number of rows in the header group so far (0 for none).
func headerRows(header *lcssbox.Box) int {
	if header == nil {
		return 0
	}
	return len(header.Children)
}

// cellKeepsWithNext reports whether any paragraph directly in the cell has
// w:keepNext in effect, resolved through the cell's table-style layer (r).
func cellKeepsWithNext(c *docx.TableCell, r *style.Resolver) bool {
	for _, b := range c.Blocks {
		if b.Paragraph != nil && r.EffectiveParagraph(b.Paragraph.Props).KeepNext {
			return true
		}
	}
	return false
}

// cellKey identifies a cell by (rowIndex, cellIndexInRow) for the rowspan map.
type cellKey struct{ row, cell int }

// computeRowSpans resolves each restart cell's RowSpan = 1 + the number of
// continue cells directly below it in the same visual grid column. It tracks the
// running grid column of each cell (honoring gridSpan) so a continue cell is
// matched to the restart above it by column, per OOXML vMerge semantics.
func computeRowSpans(tb *docx.Table) map[cellKey]int {
	spans := map[cellKey]int{}
	// active maps a grid column -> the (row,cell) of the restart cell currently
	// open in that column.
	active := map[int]cellKey{}
	for ri, row := range tb.Rows {
		col := 0
		for ci, cell := range row.Cells {
			span := cell.GridSpan
			if span < 1 {
				span = 1
			}
			switch cell.VMerge {
			case docx.VMergeRestart:
				active[col] = cellKey{ri, ci}
				spans[cellKey{ri, ci}] = 1
			case docx.VMergeContinue:
				if k, ok := active[col]; ok {
					spans[k]++
				}
			}
			col += span
		}
	}
	return spans
}

// tableStyle maps effective table-level props onto a block ComputedStyle:
// width (dxa -> pt), alignment (w:jc, as auto margins), border-collapse (DOCX
// tables collapse borders like Word's default grid), and background shading.
// The table's borders are not drawn on the table box: Cell resolves them onto
// the cells' edges, where a cell's own border can override them.
func tableStyle(p docx.TableProps, logf func(string, ...any)) gcss.ComputedStyle {
	cs := gcss.InitialStyle()
	cs.Display = "table"
	cs.BorderCollapse = "collapse"
	cs.WordTableBorders = true
	switch {
	case p.WidthDxa > 0:
		cs.Width = pt(p.WidthDxa.Points())
	case p.WidthPct > 0:
		cs.Width = gcss.Length{Value: float64(p.WidthPct) / 50, Unit: gcss.UnitPercent}
	}
	auto := gcss.Length{Unit: gcss.UnitAuto}
	switch p.Justify {
	case docx.JustifyCenter:
		cs.MarginLeft, cs.MarginRight = auto, auto
	case docx.JustifyRight:
		cs.MarginLeft = auto
	}
	if c, ok, _ := p.Shading.Effective(); ok {
		cs.BackgroundColor = c
	}
	return cs
}

// cellStyle maps effective cell props onto a block ComputedStyle: width,
// vertical-align, the four resolved border edges, shading, and the cell
// margins as padding inside that width.
func cellStyle(p docx.CellProps, logf func(string, ...any)) gcss.ComputedStyle {
	cs := gcss.InitialStyle()
	cs.Display = "table-cell"
	// A w:tcW is the cell's whole width, its margins included.
	cs.BoxSizing = "border-box"
	if p.WidthDxa > 0 {
		cs.Width = pt(p.WidthDxa.Points())
	}
	cs.VerticalAlign = vAlignString(p.VAlign)
	applyBorders(&cs, p.Borders, logf)
	if c, ok, _ := p.Shading.Effective(); ok {
		cs.BackgroundColor = c
	}
	m := p.Margins
	cs.PaddingTop, cs.PaddingRight = pt(m.Top.Points()), pt(m.Right.Points())
	cs.PaddingBottom, cs.PaddingLeft = pt(m.Bottom.Points()), pt(m.Left.Points())
	return cs
}

// vAlignString maps a CellVAlign onto the CSS vertical-align keyword.
func vAlignString(v docx.CellVAlign) string {
	switch v {
	case docx.VAlignCenter:
		return "middle"
	case docx.VAlignBottom:
		return "bottom"
	default:
		return "top"
	}
}
