package filter

import "image"

// Morphology erodes (the component-wise minimum) or dilates (the maximum) in
// over a window of (2rx+1) x (2ry+1) pixels, clipped to subregion — the
// feMorphology primitive. It works on premultiplied values, so a pixel's
// color cannot outlive its alpha, and everything outside in counts as
// transparent black: erosion eats in from the edges. The rectangle is
// separable, a row pass then a column pass, each linear in the row length
// whatever the radius (van Herk/Gil-Werman).
func Morphology(in *Buffer, dilate bool, rx, ry int, subregion image.Rectangle) *Buffer {
	space := LinearRGB
	if in != nil {
		space = in.Space
	}
	out := NewBuffer(subregion, space)
	if in == nil || subregion.Empty() {
		return out
	}
	// A window wider than the input always reaches past it: erosion leaves
	// nothing. A radius beyond the span of input and subregion together
	// changes no window's content, so it is capped there.
	if !dilate && (2*rx+1 > in.Rect.Dx() || 2*ry+1 > in.Rect.Dy()) {
		return out
	}
	spanX := max(in.Rect.Max.X, subregion.Max.X) - min(in.Rect.Min.X, subregion.Min.X)
	spanY := max(in.Rect.Max.Y, subregion.Max.Y) - min(in.Rect.Min.Y, subregion.Min.Y)
	rx, ry = max(0, min(rx, spanX)), max(0, min(ry, spanY))
	w, h := subregion.Dx(), subregion.Dy()
	y0 := subregion.Min.Y - ry // first row the column pass reads
	rows := h + 2*ry

	// Row pass: premultiplied channels of each needed row, windowed along x.
	pass := make([][]float32, 4) // [channel][row*w + x]
	for c := range pass {
		pass[c] = make([]float32, rows*w)
	}
	var src [4][]float32
	for c := range src {
		src[c] = make([]float32, w+2*rx)
	}
	dst := make([]float32, w+2*rx)
	for j := 0; j < rows; j++ {
		y := y0 + j
		if y < in.Rect.Min.Y || y >= in.Rect.Max.Y {
			continue // transparent row: zeros
		}
		for i := 0; i < w+2*rx; i++ {
			r, g, b, a := in.At(subregion.Min.X-rx+i, y)
			src[0][i], src[1][i], src[2][i], src[3][i] = r*a, g*a, b*a, a
		}
		for c := 0; c < 4; c++ {
			window1D(dst, src[c], rx, dilate)
			copy(pass[c][j*w:(j+1)*w], dst[rx:rx+w])
		}
	}

	// Column pass, then back to straight alpha.
	col := make([]float32, rows)
	colOut := make([]float32, rows)
	var px [4][]float32
	for c := range px {
		px[c] = make([]float32, w*h)
	}
	for c := 0; c < 4; c++ {
		for x := 0; x < w; x++ {
			for j := 0; j < rows; j++ {
				col[j] = pass[c][j*w+x]
			}
			window1D(colOut, col, ry, dilate)
			for j := 0; j < h; j++ {
				px[c][j*w+x] = colOut[ry+j]
			}
		}
	}
	for j := 0; j < h; j++ {
		for x := 0; x < w; x++ {
			k := j*w + x
			a := px[3][k]
			if a <= 0 {
				continue
			}
			out.Set(subregion.Min.X+x, subregion.Min.Y+j,
				clamp01(px[0][k]/a), clamp01(px[1][k]/a), clamp01(px[2][k]/a), clamp01(a))
		}
	}
	return out
}

// window1D sets dst[i] to the minimum (or, dilating, the maximum) of
// src[i-r..i+r], src being zero outside its bounds. Blocks of 2r+1 carry a
// running extreme from the left and from the right; any window spans the
// end of one block and the start of the next, so it is the extreme of two
// lookups.
func window1D(dst, src []float32, r int, dilate bool) {
	if r == 0 {
		copy(dst, src)
		return
	}
	op := func(a, b float32) float32 {
		if dilate == (a > b) {
			return a
		}
		return b
	}
	n, win := len(src), 2*r+1
	m := ((n + 2*r + win - 1) / win) * win
	pad := make([]float32, m)
	copy(pad[r:], src)
	fwd := make([]float32, m)
	back := make([]float32, m)
	for i := 0; i < m; i++ {
		if i%win == 0 {
			fwd[i] = pad[i]
		} else {
			fwd[i] = op(fwd[i-1], pad[i])
		}
	}
	for i := m - 1; i >= 0; i-- {
		if i%win == win-1 {
			back[i] = pad[i]
		} else {
			back[i] = op(back[i+1], pad[i])
		}
	}
	for i := 0; i < n; i++ {
		dst[i] = op(back[i], fwd[i+win-1])
	}
}
