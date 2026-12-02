# DOCX — status and open work

Shipped features are inventoried in [../FEATURES.md](../FEATURES.md); this file holds what is
NOT done.

- **DOCX fonts** — de-obfuscate embedded `word/fonts/*` (improves bold/italic fidelity, BACKLOG M5);
  give DOCX the installed-font default (a caller's provider is honoured, but without one DOCX
  resolves bundled-only, M6); resolve theme fonts (`w:asciiTheme` and friends) and pick the family
  per character from the `w:eastAsia`/`w:cs` slots (M7).
