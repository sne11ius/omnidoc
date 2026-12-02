package paint

import (
	"testing"

	"github.com/nathanstitt/omnidoc/pkg/internal/layout"
	"github.com/nathanstitt/omnidoc/pkg/internal/render"
)

// navDev is a Device that also implements Navigator, recording what it receives.
// The embedded nil render.Device panics if paint calls any drawing method, which
// is the point: an anchor must not draw.
type navDev struct {
	render.Device
	got []layout.AnchorItem
	xy  [][2]float64
}

func (d *navDev) Anchor(a layout.AnchorItem, x, y float64) {
	d.got = append(d.got, a)
	d.xy = append(d.xy, [2]float64{x, y})
}

// TestAnchorReachesNavigatorInDeviceSpace: an anchor inside a transform bracket is
// handed to a Navigator mapped through the bracket's matrix AND the page matrix,
// exactly as a glyph at the same spot would be.
func TestAnchorReachesNavigatorInDeviceSpace(t *testing.T) {
	pg := &layout.Page{WidthPt: 100, HeightPt: 100, Items: []layout.Item{
		{Kind: layout.AnchorKind, Anchor: &layout.AnchorItem{XPt: 5, YPt: 7, Level: 1, Title: "a", Order: 1}},
		{Kind: layout.TransformPushKind, Transform: render.Translate(40, 0)},
		{Kind: layout.AnchorKind, Anchor: &layout.AnchorItem{XPt: 5, YPt: 7, Level: 2, Title: "b", Order: 2}},
		{Kind: layout.TransformPopKind},
	}}
	dev := &navDev{}
	PaintPage(dev, pg, render.Scale(2, 2))
	if len(dev.got) != 2 || dev.got[0].Title != "a" || dev.got[1].Title != "b" {
		t.Fatalf("navigator got %+v", dev.got)
	}
	if dev.xy[0] != [2]float64{10, 14} || dev.xy[1] != [2]float64{90, 14} {
		t.Errorf("device positions %v, want [[10 14] [90 14]]", dev.xy)
	}
}

// TestAnchorIgnoredByDrawingDevice: a Device without the Navigator capability
// receives nothing for an anchor (the embedded nil Device would panic on any call).
func TestAnchorIgnoredByDrawingDevice(t *testing.T) {
	pg := &layout.Page{WidthPt: 100, HeightPt: 100, Items: []layout.Item{
		{Kind: layout.AnchorKind, Anchor: &layout.AnchorItem{XPt: 5, YPt: 7, Level: 1, Order: 1}},
	}}
	PaintPage(&glyphRouteDev{}, pg, render.Identity)
}
