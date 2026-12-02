package docx

import (
	"context"
	"testing"
	"time"
)

const minimalDocumentXML = `<?xml version="1.0"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p/></w:body></w:document>`

// TestParseCoreProperties reads the modeled core properties from the part the
// package relationship names (not the conventional path), with a date in a
// non-UTC zone, and ignores the properties it does not model.
func TestParseCoreProperties(t *testing.T) {
	pkg := pkgWithParts(t, map[string]string{
		"word/document.xml": minimalDocumentXML,
		"_rels/.rels": `<?xml version="1.0"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>
  <Relationship Id="rId2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="meta/props.xml"/>
</Relationships>`,
		"meta/props.xml": `<?xml version="1.0"?>
<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties"
  xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/"
  xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">
  <dc:title> Geschäftsbericht </dc:title><dc:subject>Bäckerei</dc:subject><dc:creator>Muster Verlag</dc:creator>
  <cp:keywords>a, b</cp:keywords><dc:language>de</dc:language><cp:revision>7</cp:revision>
  <dcterms:created xsi:type="dcterms:W3CDTF">2026-12-01T11:30:00+01:00</dcterms:created>
  <dcterms:modified xsi:type="dcterms:W3CDTF">not a date</dcterms:modified>
</cp:coreProperties>`,
	})
	doc, err := parsePackage(context.Background(), pkg)
	if err != nil {
		t.Fatalf("parsePackage: %v", err)
	}
	cp := doc.Core
	if cp == nil {
		t.Fatal("Core = nil")
	}
	if cp.Title != "Geschäftsbericht" || cp.Subject != "Bäckerei" || cp.Creator != "Muster Verlag" || cp.Keywords != "a, b" || cp.Language != "de" {
		t.Errorf("Core = %+v", cp)
	}
	if want := time.Date(2026, 12, 1, 10, 30, 0, 0, time.UTC); !cp.Created.Equal(want) {
		t.Errorf("Created = %v, want %v", cp.Created, want)
	}
	if !cp.Modified.IsZero() {
		t.Errorf("Modified = %v, want zero for an unparseable date", cp.Modified)
	}
}

// TestParseMalformedCorePropertiesIgnored: metadata is not content, so a broken
// core-properties part leaves Core nil instead of failing the open.
func TestParseMalformedCorePropertiesIgnored(t *testing.T) {
	pkg := pkgWithParts(t, map[string]string{
		"word/document.xml": minimalDocumentXML,
		"docProps/core.xml": `<cp:coreProperties><dc:title>unclosed`,
	})
	doc, err := parsePackage(context.Background(), pkg)
	if err != nil {
		t.Fatalf("parsePackage: %v", err)
	}
	if doc.Core != nil {
		t.Errorf("Core = %+v, want nil", doc.Core)
	}
}
