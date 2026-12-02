package docx

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strconv"
	"strings"
)

// itoa is strconv.Itoa; a tiny local alias keeps the fixture strings readable.
func itoa(n int) string { return strconv.Itoa(n) }

// CoreFixture is one canonical DOCX fixture: a stable name, a human description,
// the page count it must lay out to, and a builder for its bytes. It mirrors the
// PDF generator's gen.CoreFixture so the golden test can range over Core
// uniformly.
type CoreFixture struct {
	Name  string
	Desc  string
	Pages int
	Build func() []byte
}

// Bytes returns the fixture's .docx bytes.
func (f CoreFixture) Bytes() []byte { return f.Build() }

// Core is the canonical set of DOCX fixtures exercised by the golden test. Each
// locks down one distinct path through parse → cascade → lower → reflow → raster.
var Core = []CoreFixture{
	{
		Name:  "paragraph",
		Desc:  "a single paragraph of running text that wraps within the margins",
		Pages: 1,
		Build: paragraphDocx,
	},
	{
		Name:  "styled",
		Desc:  "a heading style (basedOn Normal) over body paragraphs",
		Pages: 1,
		Build: styledDocx,
	},
	{
		Name:  "justify",
		Desc:  "a fully-justified paragraph",
		Pages: 1,
		Build: justifyDocx,
	},
	{
		Name:  "multipage",
		Desc:  "enough text to overflow onto a second page",
		Pages: 2,
		Build: multipageDocx,
	},
	{
		Name:  "table",
		Desc:  "a 2x2 bordered table with shaded header cells",
		Pages: 1,
		Build: tableDocx,
	},
	{
		Name:  "table-spans",
		Desc:  "a table exercising gridSpan (colspan) and vMerge (rowspan)",
		Pages: 1,
		Build: tableSpansDocx,
	},
	{
		Name:  "list",
		Desc:  "an ordered (decimal) list and an unordered (bullet) list",
		Pages: 1,
		Build: listDocx,
	},
	{
		Name: "hyperlink",
		Desc: "hyperlinks that look the way their runs say, as in Word: one with no formatting " +
			"(plain text), one in the Hyperlink character style (blue, underlined), and an " +
			"in-document link formatted italic navy without underline",
		Pages: 1,
		Build: hyperlinkDocx,
	},
	{
		Name:  "image",
		Desc:  "a paragraph with an embedded PNG drawing",
		Pages: 1,
		Build: imageDocx,
	},
	{
		Name:  "broken-image",
		Desc:  "a picture whose bytes do not decode keeps its size and paints the grey placeholder",
		Pages: 1,
		Build: brokenImageDocx,
	},
	{
		Name:  "header-footer",
		Desc:  "a default header and footer rendered in the page margins",
		Pages: 1,
		Build: headerFooterDocx,
	},
	{
		Name: "header-footer-tall",
		Desc: "a header and a footer each taller than the space between its distance and the " +
			"page margin, which push the body down and up as Word does",
		Pages: 2,
		Build: headerFooterTallDocx,
	},
	{
		Name: "header-image",
		Desc: "images in the default header and footer whose r:embed ids resolve through the " +
			"header/footer part's own rels: the header's rId7 collides with the body image's rId7, " +
			"and the footer's rId1 does not exist in the document rels",
		Pages: 1,
		Build: headerImageDocx,
	},
	{
		Name: "page-fields",
		Desc: "three pages whose footer reads \"Page PAGE of NUMPAGES\" (complex fields, the result " +
			"spread over runs) and whose header carries a roman PAGE as w:fldSimple; the stored " +
			"results say 9 and must not show",
		Pages: 3,
		Build: pageFieldsDocx,
	},
	{
		Name: "tab-stops",
		Desc: "custom tab stops of every alignment, a dot leader from a style whose own stop the " +
			"paragraph clears, decimal alignment, default stops from w:defaultTabStop under an " +
			"indent, a hanging indent's implicit stop, and justification after the last tab",
		Pages: 1,
		Build: tabStopsDocx,
	},
	{
		Name: "negative-indent",
		Desc: "paragraphs pulled into the page margins by negative w:ind left/right and by a " +
			"hanging indent wider than the left indent, in the body and in a right-aligned header",
		Pages: 1,
		Build: negativeIndentDocx,
	},
	{
		Name: "list-number-tab",
		Desc: "list markers followed by their level's suffix: the default tab landing on the " +
			"hanging indent (bullets and numbers, a wrapped item, a number wider than the hanging " +
			"indent moving on to the next stop), a level tab stop, and the space and nothing suffixes",
		Pages: 1,
		Build: listNumberTabDocx,
	},
	{
		Name: "table-style",
		Desc: "tables formatted by table styles: a banded style with header/total-row, first-column " +
			"and band fills, header text colour, outer and inside borders and cell margins; and a " +
			"rules-only style whose header row has a thick bottom rule, with a right-aligned column",
		Pages: 1,
		Build: tableStyleDocx,
	},
	{
		Name: "keep-with-next",
		Desc: "Word's pagination controls, one case per page pair: a keepNext heading that " +
			"follows its paragraph to the next page, a paragraph with widow control off that " +
			"leaves one line behind, a keepLines paragraph that moves whole, a keepNext chain, " +
			"and a table whose header row repeats and whose cantSplit rows stay whole",
		Pages: 10,
		Build: keepWithNextDocx,
	},
	{
		Name:  "footnote",
		Desc:  "a footnote reference (superscript marker) with a parsed note",
		Pages: 1,
		Build: footnoteDocx,
	},
	{
		Name:  "run-props",
		Desc:  "strikethrough, superscript, highlight, and caps runs",
		Pages: 1,
		Build: runPropsDocx,
	},
	{
		Name: "fidelity",
		Desc: "tracked changes rendered final-state, invisible comment anchors, run shading, " +
			"an endnote marker, a list starting at 5, and a right-floated anchored image",
		Pages: 1,
		Build: fidelityDocx,
	},
	{
		Name: "outline",
		Desc: "headings that make a document outline: Heading 1/2 styles carrying w:outlineLvl, " +
			"a custom-named style with an outline level, a direct w:outlineLvl, a numbered heading, " +
			"a Heading-styled paragraph demoted to body text, and a heading in the page header",
		Pages: 2,
		Build: outlineDocx,
	},
	{
		Name: "links",
		Desc: "internal hyperlinks (w:anchor) to bookmarks on a heading, inside a paragraph, and " +
			"on the next page; an external hyperlink long enough to wrap; and a link to a missing bookmark",
		Pages: 2,
		Build: linksDocx,
	},
	{
		Name: "paragraph-frames",
		Desc: "paragraph borders and shading from styles (basedOn), docDefaults and direct " +
			"formatting: a grouped box with a left bar, a between border, a shaded notice, a " +
			"heading rule, shading-only paragraphs, a pct pattern, and dashed/double/dotted edges",
		Pages: 1,
		Build: paragraphFramesDocx,
	},
	{
		Name: "model-specimen",
		Desc: "a document CONSTRUCTED through the public pkg/docx model and serialized with " +
			"docx.Bytes — the writer-first consumer path — sampling styles, emphasis, shading, " +
			"a hyperlink, a footnote, a tracked change, a start-at-4 list, and a bordered table",
		Pages: 1,
		Build: modelSpecimenDocx,
	},
	{
		Name: "line-spacing",
		Desc: "Word line spacing: single, 1.15, 1.5 and double multiples, exact (tight and " +
			"loose), at-least, a 20pt run raising its line, Times and Courier metrics, and an " +
			"empty paragraph",
		Pages: 1,
		Build: lineSpacingDocx,
	},
	{
		Name: "narrow-cell",
		Desc: "tokens wider than a 2 cm table column (JSON, a UUID, a URL, a host name, a " +
			"long word) breaking at Word's punctuation opportunities, then between characters",
		Pages: 1,
		Build: narrowCellDocx,
	},
}

// lineSpacingDocx exercises each w:spacing line rule on wrapping 10pt Arial text.
// The paragraphs are unshaded on purpose: paragraph shading is a separate feature,
// and this golden should change only when line placement does.
func lineSpacingDocx() []byte {
	text := "The quick brown fox jumps over the lazy dog, and the lazy dog jumps right back over the quick brown fox to even the score."
	p := func(label, spacing, font, extraRun string) string {
		run := func(sz, t string) string {
			return `<w:r><w:rPr><w:rFonts w:ascii="` + font + `" w:hAnsi="` + font + `"/><w:sz w:val="` + sz + `"/></w:rPr>` +
				`<w:t xml:space="preserve">` + t + `</w:t></w:r>`
		}
		return `<w:p><w:pPr><w:spacing w:before="0" w:after="120" ` + spacing + `/></w:pPr>` +
			run("20", label+": ") + extraRun + run("20", text) + `</w:p>`
	}
	big := `<w:r><w:rPr><w:rFonts w:ascii="Arial" w:hAnsi="Arial"/><w:sz w:val="40"/></w:rPr><w:t xml:space="preserve">Big </w:t></w:r>`
	body := p("Single", `w:line="240" w:lineRule="auto"`, "Arial", "") +
		p("1.15", `w:line="276" w:lineRule="auto"`, "Arial", "") +
		p("1.5", `w:line="360" w:lineRule="auto"`, "Arial", "") +
		p("Double", `w:line="480" w:lineRule="auto"`, "Arial", "") +
		p("Exact 9pt", `w:line="180" w:lineRule="exact"`, "Arial", "") +
		p("Exact 18pt", `w:line="360" w:lineRule="exact"`, "Arial", "") +
		p("At least 18pt", `w:line="360" w:lineRule="atLeast"`, "Arial", "") +
		p("Mixed sizes", `w:line="240" w:lineRule="auto"`, "Arial", big) +
		p("Times New Roman", `w:line="240" w:lineRule="auto"`, "Times New Roman", "") +
		p("Courier New", `w:line="240" w:lineRule="auto"`, "Courier New", "") +
		`<w:p><w:pPr><w:spacing w:before="0" w:after="120"/></w:pPr></w:p>` +
		p("After an empty paragraph", `w:line="240" w:lineRule="auto"`, "Arial", "")
	return New().SetDocument(docOpen + body + docClose).Bytes()
}

