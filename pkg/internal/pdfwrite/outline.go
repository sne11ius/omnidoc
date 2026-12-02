package pdfwrite

import (
	"math"
	"sort"
	"unicode/utf16"

	"github.com/nathanstitt/omnidoc/pkg/internal/layout"
)

// navAnchor is one layout.AnchorKind item as a page device received it: the item
// plus its position in the device's space (PDF points, Y down from the page top).
type navAnchor struct {
	item layout.AnchorItem
	x, y float64
}

// Anchor implements paint.Navigator. A band's device paints the WHOLE layout page
// shifted (the MediaBox clips the rest), so an anchor is kept only when it falls in
// the slice this band shows; otherwise every band of a re-fragmented page would claim
// it. navBottom is exclusive, so an anchor on a cut belongs to the band below it,
// where its content starts.
func (d *pageDevice) Anchor(a layout.AnchorItem, x, y float64) {
	if d.navClip && (y < d.navTop || y >= d.navBottom) {
		return
	}
	d.anchors = append(d.anchors, navAnchor{item: a, x: x, y: y})
}

// outlineEntry is one bookmark: its title, level, and destination.
type outlineEntry struct {
	title    string
	level    int
	page     Ref
	left     float64 // PDF user space: X from the left edge
	top      float64 // PDF user space: Y from the BOTTOM edge
	children []*outlineEntry
	ref      Ref // assigned while writing
}

// collectOutline turns the anchors every page received into the document's outline
// entries in source order. pageRefs[i] is the page object of rendered[i] (0 for a
// band that produced no page).
//
// Entries are sorted by AnchorItem.Order, not taken in page order, because a page's
// item stream is in PAINT order and a float or positioned heading paints in its own
// layer. The sort is stable, so the pieces of a heading split across pages stay in
// page order and the first piece — the heading's start — is the one kept.
func collectOutline(rendered []renderedPage, pageRefs []Ref) []*outlineEntry {
	type found struct {
		a    navAnchor
		page Ref
		pdfH float64
	}
	var all []found
	for i, rp := range rendered {
		if pageRefs[i] == 0 {
			continue
		}
		for _, a := range rp.anchors {
			if a.item.Level > 0 {
				all = append(all, found{a: a, page: pageRefs[i], pdfH: rp.pdfH})
			}
		}
	}
	if len(all) == 0 {
		return nil
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].a.item.Order < all[j].a.item.Order })
	out := make([]*outlineEntry, 0, len(all))
	lastOrder := 0
	for _, f := range all {
		if f.a.item.Order != 0 && f.a.item.Order == lastOrder {
			continue // a later piece of a box already listed
		}
		lastOrder = f.a.item.Order
		out = append(out, &outlineEntry{
			title: f.a.item.Title,
			level: f.a.item.Level,
			page:  f.page,
			left:  math.Max(f.a.x, 0),
			top:   math.Min(f.pdfH-f.a.y, f.pdfH),
		})
	}
	return out
}

// nestOutline arranges flat entries into a tree by level: each entry becomes a child
// of the nearest earlier entry with a LOWER level. A skipped level (an h1 followed
// directly by an h3) therefore nests the h3 under the h1, as a browser's outline
// does, rather than inventing an empty h2 or flattening the h3 to the top.
func nestOutline(flat []*outlineEntry) []*outlineEntry {
	var roots []*outlineEntry
	var stack []*outlineEntry
	for _, e := range flat {
		for len(stack) > 0 && stack[len(stack)-1].level >= e.level {
			stack = stack[:len(stack)-1]
		}
		if len(stack) == 0 {
			roots = append(roots, e)
		} else {
			parent := stack[len(stack)-1]
			parent.children = append(parent.children, e)
		}
		stack = append(stack, e)
	}
	return roots
}

// writeOutline emits the /Outlines tree (ISO 32000-1 §12.3.3) for entries and
// returns the outline dictionary's reference, or 0 when there is nothing to write.
//
// Every item is written OPEN — a positive /Count, the number of its visible
// descendants — so a viewer shows the whole structure, as a browser's printed PDF
// does. Each destination is explicit, [page /XYZ left top null]: it scrolls the
// heading's top-left corner into view and keeps the reader's zoom.
func writeOutline(w *writer, flat []*outlineEntry) Ref {
	roots := nestOutline(flat)
	if len(roots) == 0 {
		return 0
	}
	root := w.alloc()
	count := writeOutlineLevel(w, root, roots)
	first, last := roots[0].ref, roots[len(roots)-1].ref
	w.put(root, Dict{"Type": Name("Outlines"), "First": first, "Last": last, "Count": Int(int64(count))})
	return root
}

// writeOutlineLevel writes one sibling list under parent and returns the number of
// items it makes visible (every item, since all are open). Refs are allocated for
// the whole list first so each item can name its /Prev and /Next.
func writeOutlineLevel(w *writer, parent Ref, items []*outlineEntry) int {
	for _, e := range items {
		e.ref = w.alloc()
	}
	visible := 0
	for i, e := range items {
		d := Dict{
			"Title":  textString(e.title),
			"Parent": parent,
			"Dest":   Array{e.page, Name("XYZ"), Real(e.left), Real(e.top), Ref(0)},
		}
		if i > 0 {
			d["Prev"] = items[i-1].ref
		}
		if i < len(items)-1 {
			d["Next"] = items[i+1].ref
		}
		if len(e.children) > 0 {
			n := writeOutlineLevel(w, e.ref, e.children)
			d["First"] = e.children[0].ref
			d["Last"] = e.children[len(e.children)-1].ref
			d["Count"] = Int(int64(n))
			visible += n
		}
		w.put(e.ref, d)
		visible++
	}
	return visible
}

// textString encodes s as a PDF text string (ISO 32000-1 §7.9.2.2). Plain printable
// ASCII is the same in PDFDocEncoding and is written as is; anything else goes out
// as UTF-16BE with a byte-order mark, which every reader decodes. (PDFDocEncoding
// covers Latin-1 too, but differs from it in 0x80–0xA0, and UTF-16 has no such
// trap.) Writing UTF-8 bytes into a literal string, as a plain String does, makes a
// reader decode them as PDFDocEncoding: "Übersicht" would show as "Ãbersicht".
func textString(s string) String {
	ascii := true
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] > 0x7e {
			ascii = false
			break
		}
	}
	if ascii {
		return String(s)
	}
	units := utf16.Encode([]rune(s))
	b := make([]byte, 2, 2+2*len(units))
	b[0], b[1] = 0xFE, 0xFF
	for _, u := range units {
		b = append(b, byte(u>>8), byte(u))
	}
	return String(b)
}
