// Command genimages writes simple placeholder card PNGs used by the frontend.
// It draws a colored card frame for each card kind plus a generic fallback.
// Run from the backend directory:
//
//	go run ./tools/genimages
package main

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
)

const (
	width  = 240
	height = 336
)

type spec struct {
	name string
	base color.RGBA
}

func main() {
	outDir := filepath.Join("..", "frontend", "public", "images", "cards")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		panic(err)
	}

	specs := []spec{
		{"default-creature.png", color.RGBA{0xC2, 0x4B, 0x2E, 0xFF}}, // warm red
		{"default-blocker.png", color.RGBA{0x2E, 0x5C, 0xC2, 0xFF}},  // blue
		{"default-spell.png", color.RGBA{0x7A, 0x35, 0xB0, 0xFF}},    // purple
		{"fallback.png", color.RGBA{0x55, 0x5A, 0x66, 0xFF}},         // gray
	}

	for _, s := range specs {
		img := drawCard(s.base)
		f, err := os.Create(filepath.Join(outDir, s.name))
		if err != nil {
			panic(err)
		}
		if err := png.Encode(f, img); err != nil {
			panic(err)
		}
		_ = f.Close()
	}
}

// drawCard renders a card: a colored border, a lighter inner panel, and a
// darker art box in the upper portion.
func drawCard(base color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, width, height))

	border := base
	panel := lighten(base, 0.45)
	art := darken(base, 0.25)

	fill(img, image.Rect(0, 0, width, height), border)
	fill(img, image.Rect(10, 10, width-10, height-10), panel)
	fill(img, image.Rect(22, 22, width-22, 150), art)
	// bottom text plate
	fill(img, image.Rect(22, 168, width-22, height-22), lighten(base, 0.7))

	return img
}

func fill(img *image.RGBA, r image.Rectangle, c color.RGBA) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			img.SetRGBA(x, y, c)
		}
	}
}

func lighten(c color.RGBA, f float64) color.RGBA {
	return color.RGBA{
		R: uint8(float64(c.R) + (255-float64(c.R))*f),
		G: uint8(float64(c.G) + (255-float64(c.G))*f),
		B: uint8(float64(c.B) + (255-float64(c.B))*f),
		A: 0xFF,
	}
}

func darken(c color.RGBA, f float64) color.RGBA {
	return color.RGBA{
		R: uint8(float64(c.R) * (1 - f)),
		G: uint8(float64(c.G) * (1 - f)),
		B: uint8(float64(c.B) * (1 - f)),
		A: 0xFF,
	}
}
