package font

import (
	"testing"

	gcss "github.com/nathanstitt/omnidoc/pkg/internal/css"
	pkgfont "github.com/nathanstitt/omnidoc/pkg/internal/font"
)

// A family declared semibold first must still give regular text its regular face,
// and each weight the nearest face by the CSS font-weight rules.
func TestBestFirstNumericWeight(t *testing.T) {
	faces := []gcss.FontFace{
		{Weight: "600"}, {Weight: "600", Style: "italic"},
		{Weight: "700"}, {Weight: "700", Style: "italic"},
		{Weight: "400"}, {Weight: "400", Style: "italic"},
	}
	cases := []struct {
		style      pkgfont.Style
		wantWeight string
		wantItalic bool
	}{
		{pkgfont.Style{}, "400", false},
		{pkgfont.Style{Weight: 400}, "400", false},
		{pkgfont.Style{Bold: true, Weight: 600}, "600", false},
		{pkgfont.Style{Bold: true}, "700", false},
		{pkgfont.Style{Weight: 300}, "400", false},
		{pkgfont.Style{Weight: 500}, "400", false},
		{pkgfont.Style{Bold: true, Weight: 650}, "700", false},
		{pkgfont.Style{Bold: true, Weight: 900}, "700", false},
		{pkgfont.Style{Italic: true, Weight: 400}, "400", true},
		// A caller that set only Bold wins over a stale weight.
		{pkgfont.Style{Bold: true, Weight: 400}, "700", false},
	}
	for _, c := range cases {
		got := bestFirst(faces, c.style)[0]
		if got.Weight != c.wantWeight || (got.Style == "italic") != c.wantItalic {
			t.Errorf("%+v: got %s %q, want %s italic=%v", c.style, got.Weight, got.Style, c.wantWeight, c.wantItalic)
		}
	}
	variable := []gcss.FontFace{{Weight: "400"}, {Weight: "100 900"}}
	if got := bestFirst(variable, pkgfont.Style{Weight: 300})[0]; got.Weight != "100 900" {
		t.Errorf("weight 300 against a 100-900 range: got %s", got.Weight)
	}
}
