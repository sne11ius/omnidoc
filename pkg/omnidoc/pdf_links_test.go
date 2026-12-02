package omnidoc

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nathanstitt/omnidoc/pkg/pdf"
	gendocx "github.com/nathanstitt/omnidoc/testdata/gen/docx"
)

// pdfLinks lists a PDF's link annotations, one per line: the 1-based page, the
// /Rect rounded to whole points, and the target — the URI, or "-> p<N> y=<top>"
// for an in-document link.
func pdfLinks(t *testing.T, data []byte) string {
	t.Helper()
	doc, err := pdf.Parse(data)
	if err != nil {
		t.Fatalf("parse PDF: %v", err)
	}
	kids := doc.GetArray(doc.GetDict(doc.GetDict(doc.Trailer()["Root"])["Pages"])["Kids"])
	pageNo := map[int]int{}
	for i, k := range kids {
		pageNo[k.(pdf.Reference).Number] = i + 1
	}
	num := func(o pdf.Object) float64 { f, _ := pdf.Number(doc.Resolve(o)); return f }
	var sb strings.Builder
	for i, k := range kids {
		for _, a := range doc.GetArray(doc.GetDict(k)["Annots"]) {
			d := doc.GetDict(a)
			r := doc.GetArray(d["Rect"])
			fmt.Fprintf(&sb, "p%d [%.0f %.0f %.0f %.0f] ", i+1, num(r[0]), num(r[1]), num(r[2]), num(r[3]))
			if act := doc.GetDict(d["A"]); act != nil {
				fmt.Fprintf(&sb, "%s\n", act["URI"].(pdf.String))
				continue
			}
			dest := doc.GetArray(d["Dest"])
			fmt.Fprintf(&sb, "-> p%d y=%.0f\n", pageNo[dest[0].(pdf.Reference).Number], num(dest[3]))
		}
	}
	return sb.String()
}

// TestWritePDFLinksFromHTML converts paged HTML with external and in-document links
// and checks the annotations: a link wrapping over two lines is two rectangles; the
// running header's link is on every page, and its id, repeated with it, resolves to
// its first appearance (page 1, y=290); a link to an inline element's id lands on
// that element's line; and a javascript: link and a relative link are not written.
func TestWritePDFLinksFromHTML(t *testing.T) {
	t.Parallel()
	src := `<html><head><style>
  @page { size: 400px 300px; margin: 40px 20px; @top-center { content: element(head) } }
  header { position: running(head) }
  body { margin: 0; font-size: 16px; line-height: 20px } p, h1 { margin: 0 0 10px }
</style></head><body>
<header><a id="home" href="#start">Home</a></header>
<h1 id="start">Start</h1>
<p>Read <a href="https://example.com/a">the external guidance, which is long enough to wrap</a> first.</p>
<p><a href="#ziel">To the target</a>, <a href="javascript:alert(1)">unsafe</a>, <a href="other.html">relative</a>.</p>
<p style="break-before:page">Here is <span id="ziel">the target</span>; <a href="#home">back up</a>.</p>
</body></html>`
	var logs []string
	doc, err := OpenHTMLBytes([]byte(src), WithDefaultPaged(), WithBundledFonts())
	if err != nil {
		t.Fatalf("OpenHTMLBytes: %v", err)
	}
	data := writePDFBytesOpts(t, doc, PDFOptions{Logf: func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) }})
	got := pdfLinks(t, data)
	want := `p1 [57 209 356 230] https://example.com/a
p1 [20 189 52 210] https://example.com/a
p1 [20 159 102 180] -> p2 y=260
p1 [20 269 59 290] -> p1 y=260
p2 [138 239 188 260] -> p1 y=290
p2 [20 269 59 290] -> p1 y=260
`
	if got != want {
		t.Errorf("annotations:\n%s\nwant:\n%s", got, want)
	}
	if joined := strings.Join(logs, "\n"); !strings.Contains(joined, "javascript") || !strings.Contains(joined, "relative") {
		t.Errorf("want the unsafe and the relative link reported, got:\n%s", joined)
	}
}

// TestWritePDFLinksFromDOCX converts the gendocx "links" fixture: w:anchor links to
// bookmarks on a heading, mid-paragraph and on the next page, a wrapping external
// link, and a link to a missing bookmark, which keeps its text but gets no
// annotation.
func TestWritePDFLinksFromDOCX(t *testing.T) {
	t.Parallel()
	var fx gendocx.CoreFixture
	for _, f := range gendocx.Core {
		if f.Name == "links" {
			fx = f
		}
	}
	doc, err := OpenDOCXBytes(fx.Bytes())
	if err != nil {
		t.Fatalf("OpenDOCXBytes: %v", err)
	}
	got := pdfLinks(t, writePDFBytes(t, doc))
	want := `p1 [95 682 152 698] -> p2 y=697
p1 [177 682 261 698] -> p1 y=660
p1 [120 670 517 685] https://www.bfdi.bund.de/DE/Home/home_node.html
p1 [72 657 161 673] https://www.bfdi.bund.de/DE/Home/home_node.html
p2 [130 665 157 681] -> p1 y=720
`
	if got != want {
		t.Errorf("annotations:\n%s\nwant:\n%s", got, want)
	}
}

// TestHTMLDocPDFLinks is the link annotations' visual entry, like the outline's
// (TestHTMLDocPDFOutline): the showcase goes through the PDF writer and its
// annotations are compared with htmldoc-links.txt — page, rectangle, and target of
// every link, the in-document one in the Links section included. Run with -update
// to regenerate it.
func TestHTMLDocPDFLinks(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.FileServer(http.Dir(htmlDocDir)))
	defer srv.Close()
	doc, err := OpenURL(srv.URL+"/index.html", WithDefaultPaged(), WithBundledFonts())
	if err != nil {
		t.Fatalf("OpenURL: %v", err)
	}
	got := pdfLinks(t, writePDFBytes(t, doc))
	path := filepath.Join("testdata", "golden", "htmldoc-links.txt")
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("updated %s", path)
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("missing golden %s; run: go test ./pkg/omnidoc -run TestHTMLDocPDFLinks -update", path)
	}
	if got != string(want) {
		t.Errorf("links differ from %s; run -update and eyeball the diff\ngot:\n%s", path, got)
	}
}