// NarrowCellTokens are the cell texts of the narrow-cell fixture, one row each.
var NarrowCellTokens = []string{
	`{"newCheckout":true,"betaSearch":false,"variant":"b"}`,
	`[{"key":"/app.js","value":{"etag":"W/\"5f-fixture\"","size":95}}]`,
	"3f2b8c1e-9a4d-4e7b-b1c6-2d5e8f0a7c93",
	"https://www.shop.example/kontakt?ref=newsletter",
	"_hjSessionUser_3456789",
	"Datenschutzgrundverordnung",
}

// NarrowCellRightPt is the right edge, in points, of the narrow-cell fixture's
// column: the 1in left margin plus the 1134-twip (2 cm) grid column.
const NarrowCellRightPt = 72 + 1134.0/20

// narrowCellDocx is a fixed-layout one-column table 2 cm wide holding
// NarrowCellTokens, which Word wraps inside the cell rather than letting overflow.
func narrowCellDocx() []byte {
	esc := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	var rows strings.Builder
	for _, tok := range NarrowCellTokens {
		rows.WriteString(tblCell(`<w:tcW w:w="1134" w:type="dxa"/>`+cellBorders("333333"),
			`<w:p><w:pPr><w:spacing w:after="0"/></w:pPr><w:r><w:rPr><w:rFonts w:ascii="Arial" w:hAnsi="Arial"/>`+
				`<w:sz w:val="16"/></w:rPr><w:t xml:space="preserve">`+esc.Replace(tok)+`</w:t></w:r></w:p>`))
	}
	var b strings.Builder
	for _, cell := range strings.SplitAfter(rows.String(), "</w:tc>") {
		if cell != "" {
			b.WriteString("<w:tr>" + cell + "</w:tr>")
		}
	}
	tbl := `<w:tbl><w:tblPr><w:tblW w:w="1134" w:type="dxa"/><w:tblLayout w:type="fixed"/></w:tblPr>` +
		`<w:tblGrid><w:gridCol w:w="1134"/></w:tblGrid>` + b.String() + `</w:tbl>`
	return New().SetDocument(docOpen + tbl + docClose).Bytes()
}

const docOpen = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>`

// docOpenR is docOpen plus the officeDocument relationships namespace, needed by
// fixtures using r:id (hyperlinks, drawings).
const docOpenR = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><w:body>`

const docClose = `<w:sectPr><w:pgSz w:w="12240" w:h="15840"/><w:pgMar w:top="1440" w:bottom="1440" w:left="1440" w:right="1440"/></w:sectPr></w:body></w:document>`

// para wraps text in a paragraph with optional pStyle and jc.
func para(style, jc, text string) string {
	var pPr strings.Builder
	if style != "" || jc != "" {
		pPr.WriteString("<w:pPr>")
		if style != "" {
			pPr.WriteString(`<w:pStyle w:val="` + style + `"/>`)
		}
		if jc != "" {
			pPr.WriteString(`<w:jc w:val="` + jc + `"/>`)
		}
		pPr.WriteString("</w:pPr>")
	}
	return "<w:p>" + pPr.String() + `<w:r><w:t xml:space="preserve">` + text + "</w:t></w:r></w:p>"
}

// paraItalicUnderline builds a paragraph with a single run carrying italic +
// underline run properties, so a golden exercises the run-property mapping
// (w:i/w:u → italic + text-decoration:underline) end to end.
func paraItalicUnderline(text string) string {
	return "<w:p><w:r><w:rPr><w:i/><w:u w:val=\"single\"/></w:rPr>" +
		`<w:t xml:space="preserve">` + text + "</w:t></w:r></w:p>"
}

func paragraphDocx() []byte {
	body := para("", "", "The quick brown fox jumps over the lazy dog, and then the lazy dog jumps right back over the quick brown fox to even the score.")
	return New().SetDocument(docOpen + body + docClose).Bytes()
}

func justifyDocx() []byte {
	text := strings.Repeat("The quick brown fox jumps over the lazy dog. ", 4)
	body := para("", "both", text)
	return New().SetDocument(docOpen + body + docClose).Bytes()
}

func styledDocx() []byte {
	doc := docOpen +
		para("Heading1", "", "A Bold Heading") +
		para("", "", "Body text under the heading, set in the default Normal style with ordinary running prose that wraps as needed.") +
		para("", "", "A second body paragraph to show inter-paragraph spacing in action.") +
		paraItalicUnderline("This line is italic and underlined.") +
		docClose
	return New().SetDocument(doc).SetStyles(styledStyles).Bytes()
}

func multipageDocx() []byte {
	var b strings.Builder
	b.WriteString(docOpen)
	// Enough body text to spill onto a second Letter page (aim for ~1.5 pages), so
	// the pagination/parallel path stays exercised. 60 paragraphs: at Word's
	// single-line height for the 11pt default (12.65pt) the earlier 40 fit on one
	// page.
	line := "The quick brown fox jumps over the lazy dog. "
	for i := 0; i < 60; i++ {
		b.WriteString(para("", "", strings.Repeat(line, 2)))
	}
	b.WriteString(docClose)
	return New().SetDocument(b.String()).Bytes()
}

// styledStyles defines docDefaults plus a Normal style and a Heading1 style based
// on it (larger and bold), to exercise the basedOn cascade end to end.
const styledStyles = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:docDefaults>
    <w:rPrDefault><w:rPr><w:rFonts w:ascii="Calibri" w:hAnsi="Calibri"/><w:sz w:val="22"/></w:rPr></w:rPrDefault>
    <w:pPrDefault><w:pPr><w:spacing w:after="160"/></w:pPr></w:pPrDefault>
  </w:docDefaults>
  <w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/></w:style>
  <w:style w:type="paragraph" w:styleId="Heading1">
    <w:name w:val="heading 1"/>
    <w:basedOn w:val="Normal"/>
    <w:pPr><w:spacing w:before="240" w:after="0"/></w:pPr>
    <w:rPr><w:b/><w:sz w:val="32"/><w:color w:val="2E74B5"/></w:rPr>
  </w:style>
</w:styles>`

// cellBorders is a per-cell w:tcBorders fragment drawing a thin border on all four
// edges in the given RRGGBB color. Per-cell borders (unlike the table-level
// w:insideH/w:insideV, which this parser does not read) are honored, so the grid
// lines between cells actually render.
func cellBorders(color string) string {
	edge := func(side string) string {
		return `<w:` + side + ` w:val="single" w:sz="4" w:color="` + color + `"/>`
	}
	return `<w:tcBorders>` + edge("top") + edge("bottom") + edge("left") + edge("right") + `</w:tcBorders>`
}

// tblCell wraps cell content XML in a w:tc with optional tcPr (raw XML).
func tblCell(tcPr, content string) string {
	inner := ""
	if tcPr != "" {
		inner = "<w:tcPr>" + tcPr + "</w:tcPr>"
	}
	return "<w:tc>" + inner + content + "</w:tc>"
}

// tableDocx builds a 2x2 table: a shaded, header row over a body row, with a thin
// black grid drawn from per-cell borders (sz=4 eighths-of-a-point ≈ 0.5pt).
func tableDocx() []byte {
	tblPr := `<w:tblPr><w:tblW w:type="dxa" w:w="8000"/></w:tblPr>`
	grid := `<w:tblGrid><w:gridCol w:w="4000"/><w:gridCol w:w="4000"/></w:tblGrid>`
	hdr := cellBorders("000000") + `<w:shd w:fill="D9E2F3"/>`
	body := cellBorders("000000")
	row1 := "<w:tr>" +
		tblCell(hdr, para("", "", "Name")) +
		tblCell(hdr, para("", "", "Score")) + "</w:tr>"
	row2 := "<w:tr>" +
		tblCell(body, para("", "", "Alice")) +
		tblCell(body, para("", "", "42")) + "</w:tr>"
	tbl := "<w:tbl>" + tblPr + grid + row1 + row2 + "</w:tbl>"
	doc := docOpen + para("", "", "A table:") + tbl + docClose
	return New().SetDocument(doc).Bytes()
}

// tableSpansDocx builds a 3-column table where a header cell spans two rows (vMerge
// restart/continue) in column 0 and a body cell spans two columns (gridSpan) in row 2.
// Per-cell borders make the span geometry visible.
func tableSpansDocx() []byte {
	tblPr := `<w:tblPr><w:tblW w:type="dxa" w:w="8000"/></w:tblPr>`
	grid := `<w:tblGrid><w:gridCol w:w="2666"/><w:gridCol w:w="2667"/><w:gridCol w:w="2667"/></w:tblGrid>`
	bd := cellBorders("333333")
	// Row 1: a vMerge-restart cell in col 0, then two normal cells.
	row1 := "<w:tr>" +
		tblCell(bd+`<w:vMerge w:val="restart"/>`, para("", "", "Merged")) +
		tblCell(bd, para("", "", "B")) +
		tblCell(bd, para("", "", "C")) + "</w:tr>"
	// Row 2: the vMerge-continue cell (col 0, covered), then a gridSpan=2 cell.
	row2 := "<w:tr>" +
		tblCell(bd+`<w:vMerge w:val="continue"/>`, para("", "", "")) +
		tblCell(bd+`<w:gridSpan w:val="2"/>`, para("", "", "Spans two columns")) + "</w:tr>"
	tbl := "<w:tbl>" + tblPr + grid + row1 + row2 + "</w:tbl>"
	doc := docOpen + tbl + docClose
	return New().SetDocument(doc).Bytes()
}

// listItem wraps text in a paragraph carrying a w:numPr (numId + ilvl).
func listItem(numID, ilvl int, text string) string {
	return `<w:p><w:pPr><w:numPr><w:ilvl w:val="` + itoa(ilvl) + `"/><w:numId w:val="` + itoa(numID) + `"/></w:numPr></w:pPr>` +
		`<w:r><w:t xml:space="preserve">` + text + `</w:t></w:r></w:p>`
}

func listDocx() []byte {
	doc := docOpen +
		para("", "", "Ordered:") +
		listItem(1, 0, "First item") +
		listItem(1, 0, "Second item") +
		listItem(1, 0, "Third item") +
		para("", "", "Unordered:") +
		listItem(2, 0, "Bullet one") +
		listItem(2, 0, "Bullet two") +
		docClose
	return New().SetDocument(doc).SetNumbering(listNumbering).Bytes()
}

// listNumbering defines a decimal list (numId 1) and a bullet list (numId 2).
const listNumbering = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:numbering xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:abstractNum w:abstractNumId="0">
    <w:lvl w:ilvl="0"><w:numFmt w:val="decimal"/><w:lvlText w:val="%1."/></w:lvl>
  </w:abstractNum>
  <w:abstractNum w:abstractNumId="1">
    <w:lvl w:ilvl="0"><w:numFmt w:val="bullet"/><w:lvlText w:val="&#8226;"/></w:lvl>
  </w:abstractNum>
  <w:num w:numId="1"><w:abstractNumId w:val="0"/></w:num>
  <w:num w:numId="2"><w:abstractNumId w:val="1"/></w:num>
</w:numbering>`

