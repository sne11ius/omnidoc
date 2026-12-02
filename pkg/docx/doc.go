// Package docx is a WordprocessingML (.docx) document model with a reader and
// a writer: Open/OpenBytes/OpenReaderAt parse a package into the exported
// model; Write/Bytes serialize a model back to a complete package. It is a
// SUPPORTED PUBLIC API consumed outside this repository — changes from here
// are additive only.
//
// The round-trip contract: Parse(Write(doc)) ≡ doc over the modeled
// vocabulary, with these documented normalizations (pinned by the write
// tests):
//
//   - a Target-only external Hyperlink gains an allocated relationship id;
//   - a hand-built HeaderFooter with nil Rels gains its own relationships
//     (those its drawings and hyperlinks use); a parsed one is never nil;
//   - a Run carries text OR a break/reference/field delimiter/field code (the
//     parser splits combined runs into that shape, so parse-shaped documents
//     round-trip literally);
//   - a w:fldSimple reads as the equivalent complex field (Run.FieldChar) and
//     is written in that form;
//   - a table cell always holds at least one block (an empty paragraph is
//     added on write — OOXML requires it);
//   - a zero SectionProps means Word's Letter defaults (what the parser
//     substitutes and the writer emits);
//   - a Style with an empty Type is a paragraph style.
//
// The modeled vocabulary: paragraphs (style/justify/spacing/indent/borders/
// tab stops with leaders/frames/drop caps/page breaks/numbering), the default
// tab stop (the one modeled setting, written as word/settings.xml), runs (bold/italic/underline/
// strike/size/color/family/highlight/shading/caps/vertAlign/character style),
// hyperlinks, inline and anchored drawings (extent, wrap, alignment, alt
// text), tables (grid, spans, vertical merges, borders with style names,
// shading, header rows, widths, fixed layout), tracked changes (w:ins/w:del
// containers and rPr/pPr/tcPr property-change before-states, cell ins/del
// marks), comments (part + range markers + reference runs), footnotes and
// endnotes, headers and footers, fields (delimiters, code, lock; the stored
// result as ordinary runs), multi-section geometry and page numbering, numbering
// definitions (formats, level text, level indents, start/override values),
// the style table, embedded media, and verbatim customXml parts
// (Document.ExtraParts — the escape hatch for app-owned data). Unknown
// constructs are dropped at parse time; the writer fails with
// ErrInvalidDocument rather than silently dropping content it cannot
// represent.
package docx
