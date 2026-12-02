# DOCX — status and open work

Shipped features are inventoried in [../FEATURES.md](../FEATURES.md); this file holds what is
NOT done.

- **DOCX fonts** — de-obfuscate embedded `word/fonts/*` (improves bold/italic fidelity, BACKLOG M5);
  give DOCX the installed-font default (a caller's provider is honoured, but without one DOCX
  resolves bundled-only, M10); resolve theme fonts (`w:asciiTheme` and friends) and pick the family
  per character from the `w:eastAsia`/`w:cs` slots (M11).
- **Page-number fields beyond the default header and footer** — body fields keep their stored
  result, pagination is not split by section (restarts, per-section formats, `SECTIONPAGES`,
  first-page and even-page headers), and several number formats are unimplemented. BACKLOG
  M6–M8 has each with its reason.
- **Tab stop gaps** — `w:ptab`, bar stops, list suffix tabs, RTL paragraphs and intrinsic sizing
  fall back to simpler behaviour; BACKLOG M9.
