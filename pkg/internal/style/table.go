package style

import "github.com/nathanstitt/omnidoc/pkg/docx"

// A table style (w:style w:type="table") formats a table in layers: the
// style's own table, cell, paragraph and run properties, then its conditional
// formats (w:tblStylePr) for the cells each one selects, then the table's and
// cell's direct properties. Which conditional formats are in play is the
// table's w:tblLook. Their precedence, lowest first, is the one Word applies
// (checked against WordCraft): wholeTable, column bands, row bands, first and
// last column, first and last row, the corner cells. The header row (or
// first column) is left out of the banding when that format applies, so the
// first body row is band 1.

// condOrder lists the conditional formats lowest precedence first.
var condOrder = []string{"wholeTable", "band1Vert", "band2Vert", "band1Horz", "band2Horz",
	"firstCol", "lastCol", "firstRow", "lastRow", "nwCell", "neCell", "swCell", "seCell"}

// defaultLook is what Word applies when a table has no w:tblLook (0x04A0):
// header row, first column and row banding on.
var defaultLook = docx.TableLook{FirstRow: true, FirstColumn: true, NoVBand: true}

// defaultCellMarginLR is the left/right cell padding when no style or table in
// the hierarchy sets one: "115 twentieths of a point" (0.08in) per ECMA-376
// Part 1 §17.4.35/§17.4.11 (w:start/w:end of w:tblCellMar); top and bottom then
// have none (§17.4.38/§17.4.4). Word's own Normal Table style sets 108, which a
// document carrying that style passes down its basedOn chain instead.
const defaultCellMarginLR docx.Twips = 115

// TableFormat is one table's style chain resolved against its direct
// properties, ready to format each cell (Cell).
type TableFormat struct {
	// Props is the table's effective table-level properties: the style chain's
	// w:tblPr under the table's own.
	Props docx.TableProps
	look  docx.TableLook
	// para/run/cell are the style chain's whole-table layers; cond its
	// conditional formats, each merged down the chain.
	para       docx.ParagraphProps
	run        docx.RunProps
	cell       docx.CellProps
	cond       map[string]docx.TableStyleCond
	rows, cols int
}

// CellFormat is one cell's resolved formatting.
type CellFormat struct {
	// Para/Run are the table-style layer for the cell's content (see
	// Resolver.WithTableLayer).
	Para docx.ParagraphProps
	Run  docx.RunProps
	// Props is the cell's effective cell properties. Its Borders hold the four
	// edges the cell draws, with the table's outer and inside borders already
	// resolved onto them, and its Margins all four edges.
	Props docx.CellProps
}

// Table resolves tb's table style: its w:tblStyle, or the document's default
// table style when it names none. A missing style is logged and treated as no
// style.
func (r *Resolver) Table(tb *docx.Table) *TableFormat {
	t := &TableFormat{cond: map[string]docx.TableStyleCond{}, rows: len(tb.Rows)}
	for _, row := range tb.Rows {
		n := 0
		for _, c := range row.Cells {
			n += max(c.GridSpan, 1)
		}
		t.cols = max(t.cols, n)
	}
	id := tb.Props.StyleID
	if id == "" && r.styles != nil {
		id = r.styles.DefaultTableID
	}
	if id != "" {
		if r.styles == nil || r.styles.ByID[id] == nil {
			r.logf("docx/style: table style %q not found; table drawn without it", id)
		} else {
			r.mergeTableStyle(t, id, map[string]bool{})
		}
	}
	t.Props = mergeTableProps(t.Props, tb.Props)
	t.look = defaultLook
	if t.Props.Look != nil {
		t.look = *t.Props.Look
	}
	return t
}

