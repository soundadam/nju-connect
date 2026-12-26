package desktopui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
)

// IconState represents the four distinct system tray states.
type IconState string

const (
	IconConnected      IconState = "connected"
	IconInProgress     IconState = "in_progress"
	IconNeedsAttention IconState = "needs_attention"
	IconInactive       IconState = "inactive"
)

type rgbColor struct {
	r, g, b, a float64
}

func (c rgbColor) over(dst rgbColor) rgbColor {
	outA := c.a + dst.a*(1-c.a)
	if outA <= 1e-6 {
		return rgbColor{}
	}
	return rgbColor{
		r: (c.r*c.a + dst.r*dst.a*(1-c.a)) / outA,
		g: (c.g*c.a + dst.g*dst.a*(1-c.a)) / outA,
		b: (c.b*c.a + dst.b*dst.a*(1-c.a)) / outA,
		a: outA,
	}
}

// RenderTrayIconImage renders a crisp 4x supersampled anti-aliased shield + NJU arch
// tray icon with a shape-distinct status badge for size x size pixels.
func RenderTrayIconImage(state IconState, size int) *image.NRGBA {
	if size <= 0 {
		size = 32
	}
	img := image.NewNRGBA(image.Rect(0, 0, size, size))

	var shieldPrimary, shieldSecondary, badgeFill rgbColor
	switch state {
	case IconConnected:
		// NJU plum shield with emerald connected badge.
		shieldPrimary = rgbColor{r: 0.42, g: 0.14, b: 0.50, a: 1.0}
		shieldSecondary = rgbColor{r: 0.31, g: 0.10, b: 0.38, a: 1.0}
		badgeFill = rgbColor{r: 0.16, g: 0.78, b: 0.25, a: 1.0}
	case IconInProgress:
		// Warm amber/plum active shield with amber badge.
		shieldPrimary = rgbColor{r: 0.55, g: 0.27, b: 0.52, a: 1.0}
		shieldSecondary = rgbColor{r: 0.42, g: 0.19, b: 0.41, a: 1.0}
		badgeFill = rgbColor{r: 1.00, g: 0.62, b: 0.04, a: 1.0}
	case IconNeedsAttention:
		// Alert shield with high-contrast red exclamation badge.
		shieldPrimary = rgbColor{r: 0.52, g: 0.15, b: 0.25, a: 1.0}
		shieldSecondary = rgbColor{r: 0.39, g: 0.10, b: 0.18, a: 1.0}
		badgeFill = rgbColor{r: 1.00, g: 0.23, b: 0.19, a: 1.0}
	default:
		// Muted slate-gray inactive shield.
		shieldPrimary = rgbColor{r: 0.48, g: 0.49, b: 0.54, a: 0.92}
		shieldSecondary = rgbColor{r: 0.38, g: 0.39, b: 0.44, a: 0.92}
		badgeFill = rgbColor{r: 0.52, g: 0.53, b: 0.58, a: 1.0}
	}

	const samples = 4
	invSamples2 := 1.0 / float64(samples*samples)

	for py := 0; py < size; py++ {
		for px := 0; px < size; px++ {
			var accR, accG, accB, accA float64
			for sy := 0; sy < samples; sy++ {
				for sx := 0; sx < samples; sx++ {
					// Normalized coordinate in [0, 32] virtual canvas.
					u := ((float64(px) + (float64(sx)+0.5)/samples) / float64(size)) * 32.0
					v := ((float64(py) + (float64(sy)+0.5)/samples) / float64(size)) * 32.0
					sample := sampleTrayPixel(u, v, state, shieldPrimary, shieldSecondary, badgeFill)
					accR += sample.r * sample.a
					accG += sample.g * sample.a
					accB += sample.b * sample.a
					accA += sample.a
				}
			}
			alpha := accA * invSamples2
			if alpha > 1e-4 {
				r := clampByte((accR * invSamples2) / alpha)
				g := clampByte((accG * invSamples2) / alpha)
				b := clampByte((accB * invSamples2) / alpha)
				a := clampByte(alpha)
				img.SetNRGBA(px, py, color.NRGBA{R: r, G: g, B: b, A: a})
			}
		}
	}
	return img
}

