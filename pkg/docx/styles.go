package docx

// Styles is the parsed style table from word/styles.xml: the document defaults
// plus named paragraph/character styles. It is read-only after Open. The style
// cascade (pkg/docx/style) consumes this to compute effective properties; this
// package only parses and stores it.
type Styles struct {
	// DocDefaultRun and DocDefaultPara are the document-wide defaults
	// (w:docDefaults), the lowest layer of the cascade.
	DocDefaultRun  RunProps
	DocDefaultPara ParagraphProps
	// ByID maps a styleId to its definition.
	ByID map[string]*Style
	// DefaultParaID is the styleId of the default paragraph style (w:default="1"
	// on a w:type="paragraph" style), or "" if none is marked.
	DefaultParaID string
	// DefaultTableID is the styleId of the default table style, the one a table
	// without w:tblStyle uses, or "" if none is marked.
	DefaultTableID string
}

// Style is one named style definition (w:style). A style contributes its own
// run/paragraph properties and inherits from BasedOn.
type Style struct {
	// ID is the w:styleId, the key other elements reference.
	ID string
	// Name is the style's display name (w:name), shown in Word's style UI; ""
	// when the part omits it.
	Name string
	// Type is "paragraph", "character", "table", or "numbering".
	Type string
	// BasedOn is the parent styleId (w:basedOn), or "" if this is a root style.
	BasedOn string
	// Run and Para are the properties this style itself specifies (w:rPr/w:pPr).
	Run  RunProps
	Para ParagraphProps
	// Table and Cell are a table style's own table- and cell-level properties
	// (w:tblPr/w:tcPr); zero for other style types.
	Table TableProps
	Cell  CellProps
	// Conditional holds a table style's conditional formats (w:tblStylePr),
	// keyed by w:type ("firstRow", "lastRow", "firstCol", "lastCol",
	// "band1Vert", "band2Vert", "band1Horz", "band2Horz", "nwCell", "neCell",
	// "swCell", "seCell", "wholeTable"); nil when it has none.
	Conditional map[string]*TableStyleCond
}

// TableStyleCond is one conditional format of a table style (w:tblStylePr):
// properties applied to the cells the condition selects, over the style's own.
// A conditional w:tblPr and w:trPr are not modeled.
type TableStyleCond struct {
	Run  RunProps
	Para ParagraphProps
	Cell CellProps
}
