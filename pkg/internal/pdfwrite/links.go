package pdfwrite

import (
	"fmt"
	"math"
	"net/url"
	"strings"

	"github.com/nathanstitt/omnidoc/pkg/internal/layout"
	"github.com/nathanstitt/omnidoc/pkg/internal/render"
)

// navLink is one layout.LinkKind item as a page device received it: the target
// and the clickable rectangle's bounds in the device's space (PDF points, Y down).
type navLink struct {
	item                   layout.LinkItem
	minX, minY, maxX, maxY float64
}

// Link implements paint.Navigator. The rectangle is kept as the bounding box of
// its corners: a link annotation's /Rect is axis-aligned, and a rotated link is
// rare enough that its bounding box is the honest approximation (see FEATURES.md).
// On a sliced band only the part the band shows is kept, so a link straddling a
// cut becomes one annotation on each page.
func (d *pageDevice) Link(l layout.LinkItem, quad [4]render.Point) {
	nl := navLink{item: l, minX: math.Inf(1), minY: math.Inf(1), maxX: math.Inf(-1), maxY: math.Inf(-1)}
	for _, p := range quad {
		nl.minX, nl.maxX = math.Min(nl.minX, p.X), math.Max(nl.maxX, p.X)
		nl.minY, nl.maxY = math.Min(nl.minY, p.Y), math.Max(nl.maxY, p.Y)
	}
	if d.navClip {
		nl.minY, nl.maxY = math.Max(nl.minY, d.navTop), math.Min(nl.maxY, d.navBottom)
	}
	if !(nl.maxX > nl.minX && nl.maxY > nl.minY) { // also rejects NaN
		return
	}
	d.links = append(d.links, nl)
}

// destination is a resolved in-document target: a page and a point on it, in PDF
// user space (top is measured from the page's BOTTOM edge).
type destination struct {
	page      Ref
	left, top float64
}

// array is the explicit destination [page /XYZ left top null]: it scrolls the point
// to the viewer's top-left corner and keeps the reader's zoom.
func (d destination) array() Array {
	return Array{d.page, Name("XYZ"), Real(d.left), Real(d.top), Ref(0)}
}

// collectDestinations maps every destination name to where it first appears in
// page order. HTML resolves a fragment to the FIRST element with the id; a box split
// across pages, or a running header repeated on every page, also yields the name
// more than once, and the first is its start.
func collectDestinations(rendered []renderedPage, pageRefs []Ref) map[string]destination {
	var dests map[string]destination
	for i, rp := range rendered {
		if pageRefs[i] == 0 {
			continue
		}
		for _, a := range rp.anchors {
			for _, name := range a.item.Names {
				if _, seen := dests[name]; seen {
					continue
				}
				if dests == nil {
					dests = map[string]destination{}
				}
				dests[name] = destination{page: pageRefs[i], left: math.Max(a.x, 0), top: math.Min(rp.pdfH-a.y, rp.pdfH)}
			}
		}
	}
	return dests
}

// writeLinkAnnotations adds a /Link annotation for every link each page received
// and attaches them to the page dictionaries as /Annots. pages[i] is rendered[i]'s
// page dictionary (nil for a band that produced no page). It runs after every page
// exists, because an internal link may point at a later page.
//
// A link whose target cannot be honoured is dropped and logged once per target: an
// in-document name no element carries, a relative URI (this writer has no base URL
// to resolve it against), and any scheme outside safeSchemes.
func writeLinkAnnotations(w *writer, rendered []renderedPage, pages []Dict, pageRefs []Ref, logf func(string, ...any)) {
	var dests map[string]destination
	destsBuilt := false
	logged := map[string]bool{}
	logOnce := func(key, format string, args ...any) {
		if logf != nil && !logged[key] {
			logged[key] = true
			logf(format, args...)
		}
	}
	for i, rp := range rendered {
		if pages[i] == nil || len(rp.links) == 0 {
			continue
		}
		var annots Array
		for _, l := range rp.links {
			annot := Dict{
				"Type":    Name("Annot"),
				"Subtype": Name("Link"),
				"Rect":    Array{Real(l.minX), Real(rp.pdfH - l.maxY), Real(l.maxX), Real(rp.pdfH - l.minY)},
				// No visible border: the link is the text, styled by the document.
				"Border": Array{Int(0), Int(0), Int(0)},
			}
			if l.item.URI != "" {
				uri, reason := safeURI(l.item.URI)
				if reason != "" {
					logOnce("uri\x00"+l.item.URI, "pdfwrite: link to %q not written: %s", l.item.URI, reason)
					continue
				}
				annot["A"] = Dict{"S": Name("URI"), "URI": String(uri)}
			} else {
				if !destsBuilt {
					dests, destsBuilt = collectDestinations(rendered, pageRefs), true
				}
				d, ok := resolveDest(dests, l.item.Dest, pageRefs, rendered)
				if !ok {
					logOnce("dest\x00"+l.item.Dest, "pdfwrite: link to #%s not written: no element or bookmark has that name", l.item.Dest)
					continue
				}
				annot["Dest"] = d.array()
			}
			annots = append(annots, w.put1(annot))
		}
		if len(annots) > 0 {
			pages[i]["Annots"] = annots
		}
	}
}

