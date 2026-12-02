package cssbox

import (
	"reflect"
	"testing"

	"github.com/nathanstitt/omnidoc/pkg/docx"
	"github.com/nathanstitt/omnidoc/pkg/internal/style"
)

// TestLowerBookmarksAndLinkAnchors places bookmark names on the box where the
// bookmark starts — the paragraph block when nothing precedes it, otherwise the next
// text or image box, the block again when nothing follows — and carries a
// hyperlink's w:anchor as LinkDest beside its URL.
func TestLowerBookmarksAndLinkAnchors(t *testing.T) {
	start := func(name string) docx.ParaChild {
		return docx.ParaChild{BookmarkStart: &docx.BookmarkMark{Name: name}}
	}
	run := func(text string) docx.ParaChild { return docx.ParaChild{Run: &docx.Run{Text: text}} }
	d := &docx.Document{
		Rels: map[string]docx.Relationship{"rId1": {ID: "rId1", Target: "https://example.com/", External: true}},
		Body: []docx.Block{{Paragraph: &docx.Paragraph{Content: []docx.ParaChild{
			start("_Toc1"), start("first"),
			run("Heading "),
			start("mid"),
			run("text"),
			{Hyperlink: &docx.Hyperlink{Anchor: "_Toc1", Runs: []docx.Run{{Text: "internal"}}}},
			{Hyperlink: &docx.Hyperlink{RelID: "rId1", Anchor: "frag", Runs: []docx.Run{{Text: "external"}}}},
			start("trailing"),
			{BookmarkEnd: &docx.BookmarkMark{}},
		}}}},
	}
	block := bodyOf(Lower(d, style.NewResolver(d, nil))).Children[0]
	if want := []string{"_Toc1", "first", "trailing"}; !reflect.DeepEqual(block.IDs, want) {
		t.Errorf("block IDs %v, want %v", block.IDs, want)
	}
	kids := block.Children
	if len(kids) != 4 {
		t.Fatalf("got %d children, want 4 text boxes", len(kids))
	}
	if kids[0].IDs != nil || !reflect.DeepEqual(kids[1].IDs, []string{"mid"}) {
		t.Errorf("text box IDs %v / %v, want none / [mid]", kids[0].IDs, kids[1].IDs)
	}
	if kids[2].Href != "" || kids[2].LinkDest != "_Toc1" {
		t.Errorf("internal link: Href %q LinkDest %q, want \"\" / _Toc1", kids[2].Href, kids[2].LinkDest)
	}
	if kids[3].Href != "https://example.com/" || kids[3].LinkDest != "frag" {
		t.Errorf("external link: Href %q LinkDest %q, want the URL / frag", kids[3].Href, kids[3].LinkDest)
	}
}
