package omnidoc

import (
	"fmt"
	"testing"

	"github.com/nathanstitt/omnidoc/pkg/pdf"
	gendocx "github.com/nathanstitt/omnidoc/testdata/gen/docx"
)

const infoDocXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>
<w:p><w:r><w:t>Body</w:t></w:r></w:p></w:body></w:document>`

const infoCoreXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties"
  xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/"
  xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">%s
  <dcterms:created xsi:type="dcterms:W3CDTF">2026-12-01T10:30:00Z</dcterms:created>
</cp:coreProperties>`

const infoStylesXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:docDefaults><w:rPrDefault><w:rPr><w:lang w:val="de-DE"/></w:rPr></w:rPrDefault></w:docDefaults>
</w:styles>`

// pdfMeta reads back a PDF's /Info entry and catalog keys as decoded strings.
func pdfMeta(t *testing.T, data []byte) (info map[string]string, lang string, displayTitle bool) {
	t.Helper()
	doc, err := pdf.Parse(data)
	if err != nil {
		t.Fatalf("parse PDF: %v", err)
	}
	info = map[string]string{}
	for k, v := range doc.GetDict(doc.Trailer()["Info"]) {
		if s, ok := v.(pdf.String); ok {
			info[string(k)] = pdfTextString(string(s))
		}
	}
	catalog := doc.GetDict(doc.Trailer()["Root"])
	if s, ok := catalog["Lang"].(pdf.String); ok {
		lang = pdfTextString(string(s))
	}
	b, _ := doc.GetDict(catalog["ViewerPreferences"])["DisplayDocTitle"].(pdf.Boolean)
	return info, lang, bool(b)
}

func docxWithCore(t *testing.T, coreFields string, styles bool) *Document {
	t.Helper()
	b := gendocx.New().SetDocument(infoDocXML).SetCoreProperties(fmt.Sprintf(infoCoreXML, coreFields))
	if styles {
		b.SetStyles(infoStylesXML)
	}
	doc, err := OpenDOCXBytes(b.Bytes())
	if err != nil {
		t.Fatalf("OpenDOCXBytes: %v", err)
	}
	return doc
}

// TestWritePDFInfoFromDOCXCoreProperties: the core properties become /Info (title,
// subject, author, keywords, creation date), dc:language becomes /Lang even when
// the styles say otherwise, and the title is displayed in place of the file name.
func TestWritePDFInfoFromDOCXCoreProperties(t *testing.T) {
	t.Parallel()
	doc := docxWithCore(t, `<dc:title>Ergebnis der Webseiten-Analyse</dc:title><dc:subject>Bäckerei Muster GmbH</dc:subject>
  <dc:creator>Web-Audit</dc:creator><cp:keywords>Datenschutz</cp:keywords><dc:language>de</dc:language>`, true)
	info, lang, display := pdfMeta(t, writePDFBytes(t, doc))
	want := map[string]string{
		"Title": "Ergebnis der Webseiten-Analyse", "Subject": "Bäckerei Muster GmbH", "Author": "Web-Audit",
		"Keywords": "Datenschutz", "CreationDate": "D:20261201103000Z",
	}
	for k, v := range want {
		if info[k] != v {
			t.Errorf("/Info /%s = %q, want %q", k, info[k], v)
		}
	}
	if lang != "de" || !display {
		t.Errorf("/Lang %q, DisplayDocTitle %v; want de, true", lang, display)
	}
}

// TestWritePDFInfoLanguageFallsBackToStyles: without dc:language the document
// defaults' w:lang is the document language; and an explicit PDFOptions.Title wins
// over the core title.
func TestWritePDFInfoLanguageFallsBackToStyles(t *testing.T) {
	t.Parallel()
	doc := docxWithCore(t, `<dc:title>From the document</dc:title>`, true)
	info, lang, _ := pdfMeta(t, writePDFBytesOpts(t, doc, PDFOptions{Title: "From the caller"}))
	if lang != "de-DE" {
		t.Errorf("/Lang = %q, want the docDefaults' de-DE", lang)
	}
	if info["Title"] != "From the caller" {
		t.Errorf("/Title = %q, want the caller's", info["Title"])
	}
}
