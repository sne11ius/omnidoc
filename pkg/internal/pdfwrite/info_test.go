package pdfwrite

import (
	"bytes"
	"testing"
	"time"

	"github.com/nathanstitt/omnidoc/pkg/internal/layout"
	"github.com/nathanstitt/omnidoc/pkg/pdf"
)

// TestDocumentInfoAndLang writes every metadata option and reads it back: /Info
// text strings (UTF-16BE for non-ASCII), PDF dates with their zone, the catalog's
// /Lang, and /DisplayDocTitle because there is a title.
func TestDocumentInfoAndLang(t *testing.T) {
	cet := time.FixedZone("CET", 3600)
	opts := Options{
		Title: "Geschäftsbericht", Subject: "Bäckerei", Author: "Muster Verlag", Keywords: "a, b",
		Created:  time.Date(2026, 12, 1, 10, 30, 0, 0, time.UTC),
		Modified: time.Date(2026, 12, 2, 9, 5, 7, 0, cet),
		Lang:     "de-DE",
	}
	doc, err := pdf.Parse(writeDoc(t, &layout.Pages{Pages: []layout.Page{tallTextPage(t, 100)}}, opts))
	if err != nil {
		t.Fatalf("parse output: %v", err)
	}
	info := doc.GetDict(doc.Trailer()["Info"])
	for key, want := range map[string]string{
		"Title": "Geschäftsbericht", "Subject": "Bäckerei", "Author": "Muster Verlag", "Keywords": "a, b",
		"CreationDate": "D:20261201103000Z", "ModDate": "D:20261202090507+01'00'",
	} {
		got, _ := info[pdf.Name(key)].(pdf.String)
		if decodeText(string(got)) != want {
			t.Errorf("/Info /%s = %q, want %q", key, got, want)
		}
	}
	catalog := doc.GetDict(doc.Trailer()["Root"])
	if lang, _ := catalog["Lang"].(pdf.String); lang != "de-DE" {
		t.Errorf("/Lang = %q, want de-DE", lang)
	}
	if v, _ := doc.GetDict(catalog["ViewerPreferences"])["DisplayDocTitle"].(pdf.Boolean); !bool(v) {
		t.Error("/ViewerPreferences /DisplayDocTitle is not true with a title set")
	}
}

// TestNoInfoWithoutMetadata: no metadata writes no /Info, no /Lang and no
// /ViewerPreferences, so such a document's bytes are what they were.
func TestNoInfoWithoutMetadata(t *testing.T) {
	data := writeDoc(t, &layout.Pages{Pages: []layout.Page{tallTextPage(t, 100)}}, Options{})
	for _, key := range []string{"/Info", "/Lang", "/ViewerPreferences"} {
		if bytes.Contains(data, []byte(key)) {
			t.Errorf("output contains %s without any metadata", key)
		}
	}
}