// listNumberTabDocx exercises the tab after a list marker on a Letter page with
// 1in margins (a position of t twips from the margin sits at 72 + t/20 points).
// Every number docx_list_tab_test relies on is stated next to its level.
func listNumberTabDocx() []byte {
	lvl := func(fmtVal, text, suff, ppr string) string {
		s := ""
		if suff != "" {
			s = `<w:suff w:val="` + suff + `"/>`
		}
		return `<w:lvl w:ilvl="0"><w:start w:val="1"/><w:numFmt w:val="` + fmtVal + `"/>` + s +
			`<w:lvlText w:val="` + text + `"/><w:pPr>` + ppr + `</w:pPr></w:lvl>`
	}
	abs := func(id int, l string) string {
		return fmt.Sprintf(`<w:abstractNum w:abstractNumId="%d">%s</w:abstractNum><w:num w:numId="%d"><w:abstractNumId w:val="%d"/></w:num>`, id, l, id+1, id)
	}
	numbering := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:numbering xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">` +
		// numId 1: bullet, left 284 hanging 284: bullet at 72, text at 86.2.
		abs(0, lvl("bullet", "&#8226;", "", `<w:ind w:left="284" w:hanging="284"/>`)) +
		// numId 2: decimal, left 720 hanging 360: number at 90, text at 108 (wrapped lines too).
		abs(1, lvl("decimal", "%1.", "", `<w:ind w:left="720" w:hanging="360"/>`)) +
		// numId 3: decimal starting at 100, hanging 180: "100." is wider than the
		// hanging indent, so the tab passes the stop at 108 and goes to the next
		// default stop (every 720 from the margin), 144.
		strings.Replace(abs(2, lvl("decimal", "%1.", "", `<w:ind w:left="720" w:hanging="180"/>`)),
			`<w:start w:val="1"/>`, `<w:start w:val="100"/>`, 1) +
		// numId 4: a level tab stop at 1440 and no hanging indent: text at 144.
		abs(3, lvl("decimal", "%1)", "tab", `<w:tabs><w:tab w:val="num" w:pos="1440"/></w:tabs><w:ind w:left="0"/>`)) +
		// numId 5: suffix space; numId 6: suffix nothing.
		abs(4, lvl("decimal", "%1.", "space", `<w:ind w:left="720" w:hanging="360"/>`)) +
		abs(5, lvl("decimal", "(%1)", "nothing", `<w:ind w:left="720" w:hanging="360"/>`)) +
		`</w:numbering>`
	doc := docOpen +
		listItem(1, 0, "Bullet text on the hanging indent") +
		listItem(1, 0, "Second bullet") +
		listItem(2, 0, "Numbered item whose text is long enough to wrap onto a second line, which "+
			"starts at the left indent exactly where the first line's text after the number starts.") +
		listItem(3, 0, "Wide number") +
		listItem(4, 0, "Level tab stop") +
		listItem(5, 0, "Space after the number") +
		listItem(6, 0, "Nothing after the number") +
		docClose
	return New().SetDocument(doc).SetNumbering(numbering).Bytes()
}

const relHyperlink = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink"
const relImage = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/image"

// Hyperlink fixture colours: the Hyperlink character style's, and an
// in-document link's own direct formatting.
var (
	LinkStyleBlue = color.RGBA{R: 0x05, G: 0x63, B: 0xC1, A: 0xFF}
	LinkOwnNavy   = color.RGBA{R: 0x14, G: 0x34, B: 0x66, A: 0xFF}
)

const hyperlinkStyles = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
<w:style w:type="character" w:styleId="Hyperlink"><w:name w:val="Hyperlink"/>
<w:rPr><w:color w:val="0563C1"/><w:u w:val="single"/></w:rPr></w:style>
</w:styles>`

func hyperlinkDocx() []byte {
	p := `<w:p>` +
		`<w:r><w:t xml:space="preserve">Visit </w:t></w:r>` +
		`<w:hyperlink r:id="rId5"><w:r><w:t>the project</w:t></w:r></w:hyperlink>` +
		`<w:r><w:t xml:space="preserve"> for more.</w:t></w:r>` +
		`</w:p>` +
		`<w:p><w:r><w:t xml:space="preserve">Styled: </w:t></w:r>` +
		`<w:hyperlink r:id="rId5"><w:r><w:rPr><w:rStyle w:val="Hyperlink"/></w:rPr><w:t>blue and underlined</w:t></w:r></w:hyperlink></w:p>` +
		`<w:p><w:bookmarkStart w:id="0" w:name="target"/><w:r><w:t xml:space="preserve">Own formatting: </w:t></w:r><w:bookmarkEnd w:id="0"/>` +
		`<w:hyperlink w:anchor="target"><w:r><w:rPr><w:i/><w:color w:val="143466"/></w:rPr><w:t>italic navy, no underline</w:t></w:r></w:hyperlink></w:p>`
	doc := docOpenR + p + docClose
	return New().SetDocument(doc).SetStyles(hyperlinkStyles).
		AddRel("rId5", relHyperlink, "https://example.com/", "External").
		Bytes()
}

func imageDocx() []byte {
	p := `<w:p><w:r><w:drawing>` +
		`<wp:inline xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing">` +
		`<wp:extent cx="1828800" cy="914400"/>` +
		`<a:graphic xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><a:graphicData>` +
		`<pic:pic xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture">` +
		`<pic:blipFill><a:blip r:embed="rId7"/></pic:blipFill>` +
		`</pic:pic></a:graphicData></a:graphic></wp:inline>` +
		`</w:drawing></w:r></w:p>`
	doc := docOpenR + para("", "", "An embedded image:") + p + docClose
	return New().SetDocument(doc).
		AddMedia("media/image1.png", tinyPNG(96, 48)).
		AddRel("rId7", relImage, "media/image1.png", "").
		Bytes()
}

// inlinePicture is an inline w:drawing of cx×cy EMU showing relationship rel.
func inlinePicture(rel string, cx, cy int) string {
	return `<w:p><w:r><w:drawing>` +
		`<wp:inline xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing">` +
		`<wp:extent cx="` + itoa(cx) + `" cy="` + itoa(cy) + `"/>` +
		`<a:graphic xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><a:graphicData>` +
		`<pic:pic xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture">` +
		`<pic:blipFill><a:blip r:embed="` + rel + `"/></pic:blipFill>` +
		`</pic:pic></a:graphicData></a:graphic></wp:inline>` +
		`</w:drawing></w:r></w:p>`
}

// brokenImageDocx carries a 3in×1.5in picture whose JPEG bytes are truncated,
// the shape a report generator's stand-in file takes. (A relationship to a
// missing part is covered outside Core: the writer rejects such a package, so it
// cannot take part in the save-cycle tests that range over Core.)
func brokenImageDocx() []byte {
	doc := docOpenR +
		para("", "", "A picture whose bytes do not decode:") + inlinePicture("rId7", 2743200, 1371600) +
		para("", "", "Text after the picture.") +
		docClose
	return New().SetDocument(doc).
		AddMedia("media/image1.jpeg", []byte{0xFF, 0xD8, 0xFF, 0xE0, 0, 0x10, 'J', 'F', 'I', 'F', 0}).
		AddRel("rId7", relImage, "media/image1.jpeg", "").
		Bytes()
}

