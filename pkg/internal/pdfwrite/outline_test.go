package pdfwrite

import (
	"bytes"
	"context"
	"fmt"
	"image/color"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/nathanstitt/omnidoc/pkg/internal/layout"
	"github.com/nathanstitt/omnidoc/pkg/pdf"
)

// anchor builds an AnchorKind item at (x, y) for an outline entry.
func anchor(x, y float64, level, order int, title string) layout.Item {
	return layout.Item{Kind: layout.AnchorKind, Anchor: &layout.AnchorItem{
		XPt: x, YPt: y, Level: level, Title: title, Order: order,
	}}
}

// dumpOutline renders a written PDF's outline as one line per entry: indentation
// for depth, then the title, the 1-based page, and the /XYZ left/top.
func dumpOutline(t *testing.T, data []byte) string {
	t.Helper()
	doc, err := pdf.Parse(data)
	if err != nil {
		t.Fatalf("parse output: %v", err)
	}
	catalog := doc.GetDict(doc.Trailer()["Root"])
	pageNo := map[int]int{}
	for i, k := range doc.GetArray(doc.GetDict(catalog["Pages"])["Kids"]) {
		pageNo[k.(pdf.Reference).Number] = i + 1
	}
	outlines, ok := catalog["Outlines"]
	if !ok {
		return ""
	}
	var sb strings.Builder
	var walk func(item pdf.Object, depth int)
	walk = func(item pdf.Object, depth int) {
		for item != nil {
			d := doc.GetDict(item)
			dest := doc.GetArray(d["Dest"])
			left, _ := pdf.Number(dest[2])
			top, _ := pdf.Number(dest[3])
			fmt.Fprintf(&sb, "%s%s p%d %g,%g\n", strings.Repeat("  ", depth),
				decodeText(string(d["Title"].(pdf.String))), pageNo[dest[0].(pdf.Reference).Number], left, top)
			if first, ok := d["First"]; ok {
				walk(first, depth+1)
			}
			item = d["Next"]
		}
	}
	walk(doc.GetDict(outlines)["First"], 0)
	return sb.String()
}

// decodeText reverses textString: UTF-16BE behind a BOM, else the bytes as is.
func decodeText(s string) string {
	if !strings.HasPrefix(s, "\xfe\xff") {
		return s
	}
	b := []byte(s[2:])
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = uint16(b[2*i])<<8 | uint16(b[2*i+1])
	}
	return string(utf16.Decode(u))
}

func writeDoc(t *testing.T, pages *layout.Pages, opts Options) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := WriteDocument(context.Background(), &buf, pages, opts); err != nil {
		t.Fatalf("WriteDocument: %v", err)
	}
	return buf.Bytes()
}

// TestOutlineNestsBySourceOrder writes anchors out of order (as a positioned heading
// paints after the in-flow ones) with a skipped level and a heading split across two
// pages, and checks the bookmark tree: source order, skipped levels nest under the
// nearest shallower entry, one entry per split heading at its first piece, and the
// destination flipped into PDF's bottom-up user space.
func TestOutlineNestsBySourceOrder(t *testing.T) {
	ink := layout.Item{Kind: layout.RuleKind, Rule: layout.RuleItem{XPt: 0, YPt: 0, WPt: 10, HPt: 10, Color: color.RGBA{A: 255}}}
	p1 := layout.Page{WidthPt: 300, HeightPt: 400, Items: []layout.Item{
		ink,
		anchor(10, 20, 1, 1, "Intro"),
		anchor(10, 200, 2, 3, "Later"),
		anchor(10, 100, 3, 2, "Skipped"), // painted after "Later", precedes it in the source
		anchor(10, 380, 1, 4, "Split"),
	}}
	p2 := layout.Page{WidthPt: 300, HeightPt: 400, Items: []layout.Item{
		ink,
		anchor(10, 0, 1, 4, "Split"), // the same box's continuation
		anchor(20, 50, 2, 5, "Ünïcødé ✓"),
	}}
	got := dumpOutline(t, writeDoc(t, &layout.Pages{Pages: []layout.Page{p1, p2}}, Options{}))
	want := "Intro p1 10,380\n" +
		"  Skipped p1 10,300\n" +
		"  Later p1 10,200\n" +
		"Split p1 10,20\n" +
		"  Ünïcødé ✓ p2 20,350\n"
	if got != want {
		t.Errorf("outline:\n%s\nwant:\n%s", got, want)
	}
}

// TestOutlineFollowsBandSlicing pins a page height so one tall layout page is cut
// into several PDF pages; each anchor must land on the page that shows it, at its
// position within that page (margin included), and not on every band.
func TestOutlineFollowsBandSlicing(t *testing.T) {
	page := tallTextPage(t, 600)
	page.Items = append(page.Items, anchor(0, 30, 1, 1, "A"), anchor(0, 250, 1, 2, "B"), anchor(0, 590, 1, 3, "C"))
	opts := Options{PageWidthPt: 300, PageHeightPt: 240, MarginPt: 20}
	got := dumpOutline(t, writeDoc(t, &layout.Pages{Pages: []layout.Page{page}}, opts))
	// Content height 200: bands cut at 200 and 400 (glyph rows every 20pt sit on
	// the cuts' safe side), so B (y 250) is 50pt into band 2 and C 190pt into band 3.
	want := "A p1 20,190\nB p2 20,170\nC p3 20,30\n"
	if got != want {
		t.Errorf("outline:\n%s\nwant:\n%s", got, want)
	}
}

// TestNoOutlineWithoutHeadings: a document with no anchors carries no /Outlines.
// Nothing is allocated for it either, so the object numbering — and with it every
// byte — stays what it was before the outline existed.
func TestNoOutlineWithoutHeadings(t *testing.T) {
	data := writeDoc(t, &layout.Pages{Pages: []layout.Page{tallTextPage(t, 200)}}, Options{})
	if bytes.Contains(data, []byte("/Outlines")) {
		t.Error("a document without headings gained an /Outlines entry")
	}
}

func TestTextString(t *testing.T) {
	if got := textString("Plain (ASCII)"); got != "Plain (ASCII)" {
		t.Errorf("ASCII: %q", got)
	}
	// Non-ASCII, including a rune outside the BMP (a surrogate pair).
	in := "Übersicht 𝄞"
	got := string(textString(in))
	if !strings.HasPrefix(got, "\xfe\xff") || decodeText(got) != in {
		t.Errorf("UTF-16BE round trip: %q -> %q", in, got)
	}
}

// TestInfoTitleIsTextString: a non-ASCII /Info /Title is a UTF-16BE text string,
// not raw UTF-8 bytes a reader would decode as PDFDocEncoding.
func TestInfoTitleIsTextString(t *testing.T) {
	data := writeDoc(t, &layout.Pages{Pages: []layout.Page{tallTextPage(t, 100)}}, Options{Title: "Geschäftsbericht"})
	doc, err := pdf.Parse(data)
	if err != nil {
		t.Fatalf("parse output: %v", err)
	}
	title, _ := doc.GetDict(doc.Trailer()["Info"])["Title"].(pdf.String)
	if got := decodeText(string(title)); got != "Geschäftsbericht" || !strings.HasPrefix(string(title), "\xfe\xff") {
		t.Errorf("/Title = %q (decoded %q), want UTF-16BE \"Geschäftsbericht\"", title, got)
	}
}