// mergeTableStyle merges style id and its basedOn chain into t, parent first.
func (r *Resolver) mergeTableStyle(t *TableFormat, id string, visited map[string]bool) {
	st, ok := r.styles.ByID[id]
	if !ok {
		return
	}
	if visited[id] {
		r.logf("docx/style: basedOn cycle at style %q; truncating", id)
		return
	}
	visited[id] = true
	if st.BasedOn != "" {
		r.mergeTableStyle(t, st.BasedOn, visited)
	}
	t.Props = mergeTableProps(t.Props, st.Table)
	t.para = mergePara(t.para, st.Para)
	t.run = mergeRun(t.run, st.Run)
	t.cell = mergeCellProps(t.cell, st.Cell)
	for typ, c := range st.Conditional {
		prev := t.cond[typ]
		t.cond[typ] = docx.TableStyleCond{
			Para: mergePara(prev.Para, c.Para),
			Run:  mergeRun(prev.Run, c.Run),
			Cell: mergeCellProps(prev.Cell, c.Cell),
		}
	}
}

// Cell formats the cell whose top-left is (row, col) in the table grid,
// spanning rowSpan rows and colSpan columns, with direct properties own.
func (t *TableFormat) Cell(row, col, rowSpan, colSpan int, own docx.CellProps) CellFormat {
	f := CellFormat{Para: t.para, Run: t.run, Props: t.cell}
	for _, typ := range condOrder {
		c, ok := t.cond[typ]
		if !ok || !t.selects(typ, row, col, rowSpan, colSpan) {
			continue
		}
		f.Para = mergePara(f.Para, c.Para)
		f.Run = mergeRun(f.Run, c.Run)
		f.Props = mergeCellProps(f.Props, c.Cell)
	}
	f.Props = mergeCellProps(f.Props, own)

	// Each edge: the cell's own (or its formats') border, else for an inner
	// edge the formats' inside border, else the table's outer or inside border.
	top, left := row == 0, col == 0
	bottom, right := row+max(rowSpan, 1) >= t.rows, col+max(colSpan, 1) >= t.cols
	b := &f.Props.Borders
	tb := t.Props.Borders
	edge := func(dst *docx.Border, inside, outer, between docx.Border, onEdge bool) {
		switch {
		case *dst != (docx.Border{}):
		case !onEdge && inside != (docx.Border{}):
			*dst = inside
		case onEdge:
			*dst = outer
		default:
			*dst = between
		}
	}
	edge(&b.Top, b.InsideH, tb.Top, tb.InsideH, top)
	edge(&b.Bottom, b.InsideH, tb.Bottom, tb.InsideH, bottom)
	edge(&b.Left, b.InsideV, tb.Left, tb.InsideV, left)
	edge(&b.Right, b.InsideV, tb.Right, tb.InsideV, right)
	b.InsideH, b.InsideV = docx.Border{}, docx.Border{}

	// Margins: the cell's own, else the table's, else Word's built-in default.
	m := &f.Props.Margins
	tm := t.Props.CellMargins
	fill := func(v *docx.Twips, has *bool, tv docx.Twips, thas bool, def docx.Twips) {
		switch {
		case *has:
		case thas:
			*v = tv
		default:
			*v = def
		}
		*has = true
	}
	fill(&m.Top, &m.HasTop, tm.Top, tm.HasTop, 0)
	fill(&m.Bottom, &m.HasBottom, tm.Bottom, tm.HasBottom, 0)
	fill(&m.Left, &m.HasLeft, tm.Left, tm.HasLeft, defaultCellMarginLR)
	fill(&m.Right, &m.HasRight, tm.Right, tm.HasRight, defaultCellMarginLR)
	return f
}

