package filter

import (
	"image"
	"math"
)

// TransferKind names a feComponentTransfer channel function's type.
type TransferKind int

const (
	// TransferIdentity leaves the channel unchanged; it is also what an
	// absent function, a missing or invalid type, and an empty table mean.
	TransferIdentity TransferKind = iota
	// TransferTable interpolates linearly between the table's values.
	TransferTable
	// TransferDiscrete steps through the table's values.
	TransferDiscrete
	// TransferLinear is slope*C + intercept.
	TransferLinear
	// TransferGamma is amplitude*pow(C, exponent) + offset.
	TransferGamma
)

// TransferFunc is one channel's function in feComponentTransfer (Filter
// Effects 1 §15.11).
type TransferFunc struct {
	Kind                        TransferKind
	Table                       []float32
	Slope, Intercept            float32
	Amplitude, Exponent, Offset float32
}

// apply maps one channel value in [0,1] through f, clamped to [0,1].
func (f TransferFunc) apply(c float32) float32 {
	switch f.Kind {
	case TransferTable:
		n := len(f.Table) - 1
		if n < 0 {
			return c
		}
		if n == 0 || c >= 1 {
			return clamp01(f.Table[n])
		}
		k := int(c * float32(n))
		v0, v1 := f.Table[k], f.Table[k+1]
		return clamp01(v0 + (c-float32(k)/float32(n))*float32(n)*(v1-v0))
	case TransferDiscrete:
		n := len(f.Table)
		if n == 0 {
			return c
		}
		k := int(c * float32(n))
		if k >= n {
			k = n - 1
		}
		return clamp01(f.Table[k])
	case TransferLinear:
		return clamp01(f.Slope*c + f.Intercept)
	case TransferGamma:
		return clamp01(f.Amplitude*float32(math.Pow(float64(c), float64(f.Exponent))) + f.Offset)
	}
	return c
}

// ComponentTransfer maps each channel of every pixel of in through its own
// function, clipped to subregion — the feComponentTransfer primitive. Like
// feColorMatrix it works on straight (un-premultiplied) values, which Buffer
// already holds. Transparent pixels are mapped too: a function that lifts
// alpha above zero makes them visible, as the spec has it.
func ComponentTransfer(in *Buffer, r, g, b, a TransferFunc, subregion image.Rectangle) *Buffer {
	space := LinearRGB
	if in != nil {
		space = in.Space
	}
	out := NewBuffer(subregion, space)
	if in == nil {
		return out
	}
	for y := subregion.Min.Y; y < subregion.Max.Y; y++ {
		for x := subregion.Min.X; x < subregion.Max.X; x++ {
			cr, cg, cb, ca := in.At(x, y)
			nr, ng, nb, na := r.apply(cr), g.apply(cg), b.apply(cb), a.apply(ca)
			if na == 0 && nr == 0 && ng == 0 && nb == 0 {
				continue
			}
			out.Set(x, y, nr, ng, nb, na)
		}
	}
	return out
}
