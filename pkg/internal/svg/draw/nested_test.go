package draw

import (
	"image/color"
	"strings"
	"testing"
)

// A nested <svg> is a viewport: x/y/width/height place it (percentages of
// the parent viewport), its viewBox maps the content, and overflow decides
// whether the content is clipped: hidden (the default) and scroll clip,
// visible and auto do not.
func TestNestedSVGViewport(t *testing.T) {
	render := func(overflow string) func(x, y int) color.RGBA {
		attr := ""
		if overflow != "" {
			attr = ` overflow="` + overflow + `"`
		}
		img := renderSVG(t, `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100">
		  <svg x="25%" y="25%" width="50%" height="50%" viewBox="0 0 10 10"`+attr+`>
		    <rect x="-5" y="0" width="10" height="10" fill="red"/>
		  </svg>
		</svg>`, 100, 100)
		return func(x, y int) color.RGBA { return img.RGBAAt(x, y) }
	}
	red := color.RGBA{255, 0, 0, 255}
	white := color.RGBA{255, 255, 255, 255}
	for _, o := range []string{"", "hidden", "scroll"} {
		at := render(o)
		if !near(at(40, 50), red, 8) || !near(at(60, 50), white, 8) {
			t.Errorf("overflow=%q: inside the viewport = %v / %v, want red left, white right", o, at(40, 50), at(60, 50))
		}
		if !near(at(15, 50), white, 8) {
			t.Errorf("overflow=%q: left of the viewport = %v, want clipped (white)", o, at(15, 50))
		}
	}
	for _, o := range []string{"visible", "auto"} {
		if at := render(o); !near(at(15, 50), red, 8) {
			t.Errorf("overflow=%q: left of the viewport = %v, want the overflow drawn (red)", o, at(15, 50))
		}
	}
}

// A zero width disables the nested <svg>.
func TestNestedSVGZeroSize(t *testing.T) {
	img := renderSVG(t, `<svg xmlns="http://www.w3.org/2000/svg" width="20" height="20">
	  <svg width="0" height="20" overflow="visible"><rect width="20" height="20" fill="red"/></svg>
	</svg>`, 20, 20)
	if got := img.RGBAAt(10, 10); !near(got, color.RGBA{255, 255, 255, 255}, 8) {
		t.Errorf("zero-width nested svg drew %v, want nothing", got)
	}
}

// Without a Foreign painter, <foreignObject> content is skipped with a log
// line instead of vanishing silently.
func TestForeignObjectWithoutPainter(t *testing.T) {
	img, logs := renderFilterSVG(t, `<svg xmlns="http://www.w3.org/2000/svg" width="20" height="20">
	  <foreignObject width="20" height="20"><div xmlns="http://www.w3.org/1999/xhtml">x</div></foreignObject>
	</svg>`, 20, 20)
	if got := img.RGBAAt(10, 10); !near(got, color.RGBA{255, 255, 255, 255}, 8) {
		t.Errorf("drew %v without a painter", got)
	}
	found := false
	for _, l := range logs {
		if strings.Contains(l, "foreignObject") {
			found = true
		}
	}
	if !found {
		t.Errorf("logs = %q, want a note on the skipped <foreignObject>", logs)
	}
}
