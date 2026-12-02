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
// w:vMerge). Cell content lowers recursively via lowerBlocks. Borders, shading,
// and width map onto the table/cell ComputedStyle.
func lowerTable(tb *docx.Table, r *style.Resolver, num *docx.Numbering, rels map[string]docx.Relationship, pn *pageNumbering) *lcssbox.Box {
	table := &lcssbox.Box{
		Kind: lcssbox.BoxBlock, Display: lcssbox.DisplayTable, Formatting: lcssbox.TableFC,
		Style: tableStyle(tb.Props, tb.Grid, r.Logf),
	}
	rowSpans := computeRowSpans(tb)
	for ri, row := range tb.Rows {
		rowBox := &lcssbox.Box{
			Kind: lcssbox.BoxBlock, Display: lcssbox.DisplayTableRow, Formatting: lcssbox.TableFC,
			Style: gcss.InitialStyle(),
		}
		for ci, cell := range row.Cells {
			span := cell.GridSpan
			if span < 1 {
				span = 1
			}
			if cell.VMerge == docx.VMergeContinue {
				// Covered by the restart cell's RowSpan; drop it.
				continue
			}
			cellBox := &lcssbox.Box{
				Kind: lcssbox.BoxBlock, Display: lcssbox.DisplayTableCell, Formatting: lcssbox.BlockFC,
				Style:   cellStyle(cell.Props, r.Logf),
				ColSpan: span,
				RowSpan: rowSpans[cellKey{ri, ci}],
			}
			// A w:tblHeader row's cells carry the bold flag on the CELL box — the
			// signal the conversion writers' header detection reads (rendering is
			// unaffected: run bold comes from run properties, which override).
			if row.Props.IsHeader {
				cellBox.Style.Bold = true
			}
			cellBox.Children = lowerBlocks(cell.Blocks, r, num, rels, newListCounter(), pn)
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

// tableStyle maps table-level props onto a block ComputedStyle: width (dxa ->
// pt), border-collapse (DOCX tables collapse borders like Word's default grid),
// the four table borders, and background shading.
func tableStyle(p docx.TableProps, grid []docx.Twips, logf func(string, ...any)) gcss.ComputedStyle {
	cs := gcss.InitialStyle()
	cs.Display = "table"
	cs.BorderCollapse = "collapse"
	switch {
	case p.WidthDxa > 0:
		cs.Width = pt(p.WidthDxa.Points())
	case p.WidthPct > 0:
		cs.Width = gcss.Length{Value: float64(p.WidthPct) / 50, Unit: gcss.UnitPercent}
	}
	applyBorders(&cs, p.Borders, logf)
	if c, ok, _ := p.Shading.Effective(); ok {
		cs.BackgroundColor = c
	}
	return cs
}

// cellStyle maps cell props onto a block ComputedStyle: width, vertical-align,
// borders, and shading.
func cellStyle(p docx.CellProps, logf func(string, ...any)) gcss.ComputedStyle {
	cs := gcss.InitialStyle()
	cs.Display = "table-cell"
	if p.WidthDxa > 0 {
		cs.Width = pt(p.WidthDxa.Points())
	}
	cs.VerticalAlign = vAlignString(p.VAlign)
	applyBorders(&cs, p.Borders, logf)
	if c, ok, _ := p.Shading.Effective(); ok {
		cs.BackgroundColor = c
	}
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