func sampleTrayPixel(x, y float64, state IconState, primary, secondary, badgeFill rgbColor) rgbColor {
	var out rgbColor
	white := rgbColor{r: 1, g: 1, b: 1, a: 1}

	// 1. Shield silhouette centered at x=14.8, y in [2.6, 28.4] (leaving room for bottom-right badge).
	if insideShield(x, y, 14.8, 2.6, 26.8, 24.4) {
		t := math.Max(0, math.Min(1, (y-2.6)/24.4))
		fill := rgbColor{
			r: primary.r*(1-t) + secondary.r*t,
			g: primary.g*(1-t) + secondary.g*t,
			b: primary.b*(1-t) + secondary.b*t,
			a: primary.a,
		}
		if state == IconInactive {
			// Hollow outline shield for inactive state so shape alone communicates Off.
			if !insideShield(x, y, 14.8, 5.0, 22.0, 19.6) {
				out = fill
			} else if insideArchMotif(x, y, 14.8, 15.2) {
				out = fill
			}
		} else {
			out = fill
			// Subtle bright top rim highlight.
			if !insideShield(x, y, 14.8, 3.8, 24.6, 22.0) && y < 15.0 {
				rim := rgbColor{r: 1, g: 1, b: 1, a: 0.22}
				out = rim.over(out)
			}
			// Left-half split effect for in-progress state.
			if state == IconInProgress && x > 14.8 && insideShield(x, y, 14.8, 4.8, 22.2, 20.0) {
				dim := rgbColor{r: 0.18, g: 0.12, b: 0.22, a: 0.35}
				out = dim.over(out)
			}
			// Crisp white NJU gate/arch motif inside the shield.
			if insideArchMotif(x, y, 14.8, 15.2) {
				out = white.over(out)
			}
		}
	}

	// 2. Status badge at bottom-right (cx=23.8, cy=23.6, r=6.6).
	const bx, by, br = 23.8, 23.6, 6.4
	dist := math.Hypot(x-bx, y-by)
	if state != IconInactive {
		if dist <= br+1.3 {
			// Dark/white halo cutout ring separating badge from shield.
			halo := rgbColor{r: 1, g: 1, b: 1, a: 0.94}
			out = halo.over(out)
		}
		if dist <= br {
			out = badgeFill.over(out)
			switch state {
			case IconConnected:
				// Checkmark glyph inside emerald badge.
				if distToSegment(x, y, bx-2.7, by+0.1, bx-0.7, by+2.1) <= 1.05 ||
					distToSegment(x, y, bx-0.7, by+2.1, bx+2.9, by-2.0) <= 1.05 {
					out = white.over(out)
				}
			case IconInProgress:
				// Three-dot / pulse bar glyph inside amber badge.
				if math.Hypot(x-(bx-2.4), y-by) <= 1.0 ||
					math.Hypot(x-bx, y-by) <= 1.0 ||
					math.Hypot(x-(bx+2.4), y-by) <= 1.0 {
					out = white.over(out)
				}
			case IconNeedsAttention:
				// Exclamation mark (!) inside red badge.
				if distToSegment(x, y, bx, by-3.0, bx, by+0.5) <= 1.05 ||
					math.Hypot(x-bx, y-(by+2.8)) <= 1.1 {
					out = white.over(out)
				}
			}
		}
	} else {
		// Inactive slash badge at bottom-right so tray state is unmistakable.
		if dist <= 5.4 {
			halo := rgbColor{r: 1, g: 1, b: 1, a: 0.9}
			out = halo.over(out)
		}
		if dist <= 4.3 {
			out = badgeFill.over(out)
			if distToSegment(x, y, bx-1.8, by, bx+1.8, by) <= 0.95 {
				out = white.over(out)
			}
		}
	}

	return out
}

