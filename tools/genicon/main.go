//go:build ignore

package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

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

func blendOver(dr, dg, db, sr, sg, sb, sa float64) (float64, float64, float64) {
	return lerpf(dr, sr, sa), lerpf(dg, sg, sa), lerpf(db, sb, sa)
}

func sdRoundedBox(px, py, cx, cy, hx, hy, rad float64) float64 {
	qx := math.Abs(px-cx) - (hx - rad)
	qy := math.Abs(py-cy) - (hy - rad)
	ox := math.Max(qx, 0)
	oy := math.Max(qy, 0)
	return math.Hypot(ox, oy) + math.Min(math.Max(qx, qy), 0) - rad
}

func sdCircle(px, py, cx, cy, rad float64) float64 {
	return math.Hypot(px-cx, py-cy) - rad
}

// renderAppIcon renders a modern Apple/Fluent squircle calendar icon using 8x8 SSAA.
// Returns top-down RGBA bytes (length size*size*4).
func renderAppIcon(size int) []byte {
	out := make([]byte, size*size*4)
	ssaa := 8
	if size >= 128 {
		ssaa = 4
	}
	invSSAA := 1.0 / float64(ssaa)
	const headerEnd = 0.345

	type tile struct{ cx, cy float64; active bool }
	// Balanced 3x2 rounded calendar grid inside lower porcelain body
	colX := [3]float64{0.285, 0.500, 0.715}
	rowY := [2]float64{0.535, 0.745}
	tiles := make([]tile, 0, 6)
	for r := 0; r < 2; r++ {
		for c := 0; c < 3; c++ {
			tiles = append(tiles, tile{
				cx:     colX[c],
				cy:     rowY[r],
				active: r == 0 && c == 1, // crisp coral-red highlighted "today" tile
			})
		}
	}

	tileH := 0.068
	tileRad := 0.024
	if size <= 20 {
		tileH = 0.072
		tileRad = 0.018
	}
	showEyelets := size >= 20

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			var sumR, sumG, sumB, sumA float64
			for sy := 0; sy < ssaa; sy++ {
				py := (float64(y) + (float64(sy)+0.5)*invSSAA) / float64(size)
				for sx := 0; sx < ssaa; sx++ {
					px := (float64(x) + (float64(sx)+0.5)*invSSAA) / float64(size)

					// Outer squircle
					dOuter := sdRoundedBox(px, py, 0.5, 0.5, 0.455, 0.455, 0.220)
					if dOuter > 0 {
						// Soft drop shadow beneath the card
						if size >= 24 {
							dSh := sdRoundedBox(px, py-0.022, 0.5, 0.5, 0.445, 0.445, 0.220)
							if dSh < 0.045 {
								st := 1.0 - clampf((dSh+0.01)/0.055, 0, 1)
								sa := 0.20 * st * st
								sumR += 15 * sa
								sumG += 23 * sa
								sumB += 42 * sa
								sumA += sa
							}
						}
						continue
					}

					var r, g, b float64
					if py < headerEnd {
						// Vibrant coral-red vertical gradient header
						t := clampf((py-0.045)/(headerEnd-0.045), 0, 1)
						r = lerpf(255, 224, t)
						g = lerpf(94, 42, t)
						b = lerpf(86, 56, t)

						// Soft top gloss sheen
						if py < 0.16 {
							gt := 1.0 - clampf((py-0.045)/0.115, 0, 1)
							r, g, b = blendOver(r, g, b, 255, 255, 255, 0.20*gt)
						}
						// Twin subtle white binder eyelets
						if showEyelets {
							dL := sdCircle(px, py, 0.30, 0.19, 0.036)
							dR := sdCircle(px, py, 0.70, 0.19, 0.036)
							if dL <= 0 || dR <= 0 {
								r, g, b = blendOver(r, g, b, 255, 255, 255, 0.92)
							}
						}
					} else {
						// Clean porcelain-white body graduating subtly to cool alabaster
						t := clampf((py-headerEnd)/(0.955-headerEnd), 0, 1)
						r = lerpf(255, 237, t)
						g = lerpf(255, 241, t)
						b = lerpf(255, 248, t)

						// Soft crease shadow beneath red header
						if py < headerEnd+0.034 {
							st := 1.0 - (py-headerEnd)/0.034
							r, g, b = blendOver(r, g, b, 15, 23, 42, 0.14*st)
						}
						// Subtle crisp rim on white body for light backgrounds
						if dOuter > -0.020 {
							r, g, b = blendOver(r, g, b, 15, 23, 42, 0.17)
						}

						// Crisp 3x2 rounded tile grid
						for _, tl := range tiles {
							if sdRoundedBox(px, py, tl.cx, tl.cy, tileH, tileH, tileRad) <= 0 {
								if tl.active {
									// Highlighted coral-red "today" tile
									tr := clampf((py-(tl.cy-tileH))/(2*tileH), 0, 1)
									r = lerpf(255, 224, tr)
									g = lerpf(92, 46, tr)
									b = lerpf(84, 58, tr)
								} else {
									r, g, b = 199, 209, 223
								}
								break
							}
						}
					}

					sumR += r
					sumG += g
					sumB += b
					sumA += 1.0
				}
			}

			off := (y*size + x) * 4
			if sumA > 0 {
				a := clampf(sumA/(float64(ssaa*ssaa)), 0, 1)
				out[off+0] = uint8(clampf(sumR/sumA+0.5, 0, 255))
				out[off+1] = uint8(clampf(sumG/sumA+0.5, 0, 255))
				out[off+2] = uint8(clampf(sumB/sumA+0.5, 0, 255))
				out[off+3] = uint8(clampf(a*255+0.5, 0, 255))
			}
		}
	}
	return out
}

