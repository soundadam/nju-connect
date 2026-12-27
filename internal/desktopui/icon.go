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

func lerpColor(a, b rgbColor, t float64) rgbColor {
	t = math.Max(0, math.Min(1, t))
	return rgbColor{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
		a: a.a + (b.a-a.a)*t,
	}
}

// RenderTrayIconImage renders a crisp 4x supersampled anti-aliased soundadam
// Mexican-hat (Ricker) wavelet mark with a shape-distinct status badge for
// size x size pixels.
func RenderTrayIconImage(state IconState, size int) *image.NRGBA {
	if size <= 0 {
		size = 32
	}
	img := image.NewNRGBA(image.Rect(0, 0, size, size))

	var markLow, markMid, markHigh, badgeFill rgbColor
	switch state {
	case IconConnected:
		// soundadam-blue gradient (#006fe8 -> #0f93ff -> #1386ff) + emerald check badge.
		markLow = rgbColor{r: 0x00 / 255.0, g: 0x6f / 255.0, b: 0xe8 / 255.0, a: 1.0}
		markMid = rgbColor{r: 0x0f / 255.0, g: 0x93 / 255.0, b: 0xff / 255.0, a: 1.0}
		markHigh = rgbColor{r: 0x13 / 255.0, g: 0x86 / 255.0, b: 0xff / 255.0, a: 1.0}
		badgeFill = rgbColor{r: 0x13 / 255.0, g: 0x9d / 255.0, b: 0x47 / 255.0, a: 1.0}
	case IconInProgress:
		markLow = rgbColor{r: 0x00 / 255.0, g: 0x6f / 255.0, b: 0xe8 / 255.0, a: 1.0}
		markMid = rgbColor{r: 0x0f / 255.0, g: 0x93 / 255.0, b: 0xff / 255.0, a: 1.0}
		markHigh = rgbColor{r: 0x13 / 255.0, g: 0x86 / 255.0, b: 0xff / 255.0, a: 1.0}
		badgeFill = rgbColor{r: 0xe5 / 255.0, g: 0x8a / 255.0, b: 0x00 / 255.0, a: 1.0}
	case IconNeedsAttention:
		markLow = rgbColor{r: 0x00 / 255.0, g: 0x6f / 255.0, b: 0xe8 / 255.0, a: 1.0}
		markMid = rgbColor{r: 0x0f / 255.0, g: 0x93 / 255.0, b: 0xff / 255.0, a: 1.0}
		markHigh = rgbColor{r: 0x13 / 255.0, g: 0x86 / 255.0, b: 0xff / 255.0, a: 1.0}
		badgeFill = rgbColor{r: 0xd9 / 255.0, g: 0x2d / 255.0, b: 0x20 / 255.0, a: 1.0}
	default:
		// Muted warm neutral wavelet when Off so active vs inactive reads at a glance.
		markLow = rgbColor{r: 0x72 / 255.0, g: 0x70 / 255.0, b: 0x69 / 255.0, a: 0.92}
		markMid = rgbColor{r: 0x8a / 255.0, g: 0x88 / 255.0, b: 0x80 / 255.0, a: 0.92}
		markHigh = rgbColor{r: 0x7e / 255.0, g: 0x7c / 255.0, b: 0x75 / 255.0, a: 0.92}
		badgeFill = rgbColor{r: 0x66 / 255.0, g: 0x64 / 255.0, b: 0x5d / 255.0, a: 1.0}
	}

	const samples = 4
	invSamples2 := 1.0 / float64(samples*samples)

	for py := 0; py < size; py++ {
		for px := 0; px < size; px++ {
			var accR, accG, accB, accA float64
			for sy := 0; sy < samples; sy++ {
				for sx := 0; sx < samples; sx++ {
					u := ((float64(px) + (float64(sx)+0.5)/samples) / float64(size)) * 32.0
					v := ((float64(py) + (float64(sy)+0.5)/samples) / float64(size)) * 32.0
					sample := sampleTrayPixel(u, v, state, markLow, markMid, markHigh, badgeFill)
					accR += sample.r * sample.a
					accG += sample.g * sample.a
					accB += sample.b * sample.a
					accA += sample.a
				}
			}
			alpha := accA * invSamples2
			if alpha > 1e-4 {
				img.SetNRGBA(px, py, color.NRGBA{
					R: clampByte((accR * invSamples2) / alpha),
					G: clampByte((accG * invSamples2) / alpha),
					B: clampByte((accB * invSamples2) / alpha),
					A: clampByte(alpha),
				})
			}
		}
	}
	return img
}

