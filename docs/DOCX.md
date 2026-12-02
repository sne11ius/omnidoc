# DOCX — status and open work

Shipped features are inventoried in [../FEATURES.md](../FEATURES.md); this file holds what is
NOT done.

- **Table style cell margins and inside borders** — a table style's `w:tblCellMar` and
  `w:insideH`/`w:insideV` are not applied, so rows are shorter than Word's (measured on a real-world
  document: 11.2pt against WordCraft's 17.7pt for a 3pt/3pt cell margin and a 0.5pt rule).
- **Paragraph mark formatting** — the mark's `w:pPr/w:rPr` is not modelled; an empty paragraph
  takes its height from the paragraph style's font rather than the mark's.
- **DOCX fonts** — de-obfuscate embedded `word/fonts/*` (improves bold/italic fidelity, BACKLOG M5);
  give DOCX the installed-font default (a caller's provider is honoured, but without one DOCX
  resolves bundled-only, M10); resolve theme fonts (`w:asciiTheme` and friends) and pick the family
  per character from the `w:eastAsia`/`w:cs` slots (M11).
- **Page-number fields beyond the default header and footer** — body fields keep their stored
  result, pagination is not split by section (restarts, per-section formats, `SECTIONPAGES`,
  first-page and even-page headers), and several number formats are unimplemented. BACKLOG
  M6–M8 has each with its reason.
- **Tab stop gaps** — `w:ptab`, bar stops, RTL paragraphs and intrinsic sizing
  fall back to simpler behaviour; BACKLOG M9.
