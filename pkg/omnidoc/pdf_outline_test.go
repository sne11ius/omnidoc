package omnidoc

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/nathanstitt/omnidoc/pkg/pdf"
	gendocx "github.com/nathanstitt/omnidoc/testdata/gen/docx"
)

// pdfOutline renders a PDF's bookmark tree as text, one entry per line: two spaces
// per depth, the title, and the 1-based page its destination opens.
func pdfOutline(t *testing.T, data []byte) string {
	t.Helper()
	doc, err := pdf.Parse(data)
	if err != nil {
		t.Fatalf("parse PDF: %v", err)
	}
	catalog := doc.GetDict(doc.Trailer()["Root"])
	pageNo := map[int]int{}
	for i, k := range doc.GetArray(doc.GetDict(catalog["Pages"])["Kids"]) {
		pageNo[k.(pdf.Reference).Number] = i + 1
	}
	var sb strings.Builder
	var walk func(item pdf.Object, depth int)
	walk = func(item pdf.Object, depth int) {
		for item != nil {
			d := doc.GetDict(item)
			dest := doc.GetArray(d["Dest"])
			fmt.Fprintf(&sb, "%s%s (p%d)\n", strings.Repeat("  ", depth),
				pdfTextString(string(d["Title"].(pdf.String))), pageNo[dest[0].(pdf.Reference).Number])
			if first, ok := d["First"]; ok {
				walk(first, depth+1)
			}
			item = d["Next"]
		}
	}
	if outlines, ok := catalog["Outlines"]; ok {
		walk(doc.GetDict(outlines)["First"], 0)
	}
	return sb.String()
}

// pdfTextString decodes a PDF text string: UTF-16BE behind its BOM, else bytes.
func pdfTextString(s string) string {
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

func writePDFBytes(t *testing.T, doc *Document) []byte {
	t.Helper()
	return writePDFBytesOpts(t, doc, PDFOptions{})
}

func writePDFBytesOpts(t *testing.T, doc *Document, opts PDFOptions) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := doc.WritePDF(context.Background(), &buf, opts); err != nil {
		t.Fatalf("WritePDF: %v", err)
	}
	return buf.Bytes()
}

// TestWritePDFOutlineFromHTMLHeadings converts paged HTML whose headings span two
// pages, one of them inside a running header (repeated on every page, so it must
// not become a bookmark), and checks the PDF outline: nesting by level, a skipped
// level under the nearest shallower heading, Unicode titles, and the page each
// entry opens.
func TestWritePDFOutlineFromHTMLHeadings(t *testing.T) {
	t.Parallel()
	src := `<html><head><style>
  @page { size: 400px 300px; margin: 40px 20px; @top-center { content: element(head) } }
  header { position: running(head) }
  body { margin: 0 } h1, h2, h3, h4 { margin: 0 0 8px }
</style></head><body>
<header><h1>Running header</h1></header>
<h1>Übersicht</h1>
<h3>Skipped a level</h3>
<h2>Second <em>part</em></h2>
<div style="position:relative;left:10px"><h2>Positioned</h2></div>
<h1 style="break-before:page">Anhang</h1>
<h2>A.1 Details</h2>
</body></html>`
	doc, err := OpenHTMLBytes([]byte(src), WithDefaultPaged(), WithBundledFonts())
	if err != nil {
		t.Fatalf("OpenHTMLBytes: %v", err)
	}
	got := pdfOutline(t, writePDFBytes(t, doc))
	want := `Übersicht (p1)
  Skipped a level (p1)
  Second part (p1)
  Positioned (p1)
Anhang (p2)
  A.1 Details (p2)
`
	if got != want {
		t.Errorf("outline:\n%s\nwant:\n%s", got, want)
	}
}

// TestWritePDFOutlineFromDOCXHeadings converts the gendocx "outline" fixture: Heading
// styles with w:outlineLvl, a custom style with an outline level, a direct level, a
// numbered heading (its number is part of the title), a Heading-styled paragraph
// demoted to body text by a direct w:outlineLvl 9, and a heading in the page header.
func TestWritePDFOutlineFromDOCXHeadings(t *testing.T) {
	t.Parallel()
	var fx gendocx.CoreFixture
	for _, f := range gendocx.Core {
		if f.Name == "outline" {
			fx = f
		}
	}
	doc, err := OpenDOCXBytes(fx.Bytes())
	if err != nil {
		t.Fatalf("OpenDOCXBytes: %v", err)
	}
	got := pdfOutline(t, writePDFBytes(t, doc))
	want := `Einleitung (p1)
  Scope & method (p1)
A chapter in a custom style (p1)
  1. A numbered section (p1)
    Direct level three (p1)
Anhang (p2)
`
	if got != want {
		t.Errorf("outline:\n%s\nwant:\n%s", got, want)
	}
}

// TestWritePDFNoOutlineWithoutHeadings: a document without headings gets no
// /Outlines entry.
func TestWritePDFNoOutlineWithoutHeadings(t *testing.T) {
	t.Parallel()
	doc, err := OpenHTMLBytes([]byte(`<p>No headings here.</p>`), WithBundledFonts())
	if err != nil {
		t.Fatalf("OpenHTMLBytes: %v", err)
	}
	if out := writePDFBytes(t, doc); bytes.Contains(out, []byte("/Outlines")) {
		t.Error("output has /Outlines without any heading")
	}
}

// TestHTMLDocPDFOutline is the outline's visual entry, following the SVG writer's
// precedent (TestHTMLDocSVGShowcase): an output-format feature is exercised by
// driving the showcase THROUGH the writer rather than by adding a section that would
// only be rasterized. The showcase is written to PDF and its bookmark tree compared
// with htmldoc-outline.txt, which reads like the document's table of contents and is
// what to eyeball in review. Run with -update to regenerate it.
func TestHTMLDocPDFOutline(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.FileServer(http.Dir(htmlDocDir)))
	defer srv.Close()
	doc, err := OpenURL(srv.URL+"/index.html", WithDefaultPaged(), WithBundledFonts())
	if err != nil {
		t.Fatalf("OpenURL: %v", err)
	}
	got := pdfOutline(t, writePDFBytes(t, doc))
	path := filepath.Join("testdata", "golden", "htmldoc-outline.txt")
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("updated %s", path)
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("missing golden %s; run: go test ./pkg/omnidoc -run TestHTMLDocPDFOutline -update", path)
	}
	if got != string(want) {
		t.Errorf("outline differs from %s; run -update and eyeball the diff\ngot:\n%s", path, got)
	}
}
