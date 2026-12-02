package omnidoc

import (
	"math"
	"strings"
	"testing"

	gendocx "github.com/nathanstitt/omnidoc/testdata/gen/docx"
)

// TestDOCXListNumberTab runs the list-number-tab fixture end to end and checks
// where markers and item text land, against the positions stated in the fixture.
func TestDOCXListNumberTab(t *testing.T) {
	var data []byte
	for _, f := range gendocx.Core {
		if f.Name == "list-number-tab" {
			data = f.Bytes()
		}
	}
	doc, err := OpenDOCXBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	lines := linesOf(doc.r.(*reflowRenderer).pages.Pages[0])
	at := func(what string, got, want float64) {
		t.Helper()
		if math.Abs(got-want) > 0.05 {
			t.Errorf("%s at %.2f, want %.2f", what, got, want)
		}
	}
	lineStart := func(s string) (placedRun, int, int) {
		t.Helper()
		for k, l := range lines {
			if i := strings.Index(string(l.text), strings.ReplaceAll(s, " ", "")); i >= 0 {
				return l, len([]rune(string(l.text)[:i])), k
			}
		}
		t.Fatalf("%q not laid out", s)
		return placedRun{}, 0, 0
	}
	l, i, _ := lineStart("Bullet text")
	at("bullet", l.x[0], 72)
	at("bullet text", l.x[i], 72+284.0/20)

	l, i, k := lineStart("Numbered item")
	at("number", l.x[0], 90)
	at("numbered text", l.x[i], 108)
	at("wrapped numbered line", lines[k+1].x[0], 108)

	l, i, _ = lineStart("Wide number")
	at("wide number", l.x[0], 99)
	at("text after a number wider than the hanging indent", l.x[i], 144)

	l, i, _ = lineStart("Level tab stop")
	at("text on the level's tab stop", l.x[i], 144)

	l, i, _ = lineStart("Space after")
	if gap := l.x[i] - l.right[i-1]; gap < 1 || gap > 5 {
		t.Errorf("suffix space: gap after the number %.2f, want one space", gap)
	}
	l, i, _ = lineStart("Nothing after")
	at("suffix nothing", l.x[i], l.right[i-1])
}