// MissingImagePartDocx is a 2in×1in picture whose relationship targets a media
// part the package lacks. It is not in Core (see brokenImageDocx).
func MissingImagePartDocx() []byte {
	doc := docOpenR + inlinePicture("rId8", 1828800, 914400) + docClose
	return New().SetDocument(doc).AddRel("rId8", relImage, "media/missing.png", "").Bytes()
}

// tinyPNG builds a solid-color PNG of the given pixel size for image fixtures.

// tinyPNG builds a solid blue PNG of the given pixel size for image fixtures.
func tinyPNG(w, h int) []byte {
	return solidPNG(w, h, color.RGBA{R: 0x33, G: 0x88, B: 0xCC, A: 0xFF})
}

// solidPNG builds a PNG of the given pixel size filled with one colour.
func solidPNG(w, h int, fill color.RGBA) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, fill)
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

const ctHeader = "application/vnd.openxmlformats-officedocument.wordprocessingml.header+xml"
const ctFooter = "application/vnd.openxmlformats-officedocument.wordprocessingml.footer+xml"
const ctFootnotes = "application/vnd.openxmlformats-officedocument.wordprocessingml.footnotes+xml"
const relHeader = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/header"
const relFooter = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/footer"
const relFootnotes = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/footnotes"

// docCloseHF is docClose with header/footer references in the section.
const docCloseHF = `<w:sectPr>` +
	`<w:headerReference w:type="default" r:id="rId10"/>` +
	`<w:footerReference w:type="default" r:id="rId11"/>` +
	`<w:pgSz w:w="12240" w:h="15840"/>` +
	`<w:pgMar w:top="1440" w:bottom="1440" w:left="1440" w:right="1440" w:header="720" w:footer="720"/>` +
	`</w:sectPr></w:body></w:document>`

func headerFooterDocx() []byte {
	doc := docOpenR +
		para("", "", "Body text between a header and a footer.") +
		docCloseHF
	hdr := `<?xml version="1.0"?><w:hdr xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">` +
		para("", "center", "DOCUMENT HEADER") + `</w:hdr>`
	ftr := `<?xml version="1.0"?><w:ftr xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">` +
		para("", "center", "Page footer") + `</w:ftr>`
	return New().SetDocument(doc).
		AddPart("header1.xml", ctHeader, hdr).
		AddPart("footer1.xml", ctFooter, ftr).
		AddRel("rId10", relHeader, "header1.xml", "").
		AddRel("rId11", relFooter, "footer1.xml", "").
		Bytes()
}

// Header-image fixture colours: one per part, so a test can tell which image
// landed where (the old bug painted the body's image in the header).
var (
	HeaderImageBody   = color.RGBA{R: 0x33, G: 0x88, B: 0xCC, A: 0xFF} // blue
	HeaderImageHeader = color.RGBA{R: 0xCC, G: 0x22, B: 0x22, A: 0xFF} // red
	HeaderImageFooter = color.RGBA{R: 0x22, G: 0x99, B: 0x33, A: 0xFF} // green
)

// inlineDrawing is a wp:inline picture run referencing relID at cx x cy EMU.
func inlineDrawing(relID string, cx, cy int) string {
	return `<w:r><w:drawing>` +
		`<wp:inline xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing">` +
		`<wp:extent cx="` + itoa(cx) + `" cy="` + itoa(cy) + `"/>` +
		`<a:graphic xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><a:graphicData>` +
		`<pic:pic xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture">` +
		`<pic:blipFill><a:blip r:embed="` + relID + `"/></pic:blipFill>` +
		`</pic:pic></a:graphicData></a:graphic></wp:inline>` +
		`</w:drawing></w:r>`
}

// headerImageDocx puts a logo-style image in the header (right-aligned, like a
// letterhead) and one in the footer, each referenced through its part's own
// relationships. The header reuses the body image's id rId7 for a different
// image, and the footer's rId1 has no counterpart in the document rels, so a
// renderer resolving them against the document rels paints the wrong image
// in the header and nothing in the footer.
func headerImageDocx() []byte {
	const hfOpen = ` xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"` +
		` xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">`
	doc := docOpenR +
		para("", "", "Body text with its own image (rId7 in the document rels):") +
		`<w:p>` + inlineDrawing("rId7", 914400, 457200) + `</w:p>` +
		docCloseHF
	hdr := `<?xml version="1.0"?><w:hdr` + hfOpen +
		`<w:p><w:pPr><w:jc w:val="right"/></w:pPr>` + inlineDrawing("rId7", 1371600, 365760) + `</w:p></w:hdr>`
	ftr := `<?xml version="1.0"?><w:ftr` + hfOpen +
		`<w:p><w:pPr><w:jc w:val="center"/></w:pPr>` + inlineDrawing("rId1", 731520, 182880) + `</w:p></w:ftr>`
	return New().SetDocument(doc).
		AddMedia("media/image1.png", solidPNG(96, 48, HeaderImageBody)).
		AddMedia("media/logo.png", solidPNG(150, 40, HeaderImageHeader)).
		AddMedia("media/footer.png", solidPNG(80, 20, HeaderImageFooter)).
		AddRel("rId7", relImage, "media/image1.png", "").
		AddPart("header1.xml", ctHeader, hdr).
		AddPart("footer1.xml", ctFooter, ftr).
		AddPartRel("header1.xml", "rId7", relImage, "media/logo.png", "").
		AddPartRel("footer1.xml", "rId1", relImage, "media/footer.png", "").
		AddRel("rId10", relHeader, "header1.xml", "").
		AddRel("rId11", relFooter, "footer1.xml", "").
		Bytes()
}

// pageFieldsDocx exercises page-number fields end to end. Every stored result is
// a stale "9", so a page showing 9 shows the stored result rather than the
// recomputed number. The body's own PAGE field and the DATE field keep their
// stored results (no page is known for the body; DATE is not recomputed).
func pageFieldsDocx() []byte {
	fld := func(code, rPr string, result ...string) string {
		run := func(inner string) string { return `<w:r><w:rPr>` + rPr + `</w:rPr>` + inner + `</w:r>` }
		out := run(`<w:fldChar w:fldCharType="begin"/>`) +
			run(`<w:instrText xml:space="preserve">`+code+`</w:instrText>`) +
			run(`<w:fldChar w:fldCharType="separate"/>`)
		for _, r := range result {
			out += run(`<w:t>` + r + `</w:t>`)
		}
		return out + run(`<w:fldChar w:fldCharType="end"/>`)
	}
	pageBreak := `<w:p><w:r><w:br w:type="page"/></w:r></w:p>`
	body := para("", "", "Page one. The footer below counts this page and the total.") + pageBreak +
		para("", "", "Page two.") + pageBreak +
		`<w:p><w:r><w:t xml:space="preserve">Page three. A PAGE field in the body keeps its stored result: </w:t></w:r>` +
		fld(" PAGE ", "", "9") + `</w:p>`
	hdr := `<?xml version="1.0"?><w:hdr xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">` +
		`<w:p><w:pPr><w:jc w:val="center"/></w:pPr><w:r><w:t xml:space="preserve">Chapter </w:t></w:r>` +
		`<w:fldSimple w:instr=" PAGE \* ROMAN \* MERGEFORMAT "><w:r><w:t>IX</w:t></w:r></w:fldSimple></w:p></w:hdr>`
	ftr := `<?xml version="1.0"?><w:ftr xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">` +
		`<w:p><w:pPr><w:jc w:val="center"/></w:pPr><w:r><w:t xml:space="preserve">Page </w:t></w:r>` +
		fld(" PAGE ", "<w:b/>", "9") + `<w:r><w:t xml:space="preserve"> of </w:t></w:r>` +
		fld(" NUMPAGES \\* Arabic ", `<w:color w:val="C00000"/>`, "9", "9") +
		`<w:r><w:t xml:space="preserve"> · printed </w:t></w:r>` + fld(" DATE ", "", "2 December 2026") +
		`</w:p></w:ftr>`
	return New().SetDocument(docOpenR+body+docCloseHF).
		AddPart("header1.xml", ctHeader, hdr).
		AddPart("footer1.xml", ctFooter, ftr).
		AddRel("rId10", relHeader, "header1.xml", "").
		AddRel("rId11", relFooter, "footer1.xml", "").
		Bytes()
}

