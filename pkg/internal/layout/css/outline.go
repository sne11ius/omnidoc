package css

import (
	"strings"

	"github.com/nathanstitt/omnidoc/pkg/internal/boxwalk"
	"github.com/nathanstitt/omnidoc/pkg/internal/layout"
	"github.com/nathanstitt/omnidoc/pkg/internal/layout/cssbox"
)

// numberOutline walks root in document order and numbers each document-outline
// entry (Box.OutlineLvl > 0) from 1. It returns nil when there is none, so a
// document without headings allocates nothing and flattens byte-identically.
//
// The walk follows Children only. That is the source order for every box the
// frontends produce: a float or a positioned box stays in its parent's Children in
// the box tree — only the FRAGMENT tree lifts it into a separate layer — so the
// numbering is the order a reader meets the headings, not the order they paint in.
func numberOutline(root *cssbox.Box) map[*cssbox.Box]int {
	var order map[*cssbox.Box]int
	var walk func(*cssbox.Box)
	walk = func(b *cssbox.Box) {
		if b.OutlineLvl > 0 {
			if order == nil {
				order = map[*cssbox.Box]int{}
			}
			order[b] = len(order) + 1
		}
		for _, c := range b.Children {
			walk(c)
		}
	}
	walk(root)
	return order
}

// appendOutlineAnchor emits the AnchorKind item that makes f's box a document-outline
// entry, or nothing when it is not one. It is called from appendSelfContent, which
// every paint path reaches exactly once per fragment, so the anchor sits inside any
// transform or filter bracket the box paints in and moves with it.
//
// A box split across pages emits one anchor per piece; they share OutlineOrder, and
// the consumer keeps the first (see layout.AnchorItem.Order). That is deliberate,
// rather than marking the continuation pieces: lines, mixed blocks, tables and
// flex/grid containers each split in their own code, and a flag every split site
// must remember to set is a flag one of them eventually forgets.
func (f *Fragment) appendOutlineAnchor(dst []layout.Item) []layout.Item {
	if f.OutlineOrder == 0 || f.Box == nil || f.Box.OutlineLvl <= 0 {
		return dst
	}
	return append(dst, layout.Item{Kind: layout.AnchorKind, Anchor: &layout.AnchorItem{
		XPt: f.X, YPt: f.Y,
		Level: f.Box.OutlineLvl,
		Title: outlineTitle(f.Box),
		Order: f.OutlineOrder,
	}})
}

// outlineTitle is a heading box's outline text: its text content with whitespace
// collapsed, as a browser's document outline reads an element's text. A list marker
// the engine prepended as a leading text child (a numbered DOCX heading's "1.2 ")
// is part of that text, so the entry reads the way the page does. Soft hyphens are
// dropped: they are invisible unless a line breaks at them, and an outline title
// never breaks.
func outlineTitle(b *cssbox.Box) string {
	return boxwalk.CollapseSpaces(strings.ReplaceAll(boxwalk.RawText(b), "­", ""))
}
