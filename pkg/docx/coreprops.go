package docx

import (
	"encoding/xml"
	"strings"
	"time"
)

// relTypeCoreProps is the package relationship type of docProps/core.xml.
const relTypeCoreProps = "http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties"

// The core-properties namespaces (ECMA-376 Part 2, §11).
const (
	nsCoreProps = "http://schemas.openxmlformats.org/package/2006/metadata/core-properties"
	nsDC        = "http://purl.org/dc/elements/1.1/"
	nsDCTerms   = "http://purl.org/dc/terms/"
)

// parseCoreProperties reads the modeled properties of a core-properties part, or
// returns nil when the part is not well-formed XML.
func parseCoreProperties(data []byte) *CoreProperties {
	var raw struct {
		Fields []struct {
			XMLName xml.Name
			Value   string `xml:",chardata"`
		} `xml:",any"`
	}
	if err := xml.Unmarshal(data, &raw); err != nil {
		return nil
	}
	cp := &CoreProperties{}
	for _, f := range raw.Fields {
		v := strings.TrimSpace(f.Value)
		switch f.XMLName.Space + " " + f.XMLName.Local {
		case nsDC + " title":
			cp.Title = v
		case nsDC + " subject":
			cp.Subject = v
		case nsDC + " creator":
			cp.Creator = v
		case nsCoreProps + " keywords":
			cp.Keywords = v
		case nsDC + " language":
			cp.Language = v
		case nsDCTerms + " created":
			cp.Created = parseW3CDTF(v)
		case nsDCTerms + " modified":
			cp.Modified = parseW3CDTF(v)
		}
	}
	return cp
}

// parseW3CDTF parses the W3C date-time profile core.xml dates use: a full
// date-time with a zone (what Word writes), or a bare date. Anything else, and the
// coarser year or year-month forms, read as the zero time.
func parseW3CDTF(s string) time.Time {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04Z07:00", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

// corePropertiesXML renders a core-properties part. Empty properties and zero
// dates are omitted; dates are written in UTC, the form Word writes.
func corePropertiesXML(cp *CoreProperties) string {
	var sb strings.Builder
	sb.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n" +
		`<cp:coreProperties xmlns:cp="` + nsCoreProps + `" xmlns:dc="` + nsDC + `" xmlns:dcterms="` + nsDCTerms +
		`" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">`)
	text := func(el, v string) {
		if v != "" {
			sb.WriteString("<" + el + ">" + escXMLText.Replace(v) + "</" + el + ">")
		}
	}
	date := func(el string, t time.Time) {
		if !t.IsZero() {
			sb.WriteString("<" + el + ` xsi:type="dcterms:W3CDTF">` + t.UTC().Format(time.RFC3339Nano) + "</" + el + ">")
		}
	}
	text("dc:title", cp.Title)
	text("dc:subject", cp.Subject)
	text("dc:creator", cp.Creator)
	text("cp:keywords", cp.Keywords)
	text("dc:language", cp.Language)
	date("dcterms:created", cp.Created)
	date("dcterms:modified", cp.Modified)
	sb.WriteString("</cp:coreProperties>\n")
	return sb.String()
}