// tabStopsDocx exercises DOCX tab stops end to end on a Letter page (1in margins,
// so a stop at pos twips sits at 72 + pos/20 points). Every number the
// docx_tabs_test assertions rely on is stated next to the paragraph.
func tabStopsDocx() []byte {
	tabs := func(stops ...string) string { return "<w:tabs>" + strings.Join(stops, "") + "</w:tabs>" }
	tab := func(val string, pos int, leader string) string {
		l := ""
		if leader != "" {
			l = ` w:leader="` + leader + `"`
		}
		return fmt.Sprintf(`<w:tab w:val="%s"%s w:pos="%d"/>`, val, l, pos)
	}
	p := func(pPr, text string) string {
		return "<w:p><w:pPr>" + pPr + `</w:pPr><w:r><w:t xml:space="preserve">` +
			strings.ReplaceAll(text, "\t", `</w:t><w:tab/><w:t xml:space="preserve">`) + "</w:t></w:r></w:p>"
	}
	body := docOpen +
		// Left at 1440 (144pt), center at 4680 (306pt), right at 9360 (540pt, the margin).
		p(tabs(tab("left", 1440, ""), tab("center", 4680, ""), tab("right", 9360, "")), "Name\tleft-aligned\tCentered title\tRight at margin") +
		// The TOC style brings a stop at 2880 and a dotted right stop at 9360; the
		// paragraph clears 2880, so the tab runs the dots to the margin.
		p(`<w:pStyle w:val="TOC1"/>`+tabs(tab("clear", 2880, "")), "1. Introduction\t3") +
		p(`<w:pStyle w:val="TOC1"/>`+tabs(tab("clear", 2880, "")), "2. A much longer chapter title\t17") +
		// Decimal at 4320 (288pt): both separators line up there.
		p(tabs(tab("decimal", 4320, "")), "Net\t1234.50") +
		p(tabs(tab("decimal", 4320, "")), "Tax\t7.25") +
		// No custom stops, left indent 720 (36pt), default stops every 708 from the
		// margin: 708 is left of the indent, so the tabs land at 1416 and 2124.
		p(`<w:ind w:left="720"/>`, "a\tb\tc") +
		// Hanging indent: left 2160, hanging 1440. The first line starts at 720 and
		// its tab stops at the left indent, 2160 (180pt), where the wrapped lines start.
		p(`<w:ind w:left="2160" w:hanging="1440"/>`, "Label:\tA hanging paragraph whose text after the tab starts at the left indent, "+
			"so that every wrapped line lines up under its first word.") +
		// Justified: the text after the tab stretches; "Term" and the tab do not move.
		p(`<w:jc w:val="both"/>`+tabs(tab("left", 1440, "")), "Term\tThe definition is justified from the tab stop to the "+
			"right margin, and only its own spaces stretch, never the space the tab leaves.") +
		docClose
	styles := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">` +
		`<w:style w:type="paragraph" w:styleId="TOC1"><w:name w:val="toc 1"/><w:pPr>` +
		tabs(tab("left", 2880, ""), tab("right", 9360, "dot")) + `</w:pPr></w:style></w:styles>`
	settings := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:settings xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:defaultTabStop w:val="708"/></w:settings>`
	return New().SetDocument(body).SetStyles(styles).
		AddPart("settings.xml", "application/vnd.openxmlformats-officedocument.wordprocessingml.settings+xml", settings).
		AddRel("rId20", "http://schemas.openxmlformats.org/officeDocument/2006/relationships/settings", "settings.xml", "").
		Bytes()
}

// Keep-with-next fixture colours, one per case, so a test can tell which page
// each case's text landed on.
var (
	KeepHeading   = color.RGBA{R: 0xCC, G: 0x22, B: 0x22, A: 0xFF} // keepNext heading
	KeepNoWidow   = color.RGBA{R: 0x22, G: 0x99, B: 0x33, A: 0xFF} // widowControl off
	KeepLinesPara = color.RGBA{R: 0x22, G: 0x55, B: 0xCC, A: 0xFF} // keepLines
	KeepChain     = color.RGBA{R: 0x88, G: 0x22, B: 0xAA, A: 0xFF} // keepNext chain
	KeepTblHeader = color.RGBA{R: 0xDD, G: 0x77, B: 0x00, A: 0xFF} // repeated header row
)

// keepLine is a paragraph of 12pt exact lines (a "|" in text breaks the line),
// optionally starting a page, with extra pPr and a text colour (nil = black).
func keepLine(text, pPr string, pageBreak bool, c *color.RGBA) string {
	rPr := ""
	if c != nil {
		rPr = `<w:rPr><w:b/><w:color w:val="` + hexRGB(*c) + `"/></w:rPr>`
	}
	var runs []string
	for _, l := range strings.Split(text, "|") {
		runs = append(runs, `<w:r>`+rPr+`<w:t xml:space="preserve">`+l+`</w:t></w:r>`)
	}
	pb := ""
	if pageBreak {
		pb = `<w:pageBreakBefore/>`
	}
	return `<w:p><w:pPr>` + pb + pPr + `<w:spacing w:after="0" w:line="240" w:lineRule="exact"/></w:pPr>` +
		strings.Join(runs, `<w:r><w:br/></w:r>`) + `</w:p>`
}

// hexRGB is c as an OOXML RRGGBB value.
func hexRGB(c color.RGBA) string {
	return strings.ToUpper(strconv.FormatUint(uint64(c.R)<<16|uint64(c.G)<<8|uint64(c.B)|1<<24, 16))[1:]
}

// keepWithNextDocx lays each case out on a fresh page (Letter, 1in margins: 54
// lines of 12pt) after enough filler lines to leave its paragraph a few lines at
// the page foot, exactly as the WordCraft probe the expected pages came from:
//   - 52 lines of filler, then a keepNext heading and a 6-line paragraph: one line
//     would be left for the paragraph, too few, so the heading moves with it;
//   - 53 lines, then a 6-line paragraph with widow control off: one line stays;
//   - 50 lines, then a 6-line keepLines paragraph: it moves whole;
//   - 51 lines, then two keepNext headings and a 6-line paragraph: the chain moves;
//   - 43 lines, then a table of a header row and three 4-line cantSplit rows: the
//     third row, which could otherwise split two lines and two, moves whole to the
//     next page under the repeated header row.
func keepWithNextDocx() []byte {
	fill := func(name string, n int) string {
		out := keepLine(name+" filler 1", "", true, nil)
		for i := 2; i <= n; i++ {
			out += keepLine(name+" filler "+itoa(i), "", false, nil)
		}
		return out
	}
	six := func(name string) string {
		var l []string
		for i := 1; i <= 6; i++ {
			l = append(l, name+" line "+itoa(i))
		}
		return strings.Join(l, "|")
	}
	const kn = `<w:keepNext/>`
	h, nw, kl, ch, th := KeepHeading, KeepNoWidow, KeepLinesPara, KeepChain, KeepTblHeader
	cell := func(text string, c *color.RGBA) string {
		return `<w:tc><w:tcPr><w:tcW w:w="4680" w:type="dxa"/></w:tcPr>` + keepLine(text, "", false, c) + `</w:tc>`
	}
	row := func(trPr, a, b string, c *color.RGBA) string {
		return `<w:tr><w:trPr>` + trPr + `</w:trPr>` + cell(a, c) + cell(b, c) + `</w:tr>`
	}
	table := `<w:tbl><w:tblPr><w:tblW w:w="9360" w:type="dxa"/><w:tblLayout w:type="fixed"/></w:tblPr>` +
		`<w:tblGrid><w:gridCol w:w="4680"/><w:gridCol w:w="4680"/></w:tblGrid>` +
		row(`<w:tblHeader/>`, "Header A", "Header B", &th) +
		row(`<w:cantSplit/>`, "row 1|second|third|fourth", "row 1 B", nil) +
		row(`<w:cantSplit/>`, "row 2|second|third|fourth", "row 2 B", nil) +
		row(`<w:cantSplit/>`, "row 3|second|third|fourth", "row 3 B", nil) +
		`</w:tbl>`
	body := fill("A", 52) + keepLine("A heading", kn, false, &h) + keepLine(six("A para"), "", false, nil) +
		fill("D", 53) + keepLine(six("D para"), `<w:widowControl w:val="0"/>`, false, &nw) +
		fill("E", 50) + keepLine(six("E para"), `<w:keepLines/>`, false, &kl) +
		fill("G", 51) + keepLine("G heading 1", kn, false, &ch) + keepLine("G heading 2", kn, false, &ch) +
		keepLine(six("G para"), "", false, nil) +
		fill("T", 43) + table
	doc := docOpenR + body + docClose
	return New().SetDocument(doc).SetStyles(keepStyles).Bytes()
}

// keepStyles gives the keep-with-next fixture a 10pt default run and no
// paragraph spacing, so its line count per page is exact.
const keepStyles = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
<w:docDefaults><w:rPrDefault><w:rPr><w:sz w:val="20"/></w:rPr></w:rPrDefault></w:docDefaults>
<w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/></w:style>
</w:styles>`

func footnoteDocx() []byte {
	p := `<w:p><w:r><w:t xml:space="preserve">A claim needing a citation</w:t></w:r>` +
		`<w:r><w:rPr><w:vertAlign w:val="superscript"/></w:rPr><w:footnoteReference w:id="2"/></w:r></w:p>`
	doc := docOpenR + p + docClose
	notes := `<?xml version="1.0"?><w:footnotes xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">` +
		`<w:footnote w:id="2">` + para("", "", "The supporting citation.") + `</w:footnote>` +
		`</w:footnotes>`
	return New().SetDocument(doc).
		AddPart("footnotes.xml", ctFootnotes, notes).
		AddRel("rId12", relFootnotes, "footnotes.xml", "").
		Bytes()
}

// runRPr builds a run with a raw w:rPr XML fragment and text.
func runRPr(rPr, text string) string {
	return `<w:r><w:rPr>` + rPr + `</w:rPr><w:t xml:space="preserve">` + text + `</w:t></w:r>`
}

const ctEndnotes = "application/vnd.openxmlformats-officedocument.wordprocessingml.endnotes+xml"
const ctComments = "application/vnd.openxmlformats-officedocument.wordprocessingml.comments+xml"
const relEndnotes = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/endnotes"
const relComments = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/comments"

// fidelityDocx exercises the reader-fidelity vocabulary end to end: a tracked
// insertion renders, a tracked deletion does not (final-state), comment range
// markers and the reference run are invisible, a run carries w:shd shading, an
// endnote reference shows a superscript marker, an ordered list starts at 5 via
// w:startOverride, and an anchored square-wrap image floats right with the
// following text wrapping beside it.
func fidelityDocx() []byte {
	revisions := `<w:p>` +
		`<w:r><w:t xml:space="preserve">Tracked changes: kept </w:t></w:r>` +
		`<w:ins w:id="1" w:author="Ada" w:date="2026-07-01T00:00:00Z"><w:r><w:t xml:space="preserve">inserted </w:t></w:r></w:ins>` +
		`<w:del w:id="2" w:author="Ada" w:date="2026-07-01T00:00:00Z"><w:r><w:delText xml:space="preserve">DELETED </w:delText></w:r></w:del>` +
		`<w:r><w:t>final.</w:t></w:r>` +
		`</w:p>`
	comments := `<w:p>` +
		`<w:commentRangeStart w:id="3"/>` +
		`<w:r><w:t xml:space="preserve">Commented text reads clean</w:t></w:r>` +
		`<w:commentRangeEnd w:id="3"/>` +
		`<w:r><w:commentReference w:id="3"/></w:r>` +
		`<w:r><w:t xml:space="preserve"> — no anchor artifacts.</w:t></w:r>` +
		`</w:p>`
	shdAndEndnote := `<w:p>` +
		runRPr(`<w:shd w:val="clear" w:fill="FFF2A8"/>`, "shaded run") +
		`<w:r><w:t xml:space="preserve"> and an endnote</w:t></w:r>` +
		`<w:r><w:endnoteReference w:id="1"/></w:r>` +
		`</w:p>`
	listItem := func(text string) string {
		return `<w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="7"/></w:numPr></w:pPr>` +
			`<w:r><w:t xml:space="preserve">` + text + `</w:t></w:r></w:p>`
	}
	floated := `<w:p><w:r><w:drawing>` +
		`<wp:anchor xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing">` +
		`<wp:extent cx="1371600" cy="914400"/>` +
		`<wp:positionH relativeFrom="margin"><wp:align>right</wp:align></wp:positionH>` +
		`<wp:wrapSquare wrapText="bothSides"/>` +
		`<wp:docPr id="1" name="floater" descr="a floated image"/>` +
		`<a:graphic xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><a:graphicData>` +
		`<pic:pic xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture">` +
		`<pic:blipFill><a:blip r:embed="rId7"/></pic:blipFill>` +
		`</pic:pic></a:graphicData></a:graphic></wp:anchor>` +
		`</w:drawing></w:r>` +
		`<w:r><w:t xml:space="preserve">` + strings.Repeat("Text wraps beside the floated image. ", 6) + `</w:t></w:r>` +
		`</w:p>`

	doc := docOpenR + revisions + comments + shdAndEndnote +
		listItem("List starts at five") + listItem("and continues at six") +
		floated + docClose

	numbering := `<?xml version="1.0"?><w:numbering xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">` +
		`<w:abstractNum w:abstractNumId="0"><w:lvl w:ilvl="0"><w:start w:val="1"/><w:numFmt w:val="decimal"/><w:lvlText w:val="%1."/></w:lvl></w:abstractNum>` +
		`<w:num w:numId="7"><w:abstractNumId w:val="0"/><w:lvlOverride w:ilvl="0"><w:startOverride w:val="5"/></w:lvlOverride></w:num>` +
		`</w:numbering>`
	endnotes := `<?xml version="1.0"?><w:endnotes xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">` +
		`<w:endnote w:id="1">` + para("", "", "The endnote body.") + `</w:endnote>` +
		`</w:endnotes>`
	commentsPart := `<?xml version="1.0"?><w:comments xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">` +
		`<w:comment w:id="3" w:author="Reviewer">` + para("", "", "An invisible comment.") + `</w:comment>` +
		`</w:comments>`

	return New().SetDocument(doc).
		SetNumbering(numbering).
		AddMedia("media/image1.png", tinyPNG(108, 72)).
		AddRel("rId7", relImage, "media/image1.png", "").
		AddPart("endnotes.xml", ctEndnotes, endnotes).
		AddPart("comments.xml", ctComments, commentsPart).
		AddRel("rId13", relEndnotes, "endnotes.xml", "").
		AddRel("rId14", relComments, "comments.xml", "").
		Bytes()
}

func runPropsDocx() []byte {
	p := `<w:p>` +
		runRPr(`<w:strike/>`, "struck ") +
		`<w:r><w:t xml:space="preserve">normal E=mc</w:t></w:r>` +
		runRPr(`<w:vertAlign w:val="superscript"/>`, "2") +
		runRPr(`<w:highlight w:val="yellow"/>`, " highlighted ") +
		runRPr(`<w:caps/>`, "small caps") +
		`</w:p>`
	doc := docOpen + p + docClose
	return New().SetDocument(doc).Bytes()
}

// outlineDocx exercises every source of a DOCX outline level. The header holds a
// Heading 1 paragraph too: it repeats on every page and must not become a bookmark.
func outlineDocx() []byte {
	pPr := func(inner string) string { return "<w:pPr>" + inner + "</w:pPr>" }
	p := func(props, text string) string {
		return "<w:p>" + props + `<w:r><w:t xml:space="preserve">` + text + "</w:t></w:r></w:p>"
	}
	doc := docOpenR +
		p(pPr(`<w:pStyle w:val="Heading1"/>`), "Einleitung") +
		p("", "Body text under the first chapter.") +
		p(pPr(`<w:pStyle w:val="Heading2"/>`), "Scope &amp; method") +
		p(pPr(`<w:pStyle w:val="Kapitel"/>`), "A chapter in a custom style") +
		p(pPr(`<w:pStyle w:val="Heading2"/><w:numPr><w:ilvl w:val="0"/><w:numId w:val="1"/></w:numPr>`), "A numbered section") +
		p(pPr(`<w:outlineLvl w:val="2"/>`), "Direct level three") +
		p(pPr(`<w:pStyle w:val="Heading2"/><w:outlineLvl w:val="9"/>`), "Styled like a heading, but body text") +
		`<w:p><w:r><w:br w:type="page"/></w:r></w:p>` +
		p(pPr(`<w:pStyle w:val="Heading1"/>`), "Anhang") +
		p("", "The appendix starts on the second page.") +
		docCloseHF
	hdr := `<?xml version="1.0"?><w:hdr xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">` +
		p(pPr(`<w:pStyle w:val="Heading1"/>`), "Running header") + `</w:hdr>`
	ftr := `<?xml version="1.0"?><w:ftr xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">` +
		p("", "Footer") + `</w:ftr>`
	return New().SetDocument(doc).SetStyles(outlineStyles).SetNumbering(listNumbering).
		AddPart("header1.xml", ctHeader, hdr).
		AddPart("footer1.xml", ctFooter, ftr).
		AddRel("rId10", relHeader, "header1.xml", "").
		AddRel("rId11", relFooter, "footer1.xml", "").
		Bytes()
}

// outlineStyles gives the Heading styles the w:outlineLvl Word writes for them,
// and adds "Kapitel", a custom style whose only heading trait is its outline level.
const outlineStyles = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/></w:style>
  <w:style w:type="paragraph" w:styleId="Heading1">
    <w:name w:val="heading 1"/><w:basedOn w:val="Normal"/>
    <w:pPr><w:spacing w:before="240" w:after="120"/><w:outlineLvl w:val="0"/></w:pPr>
    <w:rPr><w:b/><w:sz w:val="32"/></w:rPr>
  </w:style>
  <w:style w:type="paragraph" w:styleId="Heading2">
    <w:name w:val="heading 2"/><w:basedOn w:val="Normal"/>
    <w:pPr><w:spacing w:before="200" w:after="80"/><w:outlineLvl w:val="1"/></w:pPr>
    <w:rPr><w:b/><w:sz w:val="26"/></w:rPr>
  </w:style>
  <w:style w:type="paragraph" w:styleId="Kapitel">
    <w:name w:val="Kapitel"/><w:basedOn w:val="Normal"/>
    <w:pPr><w:outlineLvl w:val="0"/></w:pPr>
    <w:rPr><w:i/><w:sz w:val="28"/></w:rPr>
  </w:style>
</w:styles>`

// linksDocx is the link-annotation fixture: every way a DOCX link is written —
// an internal w:anchor to a bookmark (on a heading, in mid-paragraph, on a later
// page), an external r:id link that wraps over two lines, and an anchor naming no
// bookmark, which must render as plain link text with no annotation.
func linksDocx() []byte {
	r := func(text string) string { return `<w:r><w:t xml:space="preserve">` + text + "</w:t></w:r>" }
	anchor := func(name, text string) string {
		return `<w:hyperlink w:anchor="` + name + `">` + r(text) + "</w:hyperlink>"
	}
	mark := func(id, name string) string { return `<w:bookmarkStart w:id="` + id + `" w:name="` + name + `"/>` }
	end := func(id string) string { return `<w:bookmarkEnd w:id="` + id + `"/>` }
	doc := docOpenR +
		`<w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr>` + mark("0", "_Toc1") + r("Ergebnis") + end("0") + `</w:p>` +
		"<w:p>" + r("See ") + anchor("_Ref_A5", "Anhang A.5") + r(", the ") + anchor("satz", "marked sentence") +
		r(" and ") + anchor("fehlt", "a missing bookmark") + r(".") + "</w:p>" +
		"<w:p>" + r("Read the ") + `<w:hyperlink r:id="rId20">` + r("guidance published by the data protection authority, which is long enough to wrap onto a second line") + "</w:hyperlink>" + r(".") + "</w:p>" +
		"<w:p>" + r("Some text before ") + mark("1", "satz") + r("the marked sentence") + end("1") + r(" in the middle of a paragraph.") + "</w:p>" +
		`<w:p><w:r><w:br w:type="page"/></w:r></w:p>` +
		`<w:p><w:pPr><w:pStyle w:val="Heading2"/></w:pPr>` + mark("2", "_Ref_A5") + r("Anhang A.5") + end("2") + `</w:p>` +
		"<w:p>" + r("Back to the ") + anchor("_Toc1", "result") + r(".") + "</w:p>" +
		docClose
	return New().SetDocument(doc).SetStyles(outlineStyles).
		AddRel("rId20", relHyperlink, "https://www.bfdi.bund.de/DE/Home/home_node.html", "External").
		Bytes()
}

// Negative-indent fixture colours, one per paragraph, so a test can find each
// paragraph's ink and check how far into the margin it reaches. The page is
// Letter with 1in margins; each paragraph sits half an inch or more past one.
var (
	NegIndentLeft    = color.RGBA{R: 0xCC, G: 0x22, B: 0x22, A: 0xFF} // w:left=-720: starts 0.5in from the page edge
	NegIndentHanging = color.RGBA{R: 0x22, G: 0x99, B: 0x33, A: 0xFF} // w:left=0 w:hanging=1080: first line 0.25in from the edge
	NegIndentRight   = color.RGBA{R: 0x88, G: 0x22, B: 0xAA, A: 0xFF} // jc=right w:right=-1080: ends 0.25in from the edge
	NegIndentHeader  = color.RGBA{R: 0x22, G: 0x55, B: 0xCC, A: 0xFF} // header jc=right w:right=-720: ends 0.5in from the edge
)

// indPara is a paragraph of bold 20pt text in colour c with the given w:ind
// attributes and justification.
func indPara(c color.RGBA, ind, jc, text string) string {
	hex := strings.ToUpper(strconv.FormatUint(uint64(c.R)<<16|uint64(c.G)<<8|uint64(c.B), 16))
	for len(hex) < 6 {
		hex = "0" + hex
	}
	ppr := `<w:pPr><w:spacing w:after="200"/>`
	if jc != "" {
		ppr += `<w:jc w:val="` + jc + `"/>`
	}
	ppr += `<w:ind ` + ind + `/></w:pPr>`
	return `<w:p>` + ppr + `<w:r><w:rPr><w:b/><w:color w:val="` + hex + `"/><w:sz w:val="40"/></w:rPr>` +
		`<w:t xml:space="preserve">` + text + `</w:t></w:r></w:p>`
}

// negativeIndentDocx exercises negative indents, which Word and LibreOffice let
// extend a paragraph into the page margin: a negative w:left, a w:hanging larger
// than w:left, and a negative w:right under right alignment, plus the letterhead
// case of a right-aligned header pulled into the right margin.
func negativeIndentDocx() []byte {
	const words = "Hanging words wrap back to the left indent while the first line starts in the margin."
	doc := docOpenR +
		indPara(NegIndentLeft, `w:left="-720"`, "", "Half an inch into the left margin") +
		indPara(NegIndentHanging, `w:left="0" w:hanging="1080"`, "", words) +
		indPara(NegIndentRight, `w:right="-1080"`, "right", "Right edge in the margin") +
		`<w:sectPr><w:headerReference w:type="default" r:id="rId10"/>` +
		`<w:pgSz w:w="12240" w:h="15840"/>` +
		`<w:pgMar w:top="1440" w:bottom="1440" w:left="1440" w:right="1440" w:header="720" w:footer="720"/>` +
		`</w:sectPr></w:body></w:document>`
	hdr := `<?xml version="1.0"?><w:hdr xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">` +
		indPara(NegIndentHeader, `w:right="-720"`, "right", "HEADER") + `</w:hdr>`
	return New().SetDocument(doc).
		AddPart("header1.xml", ctHeader, hdr).
		AddRel("rId10", relHeader, "header1.xml", "").
		Bytes()
}

