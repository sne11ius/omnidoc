package cssbox

import (
	"testing"

	"github.com/nathanstitt/omnidoc/pkg/docx"
	"github.com/nathanstitt/omnidoc/pkg/internal/style"
)

// TestLowerOutlineLevel checks a paragraph's outline level through every source
// Word reads it from: the style chain's w:outlineLvl (a custom style counts), the
// paragraph's direct w:outlineLvl overriding the style's (9 = body text), and the
// built-in HeadingN style id when no outlineLvl is set at all.
func TestLowerOutlineLevel(t *testing.T) {
	d := &docx.Document{
		Section: docx.SectionProps{PageW: 12240, PageH: 15840},
		Styles: &docx.Styles{ByID: map[string]*docx.Style{
			"Heading1": {ID: "Heading1", Type: "paragraph", Para: docx.ParagraphProps{OutlineLvl: 0, HasOutlineLvl: true}},
			"Kapitel":  {ID: "Kapitel", Type: "paragraph", BasedOn: "Heading1"},
			"Sub":      {ID: "Sub", Type: "paragraph", Para: docx.ParagraphProps{OutlineLvl: 3, HasOutlineLvl: true}},
		}},
	}
	para := func(props docx.ParagraphProps) docx.Block {
		return docx.Block{Paragraph: &docx.Paragraph{Props: props, Content: []docx.ParaChild{{Run: &docx.Run{Text: "x"}}}}}
	}
	cases := []struct {
		name  string
		props docx.ParagraphProps
		want  int
	}{
		{"style chain", docx.ParagraphProps{StyleID: "Heading1"}, 1},
		{"inherited through basedOn", docx.ParagraphProps{StyleID: "Kapitel"}, 1},
		{"custom style", docx.ParagraphProps{StyleID: "Sub"}, 4},
		{"direct overrides style", docx.ParagraphProps{StyleID: "Heading1", OutlineLvl: 2, HasOutlineLvl: true}, 3},
		{"direct body text", docx.ParagraphProps{StyleID: "Heading1", OutlineLvl: 9, HasOutlineLvl: true}, 0},
		{"direct on a plain paragraph", docx.ParagraphProps{OutlineLvl: 8, HasOutlineLvl: true}, 9},
		{"HeadingN without outlineLvl", docx.ParagraphProps{StyleID: "Heading7"}, 7},
		{"plain paragraph", docx.ParagraphProps{}, 0},
	}
	for _, tc := range cases {
		d.Body = []docx.Block{para(tc.props)}
		root := Lower(d, style.NewResolver(d, nil))
		if got := bodyOf(root).Children[0].OutlineLvl; got != tc.want {
			t.Errorf("%s: OutlineLvl = %d, want %d", tc.name, got, tc.want)
		}
	}
}

// TestLowerOutlineLevelFirstBlockOnly: a page break inside a heading paragraph
// continues it in a second block; only the first is the outline entry.
func TestLowerOutlineLevelFirstBlockOnly(t *testing.T) {
	d := &docx.Document{Body: []docx.Block{{Paragraph: &docx.Paragraph{
		Props: docx.ParagraphProps{OutlineLvl: 0, HasOutlineLvl: true},
		Content: []docx.ParaChild{
			{Run: &docx.Run{Text: "before"}},
			{Run: &docx.Run{Break: docx.BreakPage}},
			{Run: &docx.Run{Text: "after"}},
		},
	}}}}
	blocks := bodyOf(Lower(d, style.NewResolver(d, nil))).Children
	if len(blocks) != 2 || blocks[0].OutlineLvl != 1 || blocks[1].OutlineLvl != 0 {
		t.Fatalf("blocks %d, levels %d/%d; want 2 blocks, levels 1/0", len(blocks), blocks[0].OutlineLvl, blocks[len(blocks)-1].OutlineLvl)
	}
}