// insideSoundadamWavelet evaluates the filled compact Mexican-hat (Ricker)
// wavelet from soundadam/design (t in [-4, 4], brim_boost=true) on a 32x32 grid.
func insideSoundadamWavelet(x, y float64) bool {
	// Geometry matches design/brand/src/build_vector_logos.py scaled from 224 -> 32.
	const (
		x0     = 1.14
		x1     = 30.86
		yZero  = 15.6
		ampPos = 13.7
		ampNeg = 26.2
		tMax   = 4.0
	)
	if x < x0 || x > x1 {
		return false
	}
	t := -tMax + 2.0*tMax*(x-x0)/(x1-x0)
	psi := (1.0 - t*t) * math.Exp(-0.5*t*t)
	var yCurve float64
	if psi >= 0 {
		yCurve = yZero - psi*ampPos
	} else {
		yCurve = yZero - psi*ampNeg
	}
	lo := math.Min(yZero, yCurve) - 0.35
	hi := math.Max(yZero, yCurve) + 0.35
	return y >= lo && y <= hi
}

func sampleTrayPixel(x, y float64, state IconState, markLow, markMid, markHigh, badgeFill rgbColor) rgbColor {
	var out rgbColor
	white := rgbColor{r: 1, g: 1, b: 1, a: 1}

	// 1. soundadam Mexican-hat wavelet mark with bottom-left -> top-right gradient.
	if insideSoundadamWavelet(x, y) {
		g := math.Max(0, math.Min(1, (x/32.0+(1.0-y/32.0))*0.5))
		var fill rgbColor
		if g < 0.5 {
			fill = lerpColor(markLow, markMid, g*2.0)
		} else {
			fill = lerpColor(markMid, markHigh, (g-0.5)*2.0)
		}
		out = fill
	}

	// 2. Shape-distinct status badge at bottom-right.
	const bx, by, br = 24.4, 24.2, 5.8
	dist := math.Hypot(x-bx, y-by)
	if state != IconInactive {
		if dist <= br+1.2 {
			halo := rgbColor{r: 1, g: 1, b: 1, a: 0.94}
			out = halo.over(out)
		}
		if dist <= br {
			out = badgeFill.over(out)
			switch state {
			case IconConnected:
				if distToSegment(x, y, bx-2.4, by+0.1, bx-0.6, by+1.9) <= 0.95 ||
					distToSegment(x, y, bx-0.6, by+1.9, bx+2.6, by-1.8) <= 0.95 {
					out = white.over(out)
				}
			case IconInProgress:
				if math.Hypot(x-(bx-2.2), y-by) <= 0.9 ||
					math.Hypot(x-bx, y-by) <= 0.9 ||
					math.Hypot(x-(bx+2.2), y-by) <= 0.9 {
					out = white.over(out)
				}
			case IconNeedsAttention:
				if distToSegment(x, y, bx, by-2.7, bx, by+0.4) <= 0.95 ||
					math.Hypot(x-bx, y-(by+2.5)) <= 1.0 {
					out = white.over(out)
				}
			}
		}
	} else {
		if dist <= 5.0 {
			halo := rgbColor{r: 1, g: 1, b: 1, a: 0.9}
			out = halo.over(out)
		}
		if dist <= 4.0 {
			out = badgeFill.over(out)
			if distToSegment(x, y, bx-1.6, by, bx+1.6, by) <= 0.85 {
				out = white.over(out)
			}
		}
	}

	return out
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
