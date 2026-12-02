package pdfwrite

import (
	"fmt"
	"image/color"
	"strings"
	"testing"

	"github.com/nathanstitt/omnidoc/pkg/internal/layout"
	"github.com/nathanstitt/omnidoc/pkg/pdf"
)

// dumpLinks lists a written PDF's link annotations, one per line: the 1-based page,
// the /Rect, and the target (the URI, or the destination's page and /XYZ point).
func dumpLinks(t *testing.T, data []byte) string {
	t.Helper()
	doc, err := pdf.Parse(data)
	if err != nil {
		t.Fatalf("parse output: %v", err)
	}
	kids := doc.GetArray(doc.GetDict(doc.GetDict(doc.Trailer()["Root"])["Pages"])["Kids"])
	pageNo := map[int]int{}
	for i, k := range kids {
		pageNo[k.(pdf.Reference).Number] = i + 1
	}
	num := func(o pdf.Object) string { f, _ := pdf.Number(doc.Resolve(o)); return fmt.Sprintf("%g", f) }
	var sb strings.Builder
	for i, k := range kids {
		for _, a := range doc.GetArray(doc.GetDict(k)["Annots"]) {
			d := doc.GetDict(a)
			r := doc.GetArray(d["Rect"])
			fmt.Fprintf(&sb, "p%d [%s %s %s %s] ", i+1, num(r[0]), num(r[1]), num(r[2]), num(r[3]))
			if act := doc.GetDict(d["A"]); act != nil {
				fmt.Fprintf(&sb, "URI %s\n", act["URI"].(pdf.String))
				continue
			}
			dest := doc.GetArray(d["Dest"])
			fmt.Fprintf(&sb, "-> p%d %s,%s\n", pageNo[dest[0].(pdf.Reference).Number], num(dest[2]), num(dest[3]))
		}
	}
	return sb.String()
}

func link(x, y, w, h float64, uri, dest string) layout.Item {
	return layout.Item{Kind: layout.LinkKind, Link: &layout.LinkItem{XPt: x, YPt: y, WPt: w, HPt: h, URI: uri, Dest: dest}}
}

func named(x, y float64, names ...string) layout.Item {
	return layout.Item{Kind: layout.AnchorKind, Anchor: &layout.AnchorItem{XPt: x, YPt: y, Names: names}}
}

// TestLinkAnnotations writes external and internal links and checks every
// annotation: rectangles flipped into PDF's bottom-up space, a forward link to a
// later page, a name defined twice resolving to its first appearance, a
// percent-encoded fragment, an empty fragment opening the top, and every link that
// must not be written — unsafe schemes, a relative URI, a missing name — dropped
// with one log line per target.
func TestLinkAnnotations(t *testing.T) {
	ink := layout.Item{Kind: layout.RuleKind, Rule: layout.RuleItem{WPt: 10, HPt: 10, Color: color.RGBA{A: 255}}}
	p1 := layout.Page{WidthPt: 300, HeightPt: 400, Items: []layout.Item{
		ink,
		link(10, 20, 50, 12, "https://example.com/Über uns", ""),
		link(10, 40, 50, 12, "", "anhang"),
		link(10, 60, 50, 12, "", "%C3%BCber"),
		link(10, 80, 50, 12, "", ""),
		link(10, 100, 50, 12, "javascript:alert(1)", ""),
		link(10, 120, 50, 12, " java\tscript:alert(1)", ""),
		link(10, 140, 50, 12, "page2.html", ""),
		link(10, 160, 50, 12, "", "nowhere"),
		link(10, 180, 50, 12, "", "nowhere"),
		link(10, 200, 50, 12, "MAILTO:a@example.com", ""),
	}}
	p2 := layout.Page{WidthPt: 300, HeightPt: 400, Items: []layout.Item{
		ink,
		named(15, 30, "anhang", "über"),
		named(15, 300, "anhang"), // a second piece of the same box: the first wins
	}}
	var logs []string
	logf := func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) }
	got := dumpLinks(t, writeDoc(t, &layout.Pages{Pages: []layout.Page{p1, p2}}, Options{Logf: logf}))
	want := "p1 [10 368 60 380] URI https://example.com/%C3%9Cber%20uns\n" +
		"p1 [10 348 60 360] -> p2 15,370\n" +
		"p1 [10 328 60 340] -> p2 15,370\n" +
		"p1 [10 308 60 320] -> p1 0,400\n" +
		"p1 [10 188 60 200] URI MAILTO:a@example.com\n"
	if got != want {
		t.Errorf("annotations:\n%s\nwant:\n%s", got, want)
	}
	if len(logs) != 4 {
		t.Errorf("got %d log lines, want 4 (two schemes, one relative, one missing name):\n%s", len(logs), strings.Join(logs, "\n"))
	}
}