// insideShield evaluates a classic crest/shield shape centered horizontally at cx.
func insideShield(x, y, cx, top, width, height float64) bool {
	if y < top || y > top+height {
		return false
	}
	halfW := width * 0.5
	dx := math.Abs(x - cx)
	t := (y - top) / height // 0 at top, 1 at bottom tip

	// Gently arched crown along the top edge.
	crownOffset := 0.08 * (1.0 - math.Min(1.0, dx/math.Max(halfW, 0.01)))
	if t < crownOffset {
		return false
	}

	var maxDX float64
	if t < 0.48 {
		// Upper shield walls taper slightly outward then straight.
		maxDX = halfW * (0.94 + 0.06*(t/0.48))
	} else {
		// Lower curve tapering smoothly to the shield point at t=1.
		u := (t - 0.48) / 0.52
		maxDX = halfW * math.Pow(math.Max(0, 1.0-u*u), 0.68)
	}
	return dx <= maxDX
}

// insideArchMotif draws the stylized NJU gate pillars + central arch from site/img/menubar.svg.
func insideArchMotif(x, y, cx, cy float64) bool {
	// Outer pillars
	if distToSegment(x, y, cx-5.2, cy-3.2, cx-5.2, cy+3.6) <= 0.95 {
		return true
	}
	if distToSegment(x, y, cx+5.2, cy-3.2, cx+5.2, cy+3.6) <= 0.95 {
		return true
	}
	// Top lintel beam
	if distToSegment(x, y, cx-6.0, cy-3.2, cx+6.0, cy-3.2) <= 0.92 {
		return true
	}
	// Central arch legs + semi-circular arch
	archR := 2.5
	archCY := cy - 0.1
	if y >= archCY && y <= cy+3.6 {
		if math.Abs(math.Abs(x-cx)-archR) <= 0.9 {
			return true
		}
	} else if y < archCY {
		d := math.Hypot(x-cx, y-archCY)
		if math.Abs(d-archR) <= 0.9 {
			return true
		}
	}
	return false
}

func distToSegment(px, py, x1, y1, x2, y2 float64) float64 {
	vx, vy := x2-x1, y2-y1
	wx, wy := px-x1, py-y1
	len2 := vx*vx + vy*vy
	if len2 <= 1e-9 {
		return math.Hypot(px-x1, py-y1)
	}
	t := math.Max(0, math.Min(1, (wx*vx+wy*vy)/len2))
	projX := x1 + t*vx
	projY := y1 + t*vy
	return math.Hypot(px-projX, py-projY)
}

func clampByte(v float64) uint8 {
	n := int(math.Round(v * 255.0))
	if n < 0 {
		return 0
	}
	if n > 255 {
		return 255
	}
	return uint8(n)
}

// RenderTrayIconBGRA returns premultiplied 32-bit BGRA top-down pixels suitable
// for Win32 CreateDIBSection / CreateIconIndirect.
func RenderTrayIconBGRA(state IconState, size int) []byte {
	img := RenderTrayIconImage(state, size)
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	out := make([]byte, w*h*4)
	idx := 0
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := img.NRGBAAt(x, y)
			a := uint16(c.A)
			// Premultiplied BGRA for crisp Win32 alpha compositing.
			out[idx+0] = uint8((uint16(c.B)*a + 127) / 255)
			out[idx+1] = uint8((uint16(c.G)*a + 127) / 255)
			out[idx+2] = uint8((uint16(c.R)*a + 127) / 255)
			out[idx+3] = c.A
			idx += 4
		}
	}
	return out
}

// RenderTrayIconARGBNetworkOrder returns network-byte-order (A, R, G, B) pixels
// required by FreeDesktop / KDE StatusNotifierItem IconPixmap over D-Bus.
func RenderTrayIconARGBNetworkOrder(state IconState, size int) []byte {
	img := RenderTrayIconImage(state, size)
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	out := make([]byte, w*h*4)
	idx := 0
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := img.NRGBAAt(x, y)
			out[idx+0] = c.A
			out[idx+1] = c.R
			out[idx+2] = c.G
			out[idx+3] = c.B
			idx += 4
		}
	}
	return out
}

// RenderTrayIconPNG encodes the state icon as a standard PNG image.
func RenderTrayIconPNG(state IconState, size int) ([]byte, error) {
	img := RenderTrayIconImage(state, size)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
