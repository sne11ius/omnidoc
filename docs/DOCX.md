# DOCX — status and open work

Shipped features are inventoried in [../FEATURES.md](../FEATURES.md); this file holds what is
NOT done.

- **Table style cell margins and inside borders** — a table style's `w:tblCellMar` and
  `w:insideH`/`w:insideV` are not applied, so rows are shorter than Word's (measured on a real-world
  document: 11.2pt against WordCraft's 17.7pt for a 3pt/3pt cell margin and a 0.5pt rule).
- **Paragraph mark formatting** — the mark's `w:pPr/w:rPr` is not modelled; an empty paragraph
  takes its height from the paragraph style's font rather than the mark's.

- **DOCX fonts** — de-obfuscate embedded `word/fonts/*` (improves bold/italic fidelity), and give
  DOCX the system-font default (it currently resolves bundled-only; the `OSFontProvider` seam exists,
  it is just not installed in `docxDocument`).