// TestLinkSplitByBandSlicing: with a pinned page height, a link straddling a cut
// is clipped to each band and becomes one annotation per page.
func TestLinkSplitByBandSlicing(t *testing.T) {
	page := tallTextPage(t, 400)
	page.Items = append(page.Items, link(20, 190, 100, 20, "https://example.com/", ""))
	opts := Options{PageWidthPt: 300, PageHeightPt: 200}
	got := dumpLinks(t, writeDoc(t, &layout.Pages{Pages: []layout.Page{page}}, opts))
	// The glyph rows every 20pt put the cut at 200: the link's 190..200 part is the
	// bottom of page 1, its 200..210 part the top of page 2.
	want := "p1 [20 0 120 10] URI https://example.com/\np2 [20 190 120 200] URI https://example.com/\n"
	if got != want {
		t.Errorf("annotations:\n%s\nwant:\n%s", got, want)
	}
}

// TestNoAnnotsWithoutLinks: a page without links carries no /Annots, and named
// destinations alone write nothing (they exist for links to resolve against).
func TestNoAnnotsWithoutLinks(t *testing.T) {
	page := tallTextPage(t, 200)
	page.Items = append(page.Items, named(0, 0, "x"))
	if data := writeDoc(t, &layout.Pages{Pages: []layout.Page{page}}, Options{}); strings.Contains(string(data), "/Annots") {
		t.Error("a document without links gained /Annots")
	}
}

func TestSafeURI(t *testing.T) {
	for _, tc := range []struct{ in, want, refused string }{
		{"https://example.com/a?b=c#d", "https://example.com/a?b=c#d", ""},
		{"http://例え.jp/パス", "http://%E4%BE%8B%E3%81%88.jp/%E3%83%91%E3%82%B9", ""},
		{"  https://example.com/x y  ", "https://example.com/x%20y", ""},
		{"https://example.com/%20already", "https://example.com/%20already", ""},
		{"tel:+49301234", "tel:+49301234", ""},
		{"ftp://example.com/f", "ftp://example.com/f", ""},
		{"JavaScript:alert(1)", "", "javascript"},
		{"java\nscript:alert(1)", "", "javascript"},
		{"\x01javascript:alert(1)", "", "javascript"},
		{"vbscript:x", "", "vbscript"},
		{"data:text/html,<b>x</b>", "", "data"},
		{"file:///etc/passwd", "", "file"},
		{"//example.com/x", "", "relative"},
		{"page.html#x", "", "relative"},
		{"", "", "relative"},
	} {
		got, reason := safeURI(tc.in)
		if tc.refused == "" && (got != tc.want || reason != "") {
			t.Errorf("safeURI(%q) = %q, %q; want %q", tc.in, got, reason, tc.want)
		}
		if tc.refused != "" && (got != "" || !strings.Contains(reason, tc.refused)) {
			t.Errorf("safeURI(%q) = %q, %q; want refused (%s)", tc.in, got, reason, tc.refused)
		}
	}
}
