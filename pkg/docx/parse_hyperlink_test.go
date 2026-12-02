package docx

import "testing"

func TestParseHyperlinkStructure(t *testing.T) {
	doc := mustParse(t, `<?xml version="1.0"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"
            xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><w:body>
<w:p>
  <w:r><w:t>See </w:t></w:r>
  <w:hyperlink r:id="rId5"><w:r><w:t>the site</w:t></w:r></w:hyperlink>
</w:p>
</w:body></w:document>`)
	c := doc.Body[0].Paragraph.Content
	if len(c) != 2 {
		t.Fatalf("content = %d, want 2 (run + hyperlink)", len(c))
	}
	if c[0].Run == nil || c[0].Run.Text != "See " {
		t.Fatalf("content[0] = %+v, want run 'See '", c[0])
	}
	h := c[1].Hyperlink
	if h == nil {
		t.Fatalf("content[1].Hyperlink = nil, want a hyperlink")
	}
	if h.RelID != "rId5" {
		t.Fatalf("hyperlink relID = %q, want rId5", h.RelID)
	}
	if len(h.Runs) != 1 || h.Runs[0].Text != "the site" {
		t.Fatalf("hyperlink runs = %+v, want ['the site']", h.Runs)
	}
}

// TestParseBookmarks reads bookmark range markers in a paragraph and hoists the
// ones inside a hyperlink out of it, a start before the link and an end after,
// as comment markers are.
func TestParseBookmarks(t *testing.T) {
	doc := mustParse(t, `<?xml version="1.0"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>
<w:p>
  <w:bookmarkStart w:id="3" w:name="_Toc42"/><w:r><w:t>Heading</w:t></w:r><w:bookmarkEnd w:id="3"/>
  <w:hyperlink w:anchor="_Toc42"><w:bookmarkStart w:id="4" w:name="inner"/><w:r><w:t>link</w:t></w:r><w:bookmarkEnd w:id="4"/></w:hyperlink>
</w:p>
</w:body></w:document>`)
	c := doc.Body[0].Paragraph.Content
	if len(c) != 6 {
		t.Fatalf("content = %d children, want 6: %+v", len(c), c)
	}
	if m := c[0].BookmarkStart; m == nil || m.ID != 3 || m.Name != "_Toc42" {
		t.Errorf("content[0] = %+v, want bookmarkStart 3 _Toc42", c[0])
	}
	if m := c[2].BookmarkEnd; m == nil || m.ID != 3 {
		t.Errorf("content[2] = %+v, want bookmarkEnd 3", c[2])
	}
	if m := c[3].BookmarkStart; m == nil || m.Name != "inner" {
		t.Errorf("content[3] = %+v, want the hoisted bookmarkStart 'inner'", c[3])
	}
	if h := c[4].Hyperlink; h == nil || h.Anchor != "_Toc42" || len(h.Runs) != 1 {
		t.Errorf("content[4] = %+v, want the hyperlink to _Toc42", c[4])
	}
	if m := c[5].BookmarkEnd; m == nil || m.ID != 4 {
		t.Errorf("content[5] = %+v, want the hoisted bookmarkEnd 4", c[5])
	}
}
