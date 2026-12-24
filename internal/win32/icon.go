//go:build windows

package win32

import (
	"encoding/binary"
	"fmt"
	"math"
	"unsafe"
)

// SmallIconSize returns the system small icon width (clamped to 16..64).
func SmallIconSize() int {
	size := 32
	if r, _, _ := procGetSystemMetrics.Call(SM_CXSMICON); r >= 16 && r <= 64 {
		size = int(r)
	}
	return size
}

// LoadAppIcon loads the embedded executable icon (Resource ID 1, assets/app.ico)
// at the requested pixel size. Falls back to CreateDayIconSized when unlinked (e.g. unit tests).
func LoadAppIcon(size int) uintptr {
	if size < 16 {
		size = 16
	}
	if size > 128 {
		size = 128
	}
	hInst, _, _ := procGetModuleHandleW.Call(0)
	if hInst != 0 {
		hIcon, _, _ := procLoadImageW.Call(
			hInst,
			1, // resource ID 1 in app.rc
			IMAGE_ICON,
			uintptr(size),
			uintptr(size),
			LR_DEFAULTCOLOR,
		)
		if hIcon != 0 {
			return hIcon
		}
	}
	return CreateDayIconSized(1, size)
}

// CreateDayIcon renders a crisp Apple/Fluent-style calendar tray HICON at native SM_CXSMICON size.
func CreateDayIcon(day int) uintptr {
	return CreateDayIconSized(day, SmallIconSize())
}

// CreateDayIconSized renders an uncompressed 32-bit BGRA DIB HICON at the specified pixel size
// (zero image/* or compress/* imports).
func CreateDayIconSized(day, size int) uintptr {
	if day < 1 || day > 31 {
		day = 1
	}
	if size < 16 {
		size = 16
	}
	if size > 128 {
		size = 128
	}

	const headerSize = 40
	xorSize := size * size * 4
	andRow := ((size + 31) / 32) * 4
	andSize := andRow * size

	buf := make([]byte, headerSize+xorSize+andSize)
	binary.LittleEndian.PutUint32(buf[0:4], headerSize)
	binary.LittleEndian.PutUint32(buf[4:8], uint32(size))
	binary.LittleEndian.PutUint32(buf[8:12], uint32(size*2)) // XOR + AND height
	binary.LittleEndian.PutUint16(buf[12:14], 1)           // planes
	binary.LittleEndian.PutUint16(buf[14:16], 32)          // bitCount
	binary.LittleEndian.PutUint32(buf[20:24], uint32(xorSize+andSize))

	bgra := renderDayIconBGRA(day, size)
	copy(buf[headerSize:headerSize+xorSize], bgra)

	hIcon, _, _ := procCreateIconFromResourceEx.Call(
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)),
		1,
		0x00030000,
		uintptr(size),
		uintptr(size),
		LR_DEFAULTCOLOR,
	)
	if hIcon != 0 {
		return hIcon
	}
	hFallback, _, _ := procLoadIconW.Call(0, IDI_APPLICATION)
	return hFallback
}

// --- Minimal 2D SDF Helpers for Crisp SSAA Icon & Vector Digits ---

