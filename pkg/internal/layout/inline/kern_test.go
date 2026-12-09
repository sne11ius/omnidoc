package inline

import (
	"os"
	"testing"

	pkgfont "github.com/nathanstitt/omnidoc/pkg/internal/font"
)

// TestKernedAdvances: a kerning pair narrows "AV" against the plain advances, and a
// pair the font does not kern keeps them.
func TestKernedAdvances(t *testing.T) {
	data, err := os.ReadFile("../../../../testdata/gen/fonts/DejaVuSans.ttf")
	if err != nil {
		t.Fatal(err)
	}
	face, err := pkgfont.LoadSFNT(data)
	if err != nil {
		t.Fatal(err)
	}
	plain := func(s string) (sum float64) {
		for _, r := range s {
			_, adv, _ := face.Glyph(r)
			sum += adv
		}
		return sum
	}
	kerned := func(s string) (sum float64) {
		adv := kernedAdvances(face, []rune(s))
		if adv == nil {
			t.Fatalf("no kerned advances for %q", s)
		}
		for _, a := range adv {
			sum += a
		}
		return sum
	}
	if k, p := kerned("AV"), plain("AV"); k >= p {
		t.Errorf("AV kerned %.4f em, want less than plain %.4f em", k, p)
	}
	if k, p := kerned("nn"), plain("nn"); k != p {
		t.Errorf("nn kerned %.4f em, want plain %.4f em", k, p)
	}
}