// Tall header/footer fixture colours, so a test can find each part's ink.
var (
	TallHeader = color.RGBA{R: 0xCC, G: 0x22, B: 0x22, A: 0xFF} // red
	TallBody   = color.RGBA{R: 0x22, G: 0x55, B: 0xCC, A: 0xFF} // blue
	TallFooter = color.RGBA{R: 0x22, G: 0x99, B: 0x33, A: 0xFF} // green
)

// exactLine is a paragraph with one 12pt exact-spaced line of bold text in c.
func exactLine(c color.RGBA, text string) string {
	hex := strings.ToUpper(strconv.FormatUint(uint64(c.R)<<16|uint64(c.G)<<8|uint64(c.B)|1<<24, 16))[1:]
	return `<w:p><w:pPr><w:spacing w:after="0" w:line="240" w:lineRule="exact"/></w:pPr>` +
		`<w:r><w:rPr><w:b/><w:color w:val="` + hex + `"/></w:rPr><w:t>` + text + `</w:t></w:r></w:p>`
}

// headerFooterTallDocx has a six-line (72pt) header hung 36pt below the page top
// and a six-line footer standing 36pt above the page bottom, with 1in margins:
// each reaches 36pt past its margin. Word starts the body below the header (at
// 108pt) and ends it above the footer, so the body needs a second page.
func headerFooterTallDocx() []byte {
	var hdr, ftr, body strings.Builder
	for i := 1; i <= 6; i++ {
		hdr.WriteString(exactLine(TallHeader, "Header line "+itoa(i)))
		ftr.WriteString(exactLine(TallFooter, "Footer line "+itoa(i)))
	}
	for i := 1; i <= 60; i++ {
		body.WriteString(exactLine(TallBody, "Body line "+itoa(i)))
	}
	const ns = ` xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">`
	return New().SetDocument(docOpenR+body.String()+docCloseHF).
		AddPart("header1.xml", ctHeader, `<?xml version="1.0"?><w:hdr`+ns+hdr.String()+`</w:hdr>`).
		AddPart("footer1.xml", ctFooter, `<?xml version="1.0"?><w:ftr`+ns+ftr.String()+`</w:ftr>`).
		AddRel("rId10", relHeader, "header1.xml", "").
		AddRel("rId11", relFooter, "footer1.xml", "").
		Bytes()
}

