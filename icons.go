package main

import (
	"bytes"
	"embed"
	"image"
	"image/draw"
	"image/png"
)

//go:embed home.png
var homeFS embed.FS

var homeIcon *image.RGBA

func init() {
	homeIcon = decodePNG(homeFS, "home.png")
}

func decodePNG(fs embed.FS, name string) *image.RGBA {
	raw, err := fs.ReadFile(name)
	if err != nil {
		return nil
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil
	}
	b := img.Bounds()
	rgba := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(rgba, rgba.Bounds(), img, b.Min, draw.Src)
	return rgba
}

func cloneRGBA(src *image.RGBA) *image.RGBA {
	if src == nil {
		return nil
	}
	b := src.Bounds()
	if b.Dx() < 1 || b.Dy() < 1 {
		return nil
	}
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
	return dst
}
