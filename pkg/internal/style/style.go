// Package style resolves WordprocessingML's style cascade into the effective
// run and paragraph properties used by the reflow layout engine.
//
// The cascade has these layers, applied lowest-to-highest (ECMA-376 §17.7.2):
//
//  1. document defaults (w:docDefaults)
//  2. inside a table cell, the table style and the conditional formats that
//     select the cell (see table.go)
//  3. the named style chains (w:pStyle, then a run's w:rStyle, each following
//     w:basedOn to the root)
//  4. direct formatting on the run/paragraph (w:rPr / w:pPr)
//
// A property set at a higher layer overrides a lower one; an unset property
// inherits. The Resolver memoizes each style's fully-merged properties so
// per-run resolution during layout is a few map lookups, never a chain walk.
package style

import (
	"image/color"
	"sort"

	"github.com/nathanstitt/omnidoc/pkg/docx"
)

// Resolver computes effective properties for a document. Build one per document
// with NewResolver; it is read-only after construction and safe for concurrent
// use.
type Resolver struct {
	styles *docx.Styles
	logf   func(string, ...any)

	// mergedRun/mergedPara hold each style's own properties merged down its
	// basedOn chain (docDefaults excluded), keyed by styleId. Resolved eagerly so
	// EffectiveRun/EffectiveParagraph do no chain walking.
	mergedRun  map[string]docx.RunProps
	mergedPara map[string]docx.ParagraphProps

	defaultTab docx.Twips      // w:defaultTabStop, 0 = unspecified
	numbering  *docx.Numbering // list levels, whose indent and tabs a numbered paragraph takes
	// tableRun/tablePara are the table-style layer of the table cell being
	// resolved (WithTableLayer): above docDefaults, below the paragraph style.
	tableRun  docx.RunProps
	tablePara docx.ParagraphProps
}

// defaults applied when the document supplies neither a value nor a style: 11pt
// Calibri, black, single line spacing — Word's out-of-the-box Normal style.
const (
	defaultFamily      = "Calibri"
	defaultSizeHalfPts = 22 // 11pt
)

// NewResolver builds a Resolver from a parsed document's styles. A nil styles
// table (no styles part) is handled: every property then falls back to
// docDefaults (empty) and the hardcoded defaults. logf may be nil.
func NewResolver(d *docx.Document, logf func(string, ...any)) *Resolver {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	r := &Resolver{
		styles:     d.Styles,
		logf:       logf,
		mergedRun:  map[string]docx.RunProps{},
		mergedPara: map[string]docx.ParagraphProps{},
		defaultTab: d.DefaultTabStop,
		numbering:  d.Numbering,
	}
	if r.styles != nil {
		for id := range r.styles.ByID {
			r.mergedRun[id] = r.resolveStyleRun(id, nil)
			r.mergedPara[id] = r.resolveStylePara(id, nil)
		}
	}
	return r
}

// Logf reports a degradation through the logger the Resolver was built with.
func (r *Resolver) Logf(format string, args ...any) { r.logf(format, args...) }

// resolveStyleRun merges a style's run properties down its basedOn chain
// (parent first, child overrides). visited guards against basedOn cycles: a
// styleId already on the path is skipped and logged.
func (r *Resolver) resolveStyleRun(id string, visited map[string]bool) docx.RunProps {
	st, ok := r.styles.ByID[id]
	if !ok {
		return docx.RunProps{}
	}
	if visited[id] {
		r.logf("docx/style: basedOn cycle at style %q; truncating", id)
		return docx.RunProps{}
	}
	if visited == nil {
		visited = map[string]bool{}
	}
	visited[id] = true
	var base docx.RunProps
	if st.BasedOn != "" {
		base = r.resolveStyleRun(st.BasedOn, visited)
	}
	return mergeRun(base, st.Run)
}

// resolveStylePara is resolveStyleRun's paragraph-property analogue.
func (r *Resolver) resolveStylePara(id string, visited map[string]bool) docx.ParagraphProps {
	st, ok := r.styles.ByID[id]
	if !ok {
		return docx.ParagraphProps{}
	}
	if visited[id] {
		r.logf("docx/style: basedOn cycle at style %q; truncating", id)
		return docx.ParagraphProps{}
	}
	if visited == nil {
		visited = map[string]bool{}
	}
	visited[id] = true
	var base docx.ParagraphProps
	if st.BasedOn != "" {
		base = r.resolveStylePara(st.BasedOn, visited)
	}
	return mergePara(base, st.Para)
}

