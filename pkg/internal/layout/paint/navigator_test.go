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
	got   []layout.AnchorItem
	xy    [][2]float64
	links []layout.LinkItem
	quads [][4]render.Point
}

func (d *navDev) Anchor(a layout.AnchorItem, x, y float64) {
	d.got = append(d.got, a)
	d.xy = append(d.xy, [2]float64{x, y})
}

func (d *navDev) Link(l layout.LinkItem, quad [4]render.Point) {
	d.links = append(d.links, l)
	d.quads = append(d.quads, quad)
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

// TestLinkReachesNavigatorAsDeviceQuad: a link rectangle inside a rotation arrives
// as its four corners mapped through the bracket and the page matrix, clockwise
// from the laid-out top-left, with the target intact.
func TestLinkReachesNavigatorAsDeviceQuad(t *testing.T) {
	pg := &layout.Page{WidthPt: 100, HeightPt: 100, Items: []layout.Item{
		{Kind: layout.TransformPushKind, Transform: render.Matrix{A: 0, B: 1, C: -1, D: 0}}, // 90° clockwise in Y-down space
		{Kind: layout.LinkKind, Link: &layout.LinkItem{XPt: 10, YPt: 0, WPt: 20, HPt: 5, URI: "https://example.com/"}},
		{Kind: layout.TransformPopKind},
	}}
	dev := &navDev{}
	PaintPage(dev, pg, render.Identity)
	if len(dev.links) != 1 || dev.links[0].URI != "https://example.com/" {
		t.Fatalf("navigator got %+v", dev.links)
	}
	want := [4]render.Point{{X: 0, Y: 10}, {X: 0, Y: 30}, {X: -5, Y: 30}, {X: -5, Y: 10}}
	if dev.quads[0] != want {
		t.Errorf("quad %v, want %v", dev.quads[0], want)
	}
}
