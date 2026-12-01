// meadowbake turns a photograph of an alpine meadow into the points
// cygnet.lol's weißcord page draws: edge/public/art/meadow.bin.
//
//	go run ./tools/meadowbake photo.jpg [preview.png]
//
// The photo is averaged down to a grid of W by H points. Each point keeps
// how much ink it takes (the photo's darkness, contrast lifted) and what it
// is: sky, white (snow and cloud), rock, forest or meadow. meadow.js
// gives each kind its depth and the wind its grass. The source photo is
// Seiser Alm 06 by H. Zell, CC BY-SA 3.0; the points are a derivative and
// carry the same licence (edge/public/art/MEADOW-LICENSE.txt).
//
// The file is "MDW1", the width and height as little-endian uint16, then a
// byte a point, row by row: ink in the top five bits, kind in the low three.
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
	"math"
	"os"
	"slices"
)

// W and H are the grid. 480 columns covers a 4K screen at the page's cell
// size; H keeps the photo's proportions.
const W, H = 480, 294

// The kinds, as meadow.js reads them.
const (
	sky = iota
	white
	rock
	forest
	meadow
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: meadowbake photo.jpg [preview.png]")
		os.Exit(2)
	}
	if err := run(os.Args[1], "edge/public/art/meadow.bin", os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(in, out string, preview []string) error {
	raw, err := os.ReadFile(in)
	if err != nil {
		return err
	}
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	px := shrink(src)
	unbuild(px)
	kinds := classify(px)
	inks := ink(px, kinds)
	b := make([]byte, 0, 8+W*H)
	b = append(b, "MDW1"...)
	b = binary.LittleEndian.AppendUint16(b, W)
	b = binary.LittleEndian.AppendUint16(b, H)
	for i := range px {
		b = append(b, inks[i]<<3|kinds[i])
	}
	if err := os.WriteFile(out, b, 0o644); err != nil {
		return err
	}
	if len(preview) > 0 {
		return draw(preview[0], inks, kinds)
	}
	return nil
}

type rgb struct{ r, g, b float64 }

// shrink averages src down to the grid, each point the mean of its box.
func shrink(src image.Image) []rgb {
	bd := src.Bounds()
	sw, sh := bd.Dx(), bd.Dy()
	px := make([]rgb, W*H)
	for y := range H {
		y0, y1 := y*sh/H, (y+1)*sh/H
		for x := range W {
			x0, x1 := x*sw/W, (x+1)*sw/W
			var s rgb
			n := 0.0
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					r, g, b, _ := src.At(bd.Min.X+sx, bd.Min.Y+sy).RGBA()
					s.r += float64(r >> 8)
					s.g += float64(g >> 8)
					s.b += float64(b >> 8)
					n++
				}
			}
			px[y*W+x] = rgb{s.r / n, s.g / n, s.b / n}
		}
	}
	return px
}

// built is what stands on the meadow in Seiser Alm 06, in the photo's own
// 1920 by 1174 pixels: the chalet, the huts behind it and a heap of gravel.
// weißcord's meadow has none of them.
var built = []image.Rectangle{
	image.Rect(450, 765, 750, 935),
	image.Rect(1070, 730, 1375, 855),
	image.Rect(855, 862, 940, 898),
}

// unbuild paints each of built out of px: every row inside is a blend from
// the colour left of it to the colour right of it, with the grain of the
// row below the box laid over so it doesn't read as a smear.
func unbuild(px []rgb) {
	for _, r := range built {
		x0, x1 := r.Min.X*W/1920-1, r.Max.X*W/1920+1
		y0, y1 := r.Min.Y*H/1174-1, r.Max.Y*H/1174+1
		x0, x1 = max(x0, 0), min(x1, W-1)
		y1 = min(y1, H-2)
		for y := max(y0, 0); y <= y1; y++ {
			a, b := px[y*W+x0], px[y*W+x1]
			for x := x0 + 1; x < x1; x++ {
				t := float64(x-x0) / float64(x1-x0)
				g := px[(y1+1)*W+x]
				m := px[(y1+1)*W+x0]
				px[y*W+x] = rgb{
					a.r + (b.r-a.r)*t + (g.r - m.r),
					a.g + (b.g-a.g)*t + (g.g - m.g),
					a.b + (b.b-a.b)*t + (g.b - m.b),
				}
			}
		}
	}
}

// hsv is c's hue in degrees, saturation and value, 0 to 1.
func hsv(c rgb) (h, s, v float64) {
	r, g, b := c.r/255, c.g/255, c.b/255
	mx, mn := max(r, g, b), min(r, g, b)
	v = mx
	if mx == 0 {
		return 0, 0, 0
	}
	s = (mx - mn) / mx
	d := mx - mn
	switch {
	case d == 0:
		h = 0
	case mx == r:
		h = 60 * math.Mod((g-b)/d, 6)
	case mx == g:
		h = 60 * ((b-r)/d + 2)
	default:
		h = 60 * ((r-g)/d + 4)
	}
	if h < 0 {
		h += 360
	}
	return h, s, v
}

// classify names each point by its colour and where it is. Nothing above
// the highest peak's row is ground, so a cloud's grey underside stays
// cloud; nothing below the treeline's row is sky; and whatever is low and
// isn't forest is meadow, mown gold or green.
func classify(px []rgb) []byte {
	k := make([]byte, len(px))
	for i, c := range px {
		y := float64(i/W) / H
		h, s, v := hsv(c)
		blue := h >= 180 && h <= 260
		switch {
		case y < 0.6 && blue && s > 0.12 && v > 0.4:
			k[i] = sky
		case y < 0.62 && (v > 0.72 && s < 0.22 || blue && v > 0.5):
			k[i] = white
		case y < 0.27:
			k[i] = sky
		case v < 0.4 && (h >= 40 && h <= 175 || v < 0.22):
			k[i] = forest
		case y > 0.58:
			k[i] = meadow
		case h >= 40 && h <= 150 && s > 0.25:
			k[i] = meadow
		default:
			k[i] = rock
		}
	}
	return k
}

// ink is how dark each point is drawn, 0 to 31: the photo's darkness with
// its contrast stretched between the 2nd and 98th percentiles, so the snow
// is the paper and the deepest forest is solid ink.
func ink(px []rgb, kinds []byte) []byte {
	lum := make([]float64, len(px))
	for i, c := range px {
		lum[i] = 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
	}
	sorted := slices.Clone(lum)
	slices.Sort(sorted)
	lo, hi := sorted[len(sorted)/50], sorted[len(sorted)*49/50]
	out := make([]byte, len(px))
	for i, l := range lum {
		d := 1 - math.Min(1, math.Max(0, (l-lo)/(hi-lo)))
		d = math.Pow(d, 0.9)
		out[i] = byte(math.Round(d * 31))
	}
	return out
}

// draw writes a preview: each point's ink in its kind's colour.
func draw(path string, inks, kinds []byte) error {
	hues := []color.RGBA{{70, 120, 230, 255}, {200, 200, 210, 255}, {120, 110, 100, 255}, {20, 90, 40, 255}, {120, 190, 60, 255}}
	img := image.NewRGBA(image.Rect(0, 0, W, H))
	for i := range inks {
		h := hues[kinds[i]]
		f := 1 - float64(inks[i])/31*0.7
		img.Set(i%W, i/W, color.RGBA{uint8(float64(h.R) * f), uint8(float64(h.G) * f), uint8(float64(h.B) * f), 255})
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}
