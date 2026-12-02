package css

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/nathanstitt/omnidoc/pkg/internal/html"
	"github.com/nathanstitt/omnidoc/pkg/internal/layout/cssbox"
)

// findText returns the first BoxText under b whose Text is s.
func findText(b *cssbox.Box, s string) *cssbox.Box {
	if b == nil {
		return nil
	}
	if b.Kind == cssbox.BoxText && b.Text == s {
		return b
	}
	for _, c := range b.Children {
		if f := findText(c, s); f != nil {
			return f
		}
	}
	return nil
}

// TestPageTextResolvesPerPage pins the PageText hook: a text leaf of a running element
// painted by an @page margin box shows, on every page, the text PageText computes for
// that page's number and the page count, while the shared running box keeps its
// fallback Text.
func TestPageTextResolvesPerPage(t *testing.T) {
	src := `<html><head><style>
	  @page { size: 300px 200px; margin: 40px 20px; @bottom-center { content: element(foot) } }
	  body { margin: 0 } p { margin: 0; height: 120px }
	</style></head><body>
	  <div style="position:running(foot)">Seite <span>0</span></div>
	  <p>one</p><p>two</p><p>three</p>
	</body></html>`
	doc, err := html.Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	root, _, pages, running, err := BuildWithFontsPagesRunning(ctx, doc, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	leaf := findText(running["foot"], "0")
	if leaf == nil {
		t.Fatal("running footer has no \"0\" text leaf")
	}
	leaf.PageText = func(page, pages int) string { return fmt.Sprintf("%d/%d", page, pages) }

	out, err := New(nil, nil, nil).LayoutPagedDoc(ctx, root, PagedConfig{
		Paged: true, FallbackW: 300, FallbackH: 200, Pages: pages, Running: running,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Pages) != 3 {
		t.Fatalf("pages = %d, want 3", len(out.Pages))
	}
	for i, pg := range out.Pages {
		var b strings.Builder
		for _, it := range pg.Items {
			b.WriteString(string(it.Glyph.Runes))
		}
		if want := fmt.Sprintf("Seite%d/3", i+1); !strings.Contains(b.String(), want) {
			t.Errorf("page %d text %q lacks %q", i+1, b.String(), want)
		}
	}
	if leaf.Text != "0" || leaf.PageText == nil {
		t.Errorf("the shared running box was mutated: Text %q", leaf.Text)
	}
}

// TestWithPageTextLeavesPlainTreesAlone pins that a running element without page text
// is laid out from the very same box (no copy), so it renders exactly as before.
func TestWithPageTextLeavesPlainTreesAlone(t *testing.T) {
	leaf := &cssbox.Box{Kind: cssbox.BoxText, Text: "x"}
	box := &cssbox.Box{Kind: cssbox.BoxBlock, Children: []*cssbox.Box{{Kind: cssbox.BoxBlock, Children: []*cssbox.Box{leaf}}}}
	if got := withPageText(box, 2, 5); got != box {
		t.Fatal("a tree without PageText was copied")
	}
	leaf.PageText = func(page, pages int) string { return fmt.Sprint(page * pages) }
	got := withPageText(box, 2, 5)
	if got == box || got.Children[0] == box.Children[0] {
		t.Fatal("the path to a PageText leaf was not copied")
	}
	if txt := got.Children[0].Children[0].Text; txt != "10" {
		t.Errorf("resolved text = %q, want 10", txt)
	}
	if leaf.Text != "x" {
		t.Errorf("the source leaf was mutated: %q", leaf.Text)
	}
}