func makeDIBEntry(size int, rgba []byte) []byte {
	const headerSize = 40
	xorSize := size * size * 4
	andRow := ((size + 31) / 32) * 4
	andSize := andRow * size
	buf := make([]byte, headerSize+xorSize+andSize)
	binary.LittleEndian.PutUint32(buf[0:4], headerSize)
	binary.LittleEndian.PutUint32(buf[4:8], uint32(size))
	binary.LittleEndian.PutUint32(buf[8:12], uint32(size*2))
	binary.LittleEndian.PutUint16(buf[12:14], 1)
	binary.LittleEndian.PutUint16(buf[14:16], 32)
	binary.LittleEndian.PutUint32(buf[20:24], uint32(xorSize+andSize))

	for y := 0; y < size; y++ {
		dstRow := (size - 1) - y
		for x := 0; x < size; x++ {
			srcOff := (y*size + x) * 4
			dstOff := headerSize + (dstRow*size+x)*4
			buf[dstOff+0] = rgba[srcOff+2] // B
			buf[dstOff+1] = rgba[srcOff+1] // G
			buf[dstOff+2] = rgba[srcOff+0] // R
			buf[dstOff+3] = rgba[srcOff+3] // A
		}
	}
	return buf
}

func makePNGEntry(size int, rgba []byte) ([]byte, error) {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	copy(img.Pix, rgba)
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func writeICO(path string, sizes []int) error {
	type entry struct {
		size int
		data []byte
	}
	entries := make([]entry, 0, len(sizes))
	for _, s := range sizes {
		rgba := renderAppIcon(s)
		var data []byte
		var err error
		if s >= 256 {
			data, err = makePNGEntry(s, rgba)
			if err != nil {
				return err
			}
		} else {
			data = makeDIBEntry(s, rgba)
		}
		entries = append(entries, entry{size: s, data: data})
	}

	var out bytes.Buffer
	// ICONDIR
	_ = binary.Write(&out, binary.LittleEndian, uint16(0)) // reserved
	_ = binary.Write(&out, binary.LittleEndian, uint16(1)) // type = ICO
	_ = binary.Write(&out, binary.LittleEndian, uint16(len(entries)))

	offset := uint32(6 + 16*len(entries))
	for _, e := range entries {
		w := uint8(e.size)
		h := uint8(e.size)
		if e.size >= 256 {
			w, h = 0, 0
		}
		out.WriteByte(w)
		out.WriteByte(h)
		out.WriteByte(0) // color count
		out.WriteByte(0) // reserved
		_ = binary.Write(&out, binary.LittleEndian, uint16(1))  // planes
		_ = binary.Write(&out, binary.LittleEndian, uint16(32)) // bitCount
		_ = binary.Write(&out, binary.LittleEndian, uint32(len(e.data)))
		_ = binary.Write(&out, binary.LittleEndian, offset)
		offset += uint32(len(e.data))
	}
	for _, e := range entries {
		out.Write(e.data)
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, out.Bytes(), 0o644)
}

func writePreview(path string) error {
	W, H := 620, 260
	img := image.NewRGBA(image.Rect(0, 0, W, H))
	fill := func(x0, y0, x1, y1 int, c color.RGBA) {
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				if x >= 0 && x < W && y >= 0 && y < H {
					img.SetRGBA(x, y, c)
				}
			}
		}
	}
	fill(0, 0, W, H/2, color.RGBA{43, 43, 43, 255})
	fill(0, H/2, W, H, color.RGBA{243, 243, 243, 255})

	draw := func(size, dx, dy int, bg color.RGBA) {
		rgba := renderAppIcon(size)
		for y := 0; y < size; y++ {
			for x := 0; x < size; x++ {
				off := (y*size + x) * 4
				sr, sg, sb, sa := float64(rgba[off]), float64(rgba[off+1]), float64(rgba[off+2]), float64(rgba[off+3])/255.0
				r := uint8(sr*sa + float64(bg.R)*(1-sa) + 0.5)
				g := uint8(sg*sa + float64(bg.G)*(1-sa) + 0.5)
				b := uint8(sb*sa + float64(bg.B)*(1-sa) + 0.5)
				img.SetRGBA(dx+x, dy+y, color.RGBA{r, g, b, 255})
			}
		}
	}

	sizes := []int{16, 24, 32, 48, 64, 96}
	x := 28
	for _, s := range sizes {
		draw(s, x, (H/2-s)/2, color.RGBA{43, 43, 43, 255})
		draw(s, x, H/2+(H/2-s)/2, color.RGBA{243, 243, 243, 255})
		x += s + 28
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}

func main() {
	out := "assets/app.ico"
	if err := writeICO(out, []int{16, 24, 32, 48, 64, 256}); err != nil {
		fmt.Fprintf(os.Stderr, "writeICO failed: %v\n", err)
		os.Exit(1)
	}
	if fi, err := os.Stat(out); err == nil {
		fmt.Printf("Generated %s (%d bytes)\n", out, fi.Size())
	}
	if prev := os.Getenv("JIANLI_APPICON_PREVIEW"); prev != "" {
		if err := writePreview(prev); err != nil {
			fmt.Fprintf(os.Stderr, "writePreview failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Generated preview %s\n", prev)
	}
}
