package filter

import (
	"image"
	"testing"
)

func TestWindow1D(t *testing.T) {
	src := []float32{1, 1, 1, 0.5, 1, 1, 1}
	dst := make([]float32, len(src))
	window1D(dst, src, 1, false)
	// Erosion: the 0.5 spreads one step; the ends see the zero outside.
	want := []float32{0, 1, 0.5, 0.5, 0.5, 1, 0}
	for i := range want {
		if dst[i] != want[i] {
			t.Fatalf("erode = %v, want %v", dst, want)
		}
	}
	window1D(dst, []float32{0, 0, 0.5, 0, 0, 0, 0, 0}[:7], 2, true)
	want = []float32{0.5, 0.5, 0.5, 0.5, 0.5, 0, 0}
	for i := range want {
		if dst[i] != want[i] {
			t.Fatalf("dilate = %v, want %v", dst, want)
		}
	}
}

// Erosion eats a rectangle in by the radius on each axis; dilation grows it.
func TestMorphologyErodeDilate(t *testing.T) {
	in := NewBuffer(image.Rect(0, 0, 20, 20), SRGB)
	for y := 5; y < 15; y++ {
		for x := 5; x < 15; x++ {
			in.Set(x, y, 0, 0, 1, 1)
		}
	}
	er := Morphology(in, false, 2, 0, in.Bounds())
	if _, _, _, a := er.At(6, 6); a != 0 {
		t.Errorf("eroded x: alpha at (6,6) = %v, want 0", a)
	}
	if _, _, b, a := er.At(7, 5); a != 1 || b != 1 {
		t.Errorf("eroded x only: (7,5) = %v %v, want opaque blue", b, a)
	}
	di := Morphology(in, true, 1, 1, in.Bounds())
	if _, _, _, a := di.At(4, 4); a != 1 {
		t.Errorf("dilated: alpha at (4,4) = %v, want 1", a)
	}
	if _, _, _, a := di.At(3, 3); a != 0 {
		t.Errorf("dilated: alpha at (3,3) = %v, want 0", a)
	}
	if out := Morphology(in, false, 30, 30, in.Bounds()); out.Pix[len(out.Pix)/2+3] != 0 {
		t.Error("a window wider than the input should erode everything")
	}
}

// A translucent pixel next to an opaque one: dilation takes the larger
// premultiplied value per channel, so the color keeps to the alpha it had.
func TestMorphologyPremultiplied(t *testing.T) {
	in := NewBuffer(image.Rect(0, 0, 2, 1), SRGB)
	in.Set(0, 0, 1, 0, 0, 0.5) // half-transparent red
	in.Set(1, 0, 0, 0, 1, 1)   // opaque blue
	out := Morphology(in, true, 1, 0, in.Bounds())
	r, _, b, a := out.At(0, 0)
	// premultiplied max: R 0.5, B 1, A 1 -> straight 0.5, 1, 1
	if r != 0.5 || b != 1 || a != 1 {
		t.Errorf("dilated = r %v b %v a %v, want 0.5 1 1", r, b, a)
	}
}