// pPara is a paragraph with a raw pPr body and one plain run.
func pPara(pPr, text string) string {
	return `<w:p><w:pPr>` + pPr + `</w:pPr><w:r><w:t xml:space="preserve">` + text + `</w:t></w:r></w:p>`
}

// paragraphFramesDocx exercises w:pBdr and w:shd: the colours are chosen so a
// pixel test can tell each part apart (navy and gold bars, pale blue and pale
// yellow fills).
func paragraphFramesDocx() []byte {
	box := func(style string) string { return `<w:pStyle w:val="` + style + `"/>` }
	doc := docOpen +
		pPara(box("Heading1"), "A heading with a bottom rule") +
		pPara(box("Rec"), "Recommendation box: three paragraphs, one box.") +
		pPara(box("Rec"), "The space between them is filled and the navy bar runs through.") +
		pPara(box("Rec"), "Only the last paragraph draws the bottom edge.") +
		para("", "", "A plain paragraph between the boxes.") +
		pPara(box("RecRequired"), "RecRequired is based on Rec and only changes the bar to gold,") +
		pPara(box("RecRequired"), "and adds a dotted between border.") +
		pPara(box("Draft"), "Draft notice: a gold bar and a pale yellow fill, no other edges.") +
		pPara(`<w:shd w:val="clear" w:color="auto" w:fill="E2EFD9"/><w:spacing w:after="120"/>`, "Shading without borders does not group:") +
		pPara(`<w:shd w:val="clear" w:color="auto" w:fill="E2EFD9"/><w:spacing w:after="120"/>`, "the space after the first paragraph stays white.") +
		pPara(`<w:shd w:val="pct25" w:color="C00000" w:fill="auto"/>`, "A pct25 red pattern over white paints a pale red.") +
		pPara(`<w:pBdr><w:top w:val="dashed" w:sz="8" w:space="2" w:color="7030A0"/>`+
			`<w:left w:val="double" w:sz="6" w:space="4" w:color="7030A0"/>`+
			`<w:bottom w:val="dotted" w:sz="12" w:space="2" w:color="7030A0"/>`+
			`<w:right w:val="single" w:sz="4" w:space="4" w:color="auto"/></w:pBdr>`,
			"Direct borders: dashed top, double left, dotted bottom, auto right.") +
		pPara(box("Rec")+`<w:pBdr><w:left w:val="nil"/></w:pBdr><w:shd w:val="clear" w:color="auto" w:fill="auto"/>`,
			"Rec with the bar and fill removed by direct formatting.") +
		docClose
	return New().SetDocument(doc).SetStyles(paragraphFramesStyles).Bytes()
}

