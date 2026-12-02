package font

import (
	"encoding/binary"
	"math"
	"testing"

	"github.com/nathanstitt/omnidoc/testdata/gen"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

// metricTables builds the three tables sfntLineMetrics reads.
func metricTables(upm, hAsc, hDesc, gap int, win *[2]int) map[string][]byte {
	head := make([]byte, 54)
	binary.BigEndian.PutUint16(head[18:], uint16(upm))
	hhea := make([]byte, 36)
	binary.BigEndian.PutUint16(hhea[4:], uint16(int16(hAsc)))
	binary.BigEndian.PutUint16(hhea[6:], uint16(int16(hDesc)))
	binary.BigEndian.PutUint16(hhea[8:], uint16(int16(gap)))
	t := map[string][]byte{"head": head, "hhea": hhea}
	if win != nil {
		os2 := make([]byte, 96)
		binary.BigEndian.PutUint16(os2[74:], uint16(win[0]))
		binary.BigEndian.PutUint16(os2[76:], uint16(win[1]))
		t["OS/2"] = os2
	}
	return t
}

// The GDI derivation: win ascent/descent, plus the part of the hhea line gap the
// win metrics do not already cover, above the text.
func TestSFNTLineMetrics(t *testing.T) {
	for _, c := range []struct {
		name            string
		tables          map[string][]byte
		ascent, descent float64
	}{
		// Arial: hhea and win agree, so the whole gap is external leading.
		{"arial", metricTables(2048, 1854, -434, 67, &[2]int{1854, 434}), 1921.0 / 2048, 434.0 / 2048},
		// Calibri: win metrics already exceed hhea by more than the gap: no leading.
		{"calibri", metricTables(2048, 1536, -512, 452, &[2]int{1950, 550}), 1950.0 / 2048, 550.0 / 2048},
		// No OS/2 (legal on the Mac): hhea ascender plus gap, descender.
		{"no os2", metricTables(1000, 800, -200, 100, nil), 0.9, 0.2},
	} {
		a, d, ok := sfntLineMetrics(BuildSFNT(0x00010000, c.tables))
		if !ok || !near(a, c.ascent) || !near(d, c.descent) {
			t.Errorf("%s: got (%v, %v, %v), want (%v, %v)", c.name, a, d, ok, c.ascent, c.descent)
		}
	}
	if _, _, ok := sfntLineMetrics([]byte("not a font")); ok {
		t.Error("garbage reported line metrics")
	}
}

// Real faces read their own tables (Roboto's win metrics, not its smaller hhea);
// bundled substitutes report the font they are metric-compatible with, so a
// line of "Arial" is Word's 1.15 em even though Heros is drawn.
func TestFaceLineMetrics(t *testing.T) {
	roboto, err := LoadSFNT(gen.RobotoTTF())
	if err != nil {
		t.Fatal(err)
	}
	cff, err := LoadSFNT(gen.SourceSansOTF())
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name            string
		face            *Face
		ascent, descent float64
	}{
		{"Roboto", roboto, 1946.0 / 2048, 512.0 / 2048},
		{"Source Sans 3 (CFF)", cff, 1.0, 0.326},
	}
	for _, sub := range []struct {
		family          string
		ascent, descent float64
	}{
		{"Arial", 1921.0 / 2048, 434.0 / 2048},
		{"Calibri", 1921.0 / 2048, 434.0 / 2048}, // drawn with Heros, laid out as its Arial twin
		{"Times New Roman", 1912.0 / 2048, 443.0 / 2048},
		{"Courier New", 1705.0 / 2048, 615.0 / 2048}, // Inconsolata's own tables are overridden
	} {
		for _, st := range []Style{{}, {Bold: true, Italic: true}} {
			f, ok := LoadStandard(sub.family, st)
			if !ok {
				t.Fatalf("no bundled face for %s", sub.family)
			}
			cases = append(cases, struct {
				name            string
				face            *Face
				ascent, descent float64
			}{sub.family, f, sub.ascent, sub.descent})
		}
	}
	for _, c := range cases {
		a, d, ok := c.face.LineMetrics()
		if !ok || !near(a, c.ascent) || !near(d, c.descent) {
			t.Errorf("%s: LineMetrics = (%v, %v, %v), want (%v, %v)", c.name, a, d, ok, c.ascent, c.descent)
		}
	}
}
