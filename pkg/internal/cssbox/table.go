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
	for ri, row := range tb.Rows {
		rowBox := &lcssbox.Box{
			Kind: lcssbox.BoxBlock, Display: lcssbox.DisplayTableRow, Formatting: lcssbox.TableFC,
			Style: gcss.InitialStyle(),
		}
		col := 0
		for ci, cell := range row.Cells {
			span := cell.GridSpan
			if span < 1 {
				span = 1
			}
			gridCol := col
			col += span
			if cell.VMerge == docx.VMergeContinue {
				// Covered by the restart cell's RowSpan; drop it.
				continue
			}
			rowSpan := rowSpans[cellKey{ri, ci}]
			cf := tf.Cell(ri, gridCol, rowSpan, span, cell.Props)
			cellBox := &lcssbox.Box{
				Kind: lcssbox.BoxBlock, Display: lcssbox.DisplayTableCell, Formatting: lcssbox.BlockFC,
				Style:   cellStyle(cf.Props, r.Logf),
				ColSpan: span,
				RowSpan: rowSpan,
			}
			// A w:tblHeader row's cells carry the bold flag on the CELL box — the
			// signal the conversion writers' header detection reads (rendering is
			// unaffected: run bold comes from run properties, which override).
			if row.Props.IsHeader {
				cellBox.Style.Bold = true
			}
			cellBox.Children = lowerBlocks(cell.Blocks, r.WithTableLayer(cf.Para, cf.Run), num, rels, newListCounter(), pn)
			rowBox.Children = append(rowBox.Children, cellBox)
		}
		table.Children = append(table.Children, rowBox)
	}
	return table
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