// EffectiveRun is the fully-resolved character formatting for a run, in concrete
// units ready for the layout engine.
type EffectiveRun struct {
	Family                  string
	Bold, Italic, Underline bool
	SizePt                  float64
	Color                   color.RGBA
	Strike                  bool
	VertAlign               docx.VertAlign
	Highlight               color.RGBA
	HasHighlight            bool
	// Shd is the run's background shading (w:shd); a highlight, when also set,
	// paints over it.
	Shd       color.RGBA
	HasShd    bool
	Caps      bool
	SmallCaps bool
	// StyleID is the run's character-style reference (w:rStyle). Its formatting
	// is already merged in (see EffectiveRun); the conversion path also reads the
	// id to recover run semantics (e.g. CodeChar marks inline code).
	StyleID string
}

// EffectiveParagraph is the fully-resolved paragraph formatting.
type EffectiveParagraph struct {
	Justify         docx.Justify
	SpaceBeforePt   float64
	SpaceAfterPt    float64
	LineRule        docx.LineRule
	LineValue       float64 // twips for exact/atLeast; 240ths-of-a-line for auto
	HasLine         bool
	IndentLeftPt    float64
	IndentRightPt   float64
	FirstLinePt     float64
	PageBreakBefore bool
	// TabStops are the paragraph's custom tab stops, combined down the cascade
	// (docDefaults, the style chain, direct formatting): a level's stop replaces an
	// inherited one at the same position, and its "clear" removes it. Sorted by
	// position; no "clear" entries remain.
	TabStops []docx.TabStop
	// DefaultTabPt is the spacing of the default tab stops (w:defaultTabStop, or
	// Word's 36pt when the document does not set it).
	DefaultTabPt float64
	// OutlineLvl is the resolved w:outlineLvl (0 = top level … 8; 9 = body
	// text), valid only when HasOutlineLvl is set by the style chain or the
	// paragraph's direct formatting.
	OutlineLvl    int
	HasOutlineLvl bool
	// Borders are the paragraph borders (w:pBdr) merged edge by edge down the
	// cascade; a zero-value edge is unset.
	Borders docx.BoxBorders
	// Shading is the paragraph's shading (w:shd) as the one colour to paint;
	// HasShading is false when nothing is painted.
	Shading    color.RGBA
	HasShading bool
	// ShadingExact is false when Shading averages a stripe or cross pattern
	// (see docx.Shading.Effective).
	ShadingExact bool
	// KeepNext/KeepLines/WidowControl are the pagination controls (w:keepNext,
	// w:keepLines, w:widowControl); WidowControl is on unless the cascade turns
	// it off, as in Word.
	KeepNext, KeepLines, WidowControl bool
}

// EffectiveRun resolves a run's character formatting: docDefaults → paragraph
// style's run props (the linked character formatting of the paragraph style) →
// the run's character style (w:rStyle, down its basedOn chain) → direct rPr.
func (r *Resolver) EffectiveRun(p docx.ParagraphProps, run docx.RunProps) EffectiveRun {
	var merged docx.RunProps
	if r.styles != nil {
		merged = r.styles.DocDefaultRun
	}
	merged = mergeRun(merged, r.tableRun)
	if styleID := r.effectiveParaStyleID(p); styleID != "" {
		merged = mergeRun(merged, r.mergedRun[styleID])
	}
	if run.StyleID != "" {
		merged = mergeRun(merged, r.mergedRun[run.StyleID])
	}
	merged = mergeRun(merged, run)

	eff := EffectiveRun{
		Family: defaultFamily,
		SizePt: float64(defaultSizeHalfPts) / 2,
		Color:  color.RGBA{A: 0xff},
	}
	if merged.Family != "" {
		eff.Family = merged.Family
	}
	if merged.HasBold {
		eff.Bold = merged.Bold
	}
	if merged.HasItalic {
		eff.Italic = merged.Italic
	}
	if merged.HasUnderline {
		eff.Underline = merged.Underline
	}
	if merged.HasSize {
		eff.SizePt = float64(merged.SizeHalfPts) / 2
	}
	if merged.HasColor {
		eff.Color = merged.Color
	}
	if merged.HasStrike {
		eff.Strike = merged.Strike
	}
	eff.VertAlign = merged.VertAlign
	if merged.HasHighlight {
		eff.Highlight = merged.Highlight
		eff.HasHighlight = true
	}
	eff.Shd, eff.HasShd, _ = merged.Shd.Effective()
	if merged.HasCaps {
		eff.Caps = merged.Caps
	}
	if merged.HasSmallCaps {
		eff.SmallCaps = merged.SmallCaps
	}
	eff.StyleID = merged.StyleID
	return eff
}

