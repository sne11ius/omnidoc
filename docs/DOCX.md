# DOCX — status and open work

Shipped features are inventoried in [../FEATURES.md](../FEATURES.md); this file holds what is
NOT done.

- **DOCX fonts** — de-obfuscate embedded `word/fonts/*` (improves bold/italic fidelity), and give
  DOCX the system-font default (it currently resolves bundled-only; the `OSFontProvider` seam exists,
  it is just not installed in `docxDocument`).
- **Page-number fields beyond the default header and footer** — body fields keep their stored
  result, pagination is not split by section (restarts, per-section formats, `SECTIONPAGES`,
  first-page and even-page headers), and several number formats are unimplemented. BACKLOG
  M6–M8 has each with its reason.
- **Tab stop gaps** — `w:ptab`, bar stops, list suffix tabs, RTL paragraphs and intrinsic sizing
  fall back to simpler behaviour; BACKLOG M9.
