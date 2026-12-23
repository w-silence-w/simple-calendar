//go:build windows

package win32

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestRenderDayIconBGRA(t *testing.T) {
	for _, size := range []int{16, 24, 32} {
		for day := 1; day <= 31; day++ {
			buf := renderDayIconBGRA(day, size)
			if len(buf) != size*size*4 {
				t.Fatalf("size=%d day=%d: expected %d bytes, got %d", size, day, size*size*4, len(buf))
			}
			var sawHeader, sawBody, sawInk bool
			for y := 0; y < size; y++ {
				row := (size - 1) - y
				for x := 0; x < size; x++ {
					off := (row*size + x) * 4
					b, g, r, a := buf[off], buf[off+1], buf[off+2], buf[off+3]
					if a < 180 {
						continue
					}
					if r > 200 && g < 120 && b < 120 {
						sawHeader = true
					}
					if r > 235 && g > 235 && b > 235 {
						sawBody = true
					}
					if r < 60 && g < 60 && b < 80 {
						sawInk = true
					}
				}
			}
			if !sawHeader || !sawBody || !sawInk {
				t.Fatalf("size=%d day=%d: missing layers header=%v body=%v ink=%v", size, day, sawHeader, sawBody, sawInk)
			}
		}
	}

	hIcon := CreateDayIcon(22)
	if hIcon == 0 {
		t.Fatal("CreateDayIcon(22) returned 0")
	}
	_, _, _ = procDestroyIcon.Call(hIcon)
}

func TestExportIconPreviewSheet(t *testing.T) {
	outPath := os.Getenv("JIANLI_ICON_PREVIEW")
	if outPath == "" {
		t.Skip("set JIANLI_ICON_PREVIEW to render visual preview sheet")
	}

	days := []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 15, 22, 29, 31}
	cols := len(days)
	zoom := 4
	pad := 10
	cellW := 32*zoom + pad
	W := pad + cols*cellW
	H := 380

	img := image.NewRGBA(image.Rect(0, 0, W, H))
	fillRect := func(x0, y0, x1, y1 int, c color.RGBA) {
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				if x >= 0 && x < W && y >= 0 && y < H {
					img.SetRGBA(x, y, c)
				}
			}
		}
	}

	// Top half: Windows dark tray (#2B2B2B), bottom half: light tray (#F3F3F3)
	fillRect(0, 0, W, H/2, color.RGBA{43, 43, 43, 255})
	fillRect(0, H/2, W, H, color.RGBA{243, 243, 243, 255})

	drawIcon := func(day, size, dx, dy, scale int, bg color.RGBA) {
		buf := renderDayIconBGRA(day, size)
		for y := 0; y < size; y++ {
			row := (size - 1) - y
			for x := 0; x < size; x++ {
				off := (row*size + x) * 4
				sb, sg, sr, sa := float64(buf[off]), float64(buf[off+1]), float64(buf[off+2]), float64(buf[off+3])/255.0
				r := uint8(sr*sa + float64(bg.R)*(1-sa) + 0.5)
				g := uint8(sg*sa + float64(bg.G)*(1-sa) + 0.5)
				b := uint8(sb*sa + float64(bg.B)*(1-sa) + 0.5)
				fillRect(dx+x*scale, dy+y*scale, dx+(x+1)*scale, dy+(y+1)*scale, color.RGBA{r, g, b, 255})
			}
		}
	}

	for i, d := range days {
		cx := pad + i*cellW
		// Dark strip: 32px zoomed 4x, plus 16px & 24px 1:1
		drawIcon(d, 32, cx, 14, zoom, color.RGBA{43, 43, 43, 255})
		drawIcon(d, 24, cx+10, 152, 1, color.RGBA{43, 43, 43, 255})
		drawIcon(d, 16, cx+48, 156, 1, color.RGBA{43, 43, 43, 255})
		// Light strip: 32px zoomed 4x, plus 16px & 24px 1:1
		drawIcon(d, 32, cx, H/2+14, zoom, color.RGBA{243, 243, 243, 255})
		drawIcon(d, 24, cx+10, H/2+152, 1, color.RGBA{243, 243, 243, 255})
		drawIcon(d, 16, cx+48, H/2+156, 1, color.RGBA{243, 243, 243, 255})
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(outPath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}
