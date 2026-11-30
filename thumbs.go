package main

import (
	"context"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
)

const maxThumbPages = 400

// renderThumbs renders width-limited thumbnails of every page and decodes them.
func renderThumbs(ctx context.Context, in, dir string, width, pages int) ([]*image.RGBA, error) {
	if pages > maxThumbPages {
		return nil, fmt.Errorf("the preview supports up to %d pages (this file has %d) - split it first", maxThumbPages, pages)
	}
	bin, err := needTool("pdftoppm")
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if _, err := runTool(ctx, bin, "-png", "-scale-to-x", strconv.Itoa(width), "-scale-to-y", "-1", in, filepath.Join(dir, "t")); err != nil {
		return nil, err
	}
	files, err := sortedGlob(filepath.Join(dir, "t-*.png"))
	if err != nil {
		return nil, err
	}
	out := make([]*image.RGBA, 0, len(files))
	for _, f := range files {
		fh, err := os.Open(f)
		if err != nil {
			return nil, err
		}
		img, err := png.Decode(fh)
		fh.Close()
		if err != nil {
			return nil, err
		}
		rgba := image.NewRGBA(img.Bounds())
		draw.Draw(rgba, rgba.Bounds(), img, img.Bounds().Min, draw.Src)
		out = append(out, rgba)
	}
	return out, nil
}

// rotateImage rotates clockwise by 90, 180 or 270 degrees.
func rotateImage(src *image.RGBA, deg int) *image.RGBA {
	deg = ((deg % 360) + 360) % 360
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	switch deg {
	case 90:
		dst := image.NewRGBA(image.Rect(0, 0, h, w))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				dst.SetRGBA(h-1-y, x, src.RGBAAt(b.Min.X+x, b.Min.Y+y))
			}
		}
		return dst
	case 180:
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				dst.SetRGBA(w-1-x, h-1-y, src.RGBAAt(b.Min.X+x, b.Min.Y+y))
			}
		}
		return dst
	case 270:
		dst := image.NewRGBA(image.Rect(0, 0, h, w))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				dst.SetRGBA(y, w-1-x, src.RGBAAt(b.Min.X+x, b.Min.Y+y))
			}
		}
		return dst
	}
	return src
}