// selects reports whether conditional format typ applies to the cell at
// (row, col) spanning rowSpan × colSpan, under the table's look.
func (t *TableFormat) selects(typ string, row, col, rowSpan, colSpan int) bool {
	l := t.look
	first, last := row == 0, row+max(rowSpan, 1) >= t.rows
	firstC, lastC := col == 0, col+max(colSpan, 1) >= t.cols
	switch typ {
	case "wholeTable":
		return true
	case "firstRow":
		return l.FirstRow && first
	case "lastRow":
		return l.LastRow && last
	case "firstCol":
		return l.FirstColumn && firstC
	case "lastCol":
		return l.LastColumn && lastC
	case "nwCell":
		return l.FirstRow && l.FirstColumn && first && firstC
	case "neCell":
		return l.FirstRow && l.LastColumn && first && lastC
	case "swCell":
		return l.LastRow && l.FirstColumn && last && firstC
	case "seCell":
		return l.LastRow && l.LastColumn && last && lastC
	case "band1Horz", "band2Horz":
		if l.NoHBand || (l.FirstRow && first) || (l.LastRow && last) {
			return false
		}
		return bandIs1(row, l.FirstRow, t.Props.RowBandSize) == (typ == "band1Horz")
	case "band1Vert", "band2Vert":
		if l.NoVBand || (l.FirstColumn && firstC) || (l.LastColumn && lastC) {
			return false
		}
		return bandIs1(col, l.FirstColumn, t.Props.ColBandSize) == (typ == "band1Vert")
	}
	return false
}

// bandIs1 reports whether index i (row or column) falls in an odd band, counting
// from the first one after the header (skipFirst) in bands of size (0 = 1).
func bandIs1(i int, skipFirst bool, size int) bool {
	if skipFirst {
		i--
	}
	return (i/max(size, 1))%2 == 0
}

// WithTableLayer returns a Resolver for the content of a table cell, with the
// cell's table-style paragraph and run properties as the layer between the
// document defaults and the paragraph style. A nested table's cells replace
// the layer rather than stacking on the outer table's.
func (r *Resolver) WithTableLayer(para docx.ParagraphProps, run docx.RunProps) *Resolver {
	c := *r
	c.tablePara, c.tableRun = para, run
	return &c
}

// mergeTableProps overlays over's set table properties onto base. Borders and
// cell margins merge per edge.
func mergeTableProps(base, over docx.TableProps) docx.TableProps {
	out := base
	if over.StyleID != "" {
		out.StyleID = over.StyleID
	}
	if over.Look != nil {
		out.Look = over.Look
	}
	if over.RowBandSize != 0 {
		out.RowBandSize = over.RowBandSize
	}
	if over.ColBandSize != 0 {
		out.ColBandSize = over.ColBandSize
	}
	out.Borders = *mergeBorders(&base.Borders, over.Borders)
	if over.Shading != (docx.Shading{}) {
		out.Shading = over.Shading
	}
	out.CellMargins = mergeMargins(base.CellMargins, over.CellMargins)
	if over.WidthDxa != 0 || over.WidthPct != 0 {
		out.WidthDxa, out.WidthPct = over.WidthDxa, over.WidthPct
	}
	if over.HasJustify || over.Justify != docx.JustifyLeft {
		out.Justify, out.HasJustify = over.Justify, over.HasJustify
	}
	if over.LayoutFixed {
		out.LayoutFixed = true
	}
	return out
}

// mergeCellProps overlays over's set cell properties onto base. Borders and
// margins merge per edge; the tracked change is not a formatting property and
// stays base's.
func mergeCellProps(base, over docx.CellProps) docx.CellProps {
	out := base
	out.Borders = *mergeBorders(&base.Borders, over.Borders)
	if over.HasShading || over.Shading != (docx.Shading{}) {
		out.Shading, out.HasShading = over.Shading, over.HasShading
	}
	out.Margins = mergeMargins(base.Margins, over.Margins)
	if over.WidthDxa != 0 {
		out.WidthDxa = over.WidthDxa
	}
	if over.HasVAlign || over.VAlign != docx.VAlignTop {
		out.VAlign, out.HasVAlign = over.VAlign, over.HasVAlign
	}
	return out
}

// mergeMargins overlays over's set edges onto base.
func mergeMargins(base, over docx.CellMargins) docx.CellMargins {
	out := base
	if over.HasTop {
		out.Top, out.HasTop = over.Top, true
	}
	if over.HasLeft {
		out.Left, out.HasLeft = over.Left, true
	}
	if over.HasBottom {
		out.Bottom, out.HasBottom = over.Bottom, true
	}
	if over.HasRight {
		out.Right, out.HasRight = over.Right, true
	}
	return out
}