// EffectiveParagraph resolves a paragraph's formatting: docDefaults → paragraph
// style chain → direct pPr.
func (r *Resolver) EffectiveParagraph(p docx.ParagraphProps) EffectiveParagraph {
	var merged docx.ParagraphProps
	if r.styles != nil {
		merged = r.styles.DocDefaultPara
	}
	merged = mergePara(merged, r.tablePara)
	if styleID := r.effectiveParaStyleID(p); styleID != "" {
		merged = mergePara(merged, r.mergedPara[styleID])
	}
	if lvl, ok := r.listLevel(p); ok {
		merged = mergePara(merged, lvl)
	}
	merged = mergePara(merged, p)

	eff := EffectiveParagraph{
		Justify:         merged.Justify,
		PageBreakBefore: merged.PageBreakBefore,
		TabStops:        merged.TabStops,
		DefaultTabPt:    36,
		OutlineLvl:      merged.OutlineLvl,
		HasOutlineLvl:   merged.HasOutlineLvl,
		ShadingExact:    true,
		KeepNext:        merged.KeepNext,
		KeepLines:       merged.KeepLines,
		WidowControl:    merged.WidowControl || !merged.HasWidowControl,
	}
	if merged.Borders != nil {
		eff.Borders = *merged.Borders
	}
	if merged.Shading != nil {
		eff.Shading, eff.HasShading, eff.ShadingExact = merged.Shading.Effective()
	}
	if r.defaultTab > 0 {
		eff.DefaultTabPt = r.defaultTab.Points()
	}
	if merged.HasSpacingBefore {
		eff.SpaceBeforePt = docx.Twips(merged.SpacingBefore).Points()
	}
	if merged.HasSpacingAfter {
		eff.SpaceAfterPt = docx.Twips(merged.SpacingAfter).Points()
	}
	if merged.HasLine {
		eff.HasLine = true
		eff.LineRule = merged.LineRule
		if merged.LineRule == docx.LineRuleAuto {
			eff.LineValue = float64(merged.Line) // 240ths of a line
		} else {
			eff.LineValue = docx.Twips(merged.Line).Points()
		}
	}
	if merged.HasIndentLeft {
		eff.IndentLeftPt = docx.Twips(merged.IndentLeft).Points()
	}
	if merged.HasIndentRight {
		eff.IndentRightPt = docx.Twips(merged.IndentRight).Points()
	}
	if merged.HasFirstLine {
		eff.FirstLinePt = docx.Twips(merged.FirstLine).Points()
	}
	return eff
}

// listLevel returns the paragraph properties a numbered paragraph takes from its
// list level (w:lvl > w:pPr): the indent and the tab stops. They sit between the
// paragraph style and the paragraph's direct formatting, as in Word, so a list
// item lines up on its level's hanging indent unless the paragraph sets its own.
func (r *Resolver) listLevel(p docx.ParagraphProps) (docx.ParagraphProps, bool) {
	if !p.HasNum || r.numbering == nil {
		return docx.ParagraphProps{}, false
	}
	lvl, ok := r.numbering.Level(p.NumID, p.ILvl)
	if !ok {
		return docx.ParagraphProps{}, false
	}
	return docx.ParagraphProps{
		IndentLeft: lvl.IndentLeft, HasIndentLeft: lvl.HasIndentLeft,
		FirstLine: -lvl.Hanging, HasFirstLine: lvl.HasHanging,
		TabStops: lvl.TabStops,
	}, true
}

// effectiveParaStyleID returns the paragraph's explicit style id, or the
// document's default paragraph style id when none is set.
func (r *Resolver) effectiveParaStyleID(p docx.ParagraphProps) string {
	if p.StyleID != "" {
		return p.StyleID
	}
	if r.styles != nil {
		return r.styles.DefaultParaID
	}
	return ""
}