// paragraphFramesStyles carries the box styles; RecRequired inherits Rec's
// edges and fill and overrides only the left bar, adding a between border.
const paragraphFramesStyles = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:docDefaults>
    <w:rPrDefault><w:rPr><w:rFonts w:ascii="Calibri" w:hAnsi="Calibri"/><w:sz w:val="22"/></w:rPr></w:rPrDefault>
    <w:pPrDefault><w:pPr><w:spacing w:after="160"/></w:pPr></w:pPrDefault>
  </w:docDefaults>
  <w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/></w:style>
  <w:style w:type="paragraph" w:styleId="Heading1">
    <w:name w:val="heading 1"/><w:basedOn w:val="Normal"/>
    <w:pPr><w:pBdr><w:bottom w:val="single" w:sz="8" w:space="1" w:color="2E74B5"/></w:pBdr><w:spacing w:before="0" w:after="200"/></w:pPr>
    <w:rPr><w:b/><w:sz w:val="28"/><w:color w:val="2E74B5"/></w:rPr>
  </w:style>
  <w:style w:type="paragraph" w:styleId="Rec">
    <w:name w:val="Recommendation"/><w:basedOn w:val="Normal"/>
    <w:pPr>
      <w:pBdr>
        <w:top w:val="single" w:sz="4" w:space="4" w:color="EAEFF5"/>
        <w:left w:val="single" w:sz="28" w:space="8" w:color="143466"/>
        <w:bottom w:val="single" w:sz="4" w:space="4" w:color="EAEFF5"/>
        <w:right w:val="single" w:sz="4" w:space="8" w:color="EAEFF5"/>
      </w:pBdr>
      <w:shd w:val="clear" w:color="auto" w:fill="EAEFF5"/>
      <w:spacing w:before="0" w:after="60"/>
      <w:ind w:left="170" w:right="170"/>
    </w:pPr>
  </w:style>
  <w:style w:type="paragraph" w:styleId="RecRequired">
    <w:name w:val="Recommendation (required)"/><w:basedOn w:val="Rec"/>
    <w:pPr><w:pBdr>
      <w:left w:val="single" w:sz="28" w:space="8" w:color="F5B400"/>
      <w:between w:val="dotted" w:sz="8" w:space="4" w:color="143466"/>
    </w:pBdr></w:pPr>
  </w:style>
  <w:style w:type="paragraph" w:styleId="Draft">
    <w:name w:val="Draft notice"/><w:basedOn w:val="Normal"/>
    <w:pPr>
      <w:pBdr><w:left w:val="single" w:sz="24" w:space="6" w:color="F5B400"/></w:pBdr>
      <w:shd w:val="clear" w:color="auto" w:fill="FFF6D6"/>
      <w:spacing w:before="240" w:after="240"/>
      <w:ind w:left="170"/>
    </w:pPr>
    <w:rPr><w:color w:val="143466"/></w:rPr>
  </w:style>
</w:styles>`

// Table-style fixture fills, one per conditional format, so a test can tell
// which format won each cell.
var (
	TblHeader = color.RGBA{R: 0x14, G: 0x34, B: 0x66, A: 0xFF} // firstRow: navy
	TblTotal  = color.RGBA{R: 0x80, G: 0x00, B: 0x80, A: 0xFF} // lastRow: purple
	TblFirstC = color.RGBA{R: 0x33, G: 0x99, B: 0x33, A: 0xFF} // firstCol: green
	TblBand1  = color.RGBA{R: 0xFF, G: 0xEE, B: 0x88, A: 0xFF} // band1Horz: yellow
	TblBand2  = color.RGBA{R: 0xCC, G: 0xEE, B: 0xFF, A: 0xFF} // band2Horz: light blue
)

const tableStyleStyles = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
<w:docDefaults><w:rPrDefault><w:rPr><w:sz w:val="20"/></w:rPr></w:rPrDefault>
<w:pPrDefault><w:pPr><w:spacing w:after="160"/></w:pPr></w:pPrDefault></w:docDefaults>
<w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/></w:style>
<w:style w:type="table" w:default="1" w:styleId="TableNormal"><w:name w:val="Normal Table"/>
<w:tblPr><w:tblCellMar><w:left w:w="108" w:type="dxa"/><w:right w:w="108" w:type="dxa"/></w:tblCellMar></w:tblPr></w:style>
<w:style w:type="table" w:styleId="Banded"><w:name w:val="Banded"/><w:basedOn w:val="TableNormal"/>
<w:pPr><w:spacing w:after="0"/></w:pPr>
<w:tblPr><w:tblBorders><w:top w:val="single" w:sz="8" w:color="000000"/><w:left w:val="single" w:sz="8" w:color="000000"/>
<w:bottom w:val="single" w:sz="8" w:color="000000"/><w:right w:val="single" w:sz="8" w:color="000000"/>
<w:insideH w:val="single" w:sz="4" w:color="666666"/></w:tblBorders>
<w:tblCellMar><w:top w:w="80" w:type="dxa"/><w:bottom w:w="80" w:type="dxa"/></w:tblCellMar></w:tblPr>
<w:tblStylePr w:type="firstRow"><w:rPr><w:b/><w:color w:val="FFFFFF"/></w:rPr><w:tcPr><w:shd w:val="clear" w:color="auto" w:fill="143466"/></w:tcPr></w:tblStylePr>
<w:tblStylePr w:type="lastRow"><w:rPr><w:color w:val="FFFFFF"/></w:rPr><w:tcPr><w:shd w:val="clear" w:color="auto" w:fill="800080"/></w:tcPr></w:tblStylePr>
<w:tblStylePr w:type="firstCol"><w:tcPr><w:shd w:val="clear" w:color="auto" w:fill="339933"/></w:tcPr></w:tblStylePr>
<w:tblStylePr w:type="band1Horz"><w:tcPr><w:shd w:val="clear" w:color="auto" w:fill="FFEE88"/></w:tcPr></w:tblStylePr>
<w:tblStylePr w:type="band2Horz"><w:tcPr><w:shd w:val="clear" w:color="auto" w:fill="CCEEFF"/></w:tcPr></w:tblStylePr>
</w:style>
<w:style w:type="table" w:styleId="Rules"><w:name w:val="Rules"/><w:basedOn w:val="TableNormal"/>
<w:pPr><w:spacing w:after="0"/></w:pPr>
<w:tblPr><w:tblBorders><w:bottom w:val="single" w:sz="4" w:color="999999"/><w:insideH w:val="single" w:sz="4" w:color="999999"/></w:tblBorders>
<w:tblCellMar><w:top w:w="60" w:type="dxa"/><w:bottom w:w="60" w:type="dxa"/></w:tblCellMar></w:tblPr>
<w:tblStylePr w:type="firstRow"><w:rPr><w:b/><w:color w:val="143466"/></w:rPr>
<w:tcPr><w:tcBorders><w:bottom w:val="single" w:sz="24" w:color="143466"/></w:tcBorders></w:tcPr></w:tblStylePr>
</w:style>
</w:styles>`

// styledTable builds a w:tbl using style with the given look, a grid of equal
// columns, and rows of cell texts; a cell text prefixed ">" is right-aligned.
func styledTable(style, look string, colW int, rows [][]string) string {
	var sb strings.Builder
	sb.WriteString(`<w:tbl><w:tblPr><w:tblStyle w:val="` + style + `"/><w:tblW w:w="` + itoa(colW*len(rows[0])) + `" w:type="dxa"/>` +
		`<w:tblLayout w:type="fixed"/>` + look + `</w:tblPr><w:tblGrid>`)
	for range rows[0] {
		sb.WriteString(`<w:gridCol w:w="` + itoa(colW) + `"/>`)
	}
	sb.WriteString(`</w:tblGrid>`)
	for _, row := range rows {
		sb.WriteString(`<w:tr>`)
		for _, text := range row {
			jc := ""
			if strings.HasPrefix(text, ">") {
				text, jc = text[1:], `<w:pPr><w:jc w:val="right"/></w:pPr>`
			}
			sb.WriteString(`<w:tc><w:tcPr><w:tcW w:w="` + itoa(colW) + `" w:type="dxa"/></w:tcPr><w:p>` + jc +
				`<w:r><w:t>` + text + `</w:t></w:r></w:p></w:tc>`)
		}
		sb.WriteString(`</w:tr>`)
	}
	sb.WriteString(`</w:tbl>`)
	return sb.String()
}

// tableStyleDocx renders two styled tables. The banded one turns on the header
// row, total row and first column, so its cells show every precedence: the
// header and total rows over the first column over the row bands, and the
// bands counted from the first body row. The rules-only one has no fills, only
// a thick header rule and thin row lines, and right-aligns its number column.
func tableStyleDocx() []byte {
	banded := styledTable("Banded", `<w:tblLook w:firstRow="1" w:lastRow="1" w:firstColumn="1" w:lastColumn="0" w:noHBand="0" w:noVBand="1"/>`, 2400,
		[][]string{{"Item", "Q1", "Q2"}, {"North", "10", "12"}, {"South", "8", "9"}, {"East", "7", "11"}, {"Total", "25", "32"}})
	rules := styledTable("Rules", `<w:tblLook w:firstRow="1" w:lastRow="0" w:firstColumn="0" w:lastColumn="0" w:noHBand="1" w:noVBand="1"/>`, 2400,
		[][]string{{"Topic", "Result", "Chapter"}, {"Analytics", "Needs work", ">6"}, {"Imprint", "In order", ">12"}})
	doc := docOpen + para("", "", "A banded table style:") + banded +
		para("", "", "A rules-only table style:") + rules + docClose
	return New().SetDocument(doc).SetStyles(tableStyleStyles).Bytes()
}