// resolveDest finds the destination an in-document link names. Like a browser
// resolving a URL fragment, it tries the name as written, then percent-decoded; and
// an empty fragment or "top" with no element of that name is the document's top
// (Word's hidden "_top" bookmark means the same).
func resolveDest(dests map[string]destination, name string, pageRefs []Ref, rendered []renderedPage) (destination, bool) {
	if d, ok := dests[name]; ok {
		return d, true
	}
	if dec, err := url.PathUnescape(name); err == nil && dec != name {
		if d, ok := dests[dec]; ok {
			return d, true
		}
	}
	if name == "" || strings.EqualFold(name, "top") || name == "_top" {
		for i, ref := range pageRefs {
			if ref != 0 {
				return destination{page: ref, left: 0, top: rendered[i].pdfH}, true
			}
		}
	}
	return destination{}, false
}

// safeSchemes are the URI schemes a link annotation may carry. Anything else is
// refused: javascript: and vbscript: run code in a viewer that allows it, data: can
// smuggle a document, and file: or an application scheme opens something on the
// reader's machine — none of which a document converted from HTML or DOCX should be
// able to do to whoever opens the PDF.
var safeSchemes = map[string]bool{"http": true, "https": true, "mailto": true, "tel": true, "ftp": true}

// safeURI vets an external link target and encodes it for a PDF URI action, which
// must be 7-bit ASCII (ISO 32000-1 §12.6.4.7). It returns the URI to write, or a
// reason it cannot be written.
//
// The scheme is read the way a browser reads it: ASCII tab and newline anywhere are
// removed and C0 controls and spaces trimmed from the ends first, so "java\tscript:"
// is javascript:, not a relative path. Non-ASCII bytes, spaces and controls are
// percent-encoded (an IRI becomes its URI form); everything else is kept as written,
// existing escapes included.
func safeURI(raw string) (string, string) {
	s := strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' || r == '\r' {
			return -1
		}
		return r
	}, raw)
	s = strings.TrimFunc(s, func(r rune) bool { return r <= ' ' })
	scheme, ok := uriScheme(s)
	switch {
	case !ok:
		return "", "a relative link has no base URL to resolve against"
	case !safeSchemes[strings.ToLower(scheme)]:
		return "", "the " + strings.ToLower(scheme) + ": scheme is not allowed in a PDF link"
	}
	var sb strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c <= ' ' || c >= 0x7f {
			fmt.Fprintf(&sb, "%%%02X", c)
			continue
		}
		sb.WriteByte(c)
	}
	return sb.String(), ""
}

// uriScheme returns s's scheme (RFC 3986 §3.1: a letter, then letters, digits, "+",
// "-" or ".", ended by ":"), and whether it has one.
func uriScheme(s string) (string, bool) {
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z':
		case i > 0 && (c >= '0' && c <= '9' || c == '+' || c == '-' || c == '.'):
		case i > 0 && c == ':':
			return s[:i], true
		default:
			return "", false
		}
	}
	return "", false
}