// mergeRun overlays over's set properties onto base, returning the combination.
// A Has* flag on over means that property wins; otherwise base's value is kept.
func mergeRun(base, over docx.RunProps) docx.RunProps {
	out := base
	if over.Family != "" {
		out.Family = over.Family
	}
	if over.HasBold {
		out.Bold, out.HasBold = over.Bold, true
	}
	if over.HasItalic {
		out.Italic, out.HasItalic = over.Italic, true
	}
	if over.HasUnderline {
		out.Underline, out.HasUnderline = over.Underline, true
	}
	if over.HasSize {
		out.SizeHalfPts, out.HasSize = over.SizeHalfPts, true
	}
	if over.HasColor {
		out.Color, out.HasColor = over.Color, true
	}
	if over.HasStrike {
		out.Strike, out.HasStrike = over.Strike, true
	}
	if over.VertAlign != docx.VertAlignBaseline {
		out.VertAlign = over.VertAlign
	}
	if over.HasHighlight {
		out.Highlight, out.HasHighlight = over.Highlight, true
	}
	if over.Shd != (docx.Shading{}) {
		out.Shd = over.Shd
	}
	if over.HasCaps {
		out.Caps, out.HasCaps = over.Caps, true
	}
	if over.HasSmallCaps {
		out.SmallCaps, out.HasSmallCaps = over.SmallCaps, true
	}
	if over.StyleID != "" {
		out.StyleID = over.StyleID
	}
	return out
}

// mergePara overlays over's set properties onto base.
func mergePara(base, over docx.ParagraphProps) docx.ParagraphProps {
	out := base
	// StyleID is not inherited through the merge (it selects the chain, it is not a
	// formatting property), so it is intentionally left as base's.
	if over.HasJustify {
		out.Justify, out.HasJustify = over.Justify, true
	}
	if over.HasSpacingBefore {
		out.SpacingBefore, out.HasSpacingBefore = over.SpacingBefore, true
	}
	if over.HasSpacingAfter {
		out.SpacingAfter, out.HasSpacingAfter = over.SpacingAfter, true
	}
	if over.HasLine {
		out.Line, out.LineRule, out.HasLine = over.Line, over.LineRule, true
	}
	if over.HasIndentLeft {
		out.IndentLeft, out.HasIndentLeft = over.IndentLeft, true
	}
	if over.HasIndentRight {
		out.IndentRight, out.HasIndentRight = over.IndentRight, true
	}
	if over.HasFirstLine {
		out.FirstLine, out.HasFirstLine = over.FirstLine, true
	}
	if over.PageBreakBefore {
		out.PageBreakBefore = true
	}
	if over.HasOutlineLvl {
		out.OutlineLvl, out.HasOutlineLvl = over.OutlineLvl, true
	}
	if over.HasKeepNext {
		out.KeepNext, out.HasKeepNext = over.KeepNext, true
	}
	if over.HasKeepLines {
		out.KeepLines, out.HasKeepLines = over.KeepLines, true
	}
	if over.HasWidowControl {
		out.WidowControl, out.HasWidowControl = over.WidowControl, true
	}
	if over.Borders != nil {
		out.Borders = mergeBorders(base.Borders, *over.Borders)
	}
	if over.Shading != nil {
		out.Shading = over.Shading
	}
	out.TabStops = mergeTabStops(base.TabStops, over.TabStops)
	return out
}

// mergeTabStops layers over's tab stops on base's (ECMA-376 §17.3.1.38): a stop
// in over replaces base's stop at the same position, and an over "clear" removes
// it. The result is sorted by position and holds no "clear" entries, so it reads
// as the stops in effect. base is returned as is when over sets none.
func mergeTabStops(base, over []docx.TabStop) []docx.TabStop {
	if len(over) == 0 {
		return base
	}
	at := map[docx.Twips]bool{}
	for _, o := range over {
		at[o.PosTwips] = true
	}
	out := make([]docx.TabStop, 0, len(base)+len(over))
	for _, b := range base {
		if !at[b.PosTwips] {
			out = append(out, b)
		}
	}
	for _, o := range over {
		if o.Align != "clear" {
			out = append(out, o)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].PosTwips < out[j].PosTwips })
	return out
}

// mergeBorders overlays over's set edges onto base. Word cascades w:pBdr per
// edge, not as a whole: a paragraph that adds a bottom rule keeps its style's
// box, and removing an inherited edge takes an explicit val="nil".
func mergeBorders(base *docx.BoxBorders, over docx.BoxBorders) *docx.BoxBorders {
	var out docx.BoxBorders
	if base != nil {
		out = *base
	}
	for _, e := range []struct{ dst, src *docx.Border }{
		{&out.Top, &over.Top}, {&out.Left, &over.Left}, {&out.Bottom, &over.Bottom},
		{&out.Right, &over.Right}, {&out.Between, &over.Between}, {&out.Bar, &over.Bar},
		{&out.InsideH, &over.InsideH}, {&out.InsideV, &over.InsideV},
	} {
		if *e.src != (docx.Border{}) {
			*e.dst = *e.src
		}
	}
	return &out
}
