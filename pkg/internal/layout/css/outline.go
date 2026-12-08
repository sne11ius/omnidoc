package css

import (
	"strings"

	"github.com/nathanstitt/omnidoc/pkg/internal/boxwalk"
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

// outlineTitle is a heading box's outline text: its text content with whitespace
// collapsed, as a browser's document outline reads an element's text. A list marker
// the engine prepended as a leading text child (a numbered DOCX heading's "1.2 ")
// is part of that text, so the entry reads the way the page does. Soft hyphens are
// dropped: they are invisible unless a line breaks at them, and an outline title
// never breaks.
func outlineTitle(b *cssbox.Box) string {
	return boxwalk.CollapseSpaces(strings.ReplaceAll(boxwalk.RawText(b), "\u00ad", ""))
}
