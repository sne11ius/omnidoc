package filter

import (
	"image"
	"math"
	"testing"
)

func TestTransferFuncApply(t *testing.T) {
	cases := []struct {
		name string
		f    TransferFunc
		in   float32
		want float32
	}{
		{"identity", TransferFunc{}, 0.3, 0.3},
		{"table interpolates", TransferFunc{Kind: TransferTable, Table: []float32{0, 1, 0}}, 0.25, 0.5},
		{"table at 1 is the last value", TransferFunc{Kind: TransferTable, Table: []float32{0, 1, 0}}, 1, 0},
		{"table with one value is constant", TransferFunc{Kind: TransferTable, Table: []float32{0.7}}, 0.1, 0.7},
		{"empty table is the identity", TransferFunc{Kind: TransferTable}, 0.4, 0.4},
		{"discrete steps", TransferFunc{Kind: TransferDiscrete, Table: []float32{0.2, 0.8}}, 0.49, 0.2},
		{"discrete at 1 is the last value", TransferFunc{Kind: TransferDiscrete, Table: []float32{0.2, 0.8}}, 1, 0.8},
		{"linear", TransferFunc{Kind: TransferLinear, Slope: 0.5, Intercept: 0.25}, 0.5, 0.5},
		{"linear clamps", TransferFunc{Kind: TransferLinear, Slope: 4}, 0.5, 1},
		{"gamma", TransferFunc{Kind: TransferGamma, Amplitude: 2, Exponent: 2, Offset: 0.1}, 0.5, 0.6},
		{"table clamps", TransferFunc{Kind: TransferTable, Table: []float32{-1, 2}}, 0, 0},
	}
	for _, c := range cases {
		if got := c.f.apply(c.in); math.Abs(float64(got-c.want)) > 1e-6 {
			t.Errorf("%s: apply(%v) = %v, want %v", c.name, c.in, got, c.want)
		}
	}
}

// Each channel takes its own function, on straight values, and a function
// that lifts alpha makes a transparent pixel visible.
func TestComponentTransferPerChannel(t *testing.T) {
	in := NewBuffer(image.Rect(0, 0, 2, 1), SRGB)
	in.Set(0, 0, 0.5, 0.5, 0.5, 0.5)
	id := TransferFunc{}
	out := ComponentTransfer(in,
		TransferFunc{Kind: TransferLinear, Slope: 2},
		id,
		TransferFunc{Kind: TransferTable, Table: []float32{1, 0}},
		TransferFunc{Kind: TransferLinear, Slope: 1, Intercept: 0.25},
		in.Bounds())
	r, g, b, a := out.At(0, 0)
	if r != 1 || g != 0.5 || b != 0.5 || a != 0.75 {
		t.Errorf("pixel = %v %v %v %v, want 1 0.5 0.5 0.75", r, g, b, a)
	}
	if _, _, _, a := out.At(1, 0); a != 0.25 {
		t.Errorf("transparent pixel alpha = %v, want 0.25", a)
	}
	if out.Space != SRGB {
		t.Errorf("space = %v, want the input's", out.Space)
	}
}