func clampf(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func lerpf(a, b, t float64) float64 {
	return a + (b-a)*t
}

func sdRoundedBox(px, py, cx, cy, hx, hy, rad float64) float64 {
	qx := math.Abs(px-cx) - (hx - rad)
	qy := math.Abs(py-cy) - (hy - rad)
	ox := math.Max(qx, 0)
	oy := math.Max(qy, 0)
	return math.Hypot(ox, oy) + math.Min(math.Max(qx, qy), 0) - rad
}

func sdSegment(px, py, ax, ay, bx, by float64) float64 {
	pax, pay := px-ax, py-ay
	bax, bay := bx-ax, by-ay
	denom := bax*bax + bay*bay
	if denom == 0 {
		return math.Hypot(pax, pay)
	}
	h := clampf((pax*bax+pay*bay)/denom, 0, 1)
	return math.Hypot(pax-bax*h, pay-bay*h)
}

func sdCircleDist(px, py, cx, cy, rad float64) float64 {
	return math.Hypot(px-cx, py-cy) - rad
}

// sdArcRing returns distance to a circular arc centered at (cx,cy) with radius rad,
// spanning angles [a0, a1] in radians (counter-clockwise in math coords, note +y is down on screen).
func sdArcRing(px, py, cx, cy, rad, a0, a1 float64) float64 {
	dx, dy := px-cx, py-cy
	ang := math.Atan2(dy, dx)
	// Normalize ang into [a0, a0 + 2*pi)
	for ang < a0 {
		ang += 2 * math.Pi
	}
	for ang >= a0+2*math.Pi {
		ang -= 2 * math.Pi
	}
	if ang <= a1 {
		return math.Abs(math.Hypot(dx, dy) - rad)
	}
	d0 := math.Hypot(px-(cx+rad*math.Cos(a0)), py-(cy+rad*math.Sin(a0)))
	d1 := math.Hypot(px-(cx+rad*math.Cos(a1)), py-(cy+rad*math.Sin(a1)))
	return math.Min(d0, d1)
}

func dmin(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

// digitCenterDist returns unsigned distance from point (px,py) to the centerline skeleton of digit d
// laid out inside box [bx, bx+bw] x [by, by+bh] (already inset by stroke radius r).
func digitCenterDist(d int, px, py, bx, by, bw, bh float64) float64 {
	cx := bx + bw*0.5
	cy := by + bh*0.5
	x0, x1 := bx, bx+bw
	y0, y1 := by, by+bh
	hw := bw * 0.5
	hh := bh * 0.5

	switch d {
	case 0:
		// Smooth tall rounded stadium / capsule
		rad := hw * 0.96
		return math.Abs(sdRoundedBox(px, py, cx, cy, hw, hh, rad))
	case 1:
		// Balanced sans-serif '1' with crisp diagonal tick and subtle base
		stemX := bx + bw*0.56
		dStem := sdSegment(px, py, stemX, y0, stemX, y1)
		dTick := sdSegment(px, py, stemX, y0, bx+bw*0.18, by+bh*0.24)
		dBase := sdSegment(px, py, bx+bw*0.22, y1, bx+bw*0.88, y1)
		return dmin(dStem, dmin(dTick, dBase))
	case 2:
		// Upper smooth arch + crisp diagonal + flat bottom bar
		rTop := hw * 0.96
		ay := y0 + rTop
		dArc := sdArcRing(px, py, cx, ay, rTop, math.Pi*1.04, math.Pi*2.18)
		axEnd := cx + rTop*math.Cos(math.Pi*2.18)
		ayEnd := ay + rTop*math.Sin(math.Pi*2.18)
		dDiag := sdSegment(px, py, axEnd, ayEnd, x0, y1)
		dBot := sdSegment(px, py, x0, y1, x1, y1)
		return dmin(dArc, dmin(dDiag, dBot))
	case 3:
		// Double smooth open loops stacked vertically with crisp open left side
		rTop := math.Min(hw*0.86, bh*0.235)
		rBot := math.Min(hw*0.96, bh*0.268)
		yTopC := y0 + rTop
		yBotC := y1 - rBot
		cTopX := cx + bw*0.03
		dTop := sdArcRing(px, py, cTopX, yTopC, rTop, math.Pi*1.12, math.Pi*2.50)
		dBot := sdArcRing(px, py, cx, yBotC, rBot, -math.Pi*0.50, math.Pi*0.88)
		dMid := sdSegment(px, py, cx-bw*0.06, yTopC+rTop, cTopX, yTopC+rTop)
		return dmin(dTop, dmin(dBot, dMid))
	case 4:
		// Crisp geometric '4'
		stemX := bx + bw*0.74
		barY := by + bh*0.66
		dStem := sdSegment(px, py, stemX, y0, stemX, y1)
		dDiag := sdSegment(px, py, stemX, y0, x0, barY)
		dBar := sdSegment(px, py, x0, barY, x1, barY)
		return dmin(dStem, dmin(dDiag, dBar))
	case 5:
		// Flat top, slight angled left neck, generous smooth lower bowl
		midY := by + bh*0.40
		rBot := math.Min(hw*0.98, (y1-midY)*0.56)
		botCY := y1 - rBot
		dTop := sdSegment(px, py, x1-bw*0.08, y0, bx+bw*0.14, y0)
		dNeck := sdSegment(px, py, bx+bw*0.14, y0, bx+bw*0.09, by+bh*0.45)
		dBot := sdArcRing(px, py, cx, botCY, rBot, -math.Pi*0.78, math.Pi*0.86)
		axStart := cx + rBot*math.Cos(-math.Pi*0.78)
		ayStart := botCY + rBot*math.Sin(-math.Pi*0.78)
		dJoin := sdSegment(px, py, bx+bw*0.09, by+bh*0.45, axStart, ayStart)
		return dmin(dmin(dTop, dNeck), dmin(dBot, dJoin))
	case 6:
		// Classic geometric sans-serif '6': crisp round lower loop + sweeping upper arch
		rBot := math.Min(hw*0.96, bh*0.28)
		botCY := y1 - rBot
		dLoop := math.Abs(sdCircleDist(px, py, cx, botCY, rBot))
		spineX := cx - rBot
		archTopCY := y0 + rBot*1.02
		dSpine := sdSegment(px, py, spineX, botCY, spineX, archTopCY)
		dArch := sdArcRing(px, py, cx, archTopCY, rBot, math.Pi, math.Pi*1.76)
		return dmin(dLoop, dmin(dSpine, dArch))
	case 7:
		// Bold top bar + crisp diagonal leg
		dTop := sdSegment(px, py, x0, y0, x1, y0)
		dLeg := sdSegment(px, py, x1, y0, bx+bw*0.30, y1)
		return dmin(dTop, dLeg)
	case 8:
		// Airy stacked loops (top slightly smaller than bottom, touching at waist)
		rTop := math.Min(hw*0.82, bh*0.228)
		rBot := math.Min(hw*0.96, bh*0.272)
		yTopC := y0 + rTop
		yBotC := y1 - rBot
		dTop := math.Abs(sdCircleDist(px, py, cx, yTopC, rTop))
		dBot := math.Abs(sdCircleDist(px, py, cx, yBotC, rBot))
		return dmin(dTop, dBot)
	case 9:
		// Exact 180-degree rotation of 6 for crisp balance
		rx := bx + x1 - px
		ry := by + y1 - py
		return digitCenterDist(6, rx, ry, bx, by, bw, bh)
	default:
		return 10
	}
}

func glyphAdvance(ch byte, isDouble bool) float64 {
	if !isDouble {
		if ch == '1' {
			return 0.30
		}
		return 0.37
	}
	if ch == '1' {
		return 0.24
	}
	return 0.315
}

// renderDayIconBGRA renders a bottom-up 32-bit BGRA icon image using 8x8 SSAA.
func renderDayIconBGRA(day, size int) []byte {
	if day < 1 || day > 31 {
		day = 1
	}
	out := make([]byte, size*size*4)
	txt := fmt.Sprintf("%d", day)
	isDouble := len(txt) == 2

	// Stroke radius in normalized icon coords (slightly bolder at 16px for crisp readability)
	strokeR := 0.036
	if size <= 20 {
		strokeR = 0.043
	} else if size <= 24 {
		strokeR = 0.039
	}

	// Layout digits inside the lower white card area (y = 0.435 .. 0.865)
	boxY := 0.445 + strokeR
	boxH := 0.415 - 2*strokeR
	gap := 0.068
	if !isDouble {
		gap = 0
	}
	if isDouble && (txt[0] == '1' || txt[1] == '1') {
		gap = 0.056
	}

	totalW := 0.0
	for i := 0; i < len(txt); i++ {
		totalW += glyphAdvance(txt[i], isDouble)
		if i < len(txt)-1 {
			totalW += gap
		}
	}
	curX := 0.5 - totalW*0.5

	type glyphPlacement struct {
		digit  int
		bx, bw float64
	}
	glyphs := make([]glyphPlacement, 0, len(txt))
	for i := 0; i < len(txt); i++ {
		adv := glyphAdvance(txt[i], isDouble)
		glyphs = append(glyphs, glyphPlacement{
			digit: int(txt[i] - '0'),
			bx:    curX + strokeR,
			bw:    adv - 2*strokeR,
		})
		curX += adv + gap
	}

	const (
		ssaa      = 8
		invSSAA   = 1.0 / float64(ssaa)
		headerEnd = 0.345
	)
	showEyelets := size >= 20

	blendOver := func(dstR, dstG, dstB, srcR, srcG, srcB, srcA float64) (float64, float64, float64) {
		return lerpf(dstR, srcR, srcA), lerpf(dstG, srcG, srcA), lerpf(dstB, srcB, srcA)
	}

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			var sumR, sumG, sumB, sumA float64
			for sy := 0; sy < ssaa; sy++ {
				py := (float64(y) + (float64(sy)+0.5)*invSSAA) / float64(size)
				for sx := 0; sx < ssaa; sx++ {
					px := (float64(x) + (float64(sx)+0.5)*invSSAA) / float64(size)

					dOuter := sdRoundedBox(px, py, 0.5, 0.5, 0.465, 0.465, 0.225)
					if dOuter > 0 {
						continue
					}

					var r, g, b float64
					if py < headerEnd {
						// Vibrant Apple/Fluent coral-red header gradient
						t := clampf((py-0.035)/(headerEnd-0.035), 0, 1)
						r = lerpf(255, 224, t)
						g = lerpf(94, 42, t)
						b = lerpf(86, 56, t)

						// Soft top gloss highlight
						if py < 0.145 {
							gt := 1.0 - clampf((py-0.035)/0.11, 0, 1)
							r, g, b = blendOver(r, g, b, 255, 255, 255, 0.18*gt)
						}
						// Tiny crisp binder eyelets at >= 20px
						if showEyelets {
							dEyeL := sdCircleDist(px, py, 0.30, 0.185, 0.036)
							dEyeR := sdCircleDist(px, py, 0.70, 0.185, 0.036)
							if dEyeL <= 0 || dEyeR <= 0 {
								r, g, b = blendOver(r, g, b, 255, 255, 255, 0.90)
							}
						}
					} else {
						// Clean porcelain-white body graduating subtly to cool alabaster
						t := clampf((py-headerEnd)/(0.965-headerEnd), 0, 1)
						r = lerpf(255, 236, t)
						g = lerpf(255, 241, t)
						b = lerpf(255, 248, t)

						// Soft crease shadow directly beneath coral header
						if py < headerEnd+0.032 {
							st := 1.0 - (py-headerEnd)/0.032
							r, g, b = blendOver(r, g, b, 15, 23, 42, 0.14*st)
						}
						// Crisp subtle outer rim for white body visibility on light taskbars
						if dOuter > -0.022 {
							r, g, b = blendOver(r, g, b, 15, 23, 42, 0.20)
						}

						// Render crisp vector SDF day digits
						minD := 10.0
						for _, gp := range glyphs {
							gd := digitCenterDist(gp.digit, px, py, gp.bx, boxY, gp.bw, boxH)
							if gd < minD {
								minD = gd
							}
						}
						if minD <= strokeR {
							// Deep charcoal slate ink
							r, g, b = 27, 35, 50
						}
					}

					sumR += r
					sumG += g
					sumB += b
					sumA += 1.0
				}
			}

			// Bottom-up BGRA layout in DIB; weight RGB by alpha to avoid black halos
			row := (size - 1) - y
			off := (row*size + x) * 4
			if sumA > 0 {
				a := clampf(sumA/(ssaa*ssaa), 0, 1)
				out[off+0] = uint8(clampf(sumB/sumA+0.5, 0, 255))
				out[off+1] = uint8(clampf(sumG/sumA+0.5, 0, 255))
				out[off+2] = uint8(clampf(sumR/sumA+0.5, 0, 255))
				out[off+3] = uint8(clampf(a*255+0.5, 0, 255))
			}
		}
	}
	return out
}
