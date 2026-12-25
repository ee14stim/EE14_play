package main

import (
	"image"
	"image/color"
	"testing"
)

// fill paints r of img with c.
func fill(img *image.NRGBA, r image.Rectangle, c color.NRGBA) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
}

// hasOpaque reports whether img has at least one fully opaque pixel, so a
// blank or fully transparent icon fails the test.
func hasOpaque(img image.Image) bool {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a == 0xffff {
				return true
			}
		}
	}
	return false
}

func TestDecodeAppIcon(t *testing.T) {
	img, err := decodeAppIcon()
	if err != nil {
		t.Fatalf("decodeAppIcon: %v", err)
	}
	b := img.Bounds()
	if b.Dx() != b.Dy() {
		t.Errorf("icon is %dx%d, want a square image", b.Dx(), b.Dy())
	}
	if b.Dx() < 256 {
		t.Errorf("icon is %dx%d, want at least 256x256 so no size is upscaled", b.Dx(), b.Dy())
	}

	// A real icon has both solid and transparent pixels.
	var opaque, clear int
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			switch _, _, _, a := img.At(x, y).RGBA(); a {
			case 0:
				clear++
			case 0xffff:
				opaque++
			}
		}
	}
	if opaque == 0 || clear == 0 {
		t.Errorf("icon has %d opaque and %d transparent pixels, want both", opaque, clear)
	}
}

func TestAppIconImagesCoverWindowSizes(t *testing.T) {
	src, err := decodeAppIcon()
	if err != nil {
		t.Fatalf("decodeAppIcon: %v", err)
	}
	imgs := appIconImages(src)
	if len(imgs) != len(appIconSizes) {
		t.Fatalf("appIconImages returned %d images, want %d (%v)", len(imgs), len(appIconSizes), appIconSizes)
	}
	for i, size := range appIconSizes {
		b := imgs[i].Bounds()
		if b.Dx() != size || b.Dy() != size {
			t.Errorf("image %d is %dx%d, want %dx%d", i, b.Dx(), b.Dy(), size, size)
			continue
		}
		if !hasOpaque(imgs[i]) {
			t.Errorf("image %d (%dx%d) is blank", i, size, size)
		}
	}
}

func TestScaleIconCentreCropsNonSquareSource(t *testing.T) {
	// A 4:1 source: blue on the outer quarters, red in the middle square. Only
	// the middle square may survive into the icon.
	src := image.NewNRGBA(image.Rect(0, 0, 400, 100))
	fill(src, src.Bounds(), color.NRGBA{0x00, 0x00, 0xff, 0xff})
	fill(src, image.Rect(150, 0, 250, 100), color.NRGBA{0xff, 0x00, 0x00, 0xff})

	got := scaleIcon(src, 16)
	b := got.Bounds()
	if b.Dx() != 16 || b.Dy() != 16 {
		t.Fatalf("scaleIcon = %dx%d, want 16x16", b.Dx(), b.Dy())
	}
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			r, _, bl, a := got.At(x, y).RGBA()
			if bl > r {
				t.Fatalf("pixel (%d,%d) is blue, want only the cropped red square", x, y)
			}
			if a < 0x8000 {
				t.Fatalf("pixel (%d,%d) alpha = %d, want an opaque icon", x, y, a)
			}
		}
	}
}

func TestAppIconImagesDoesNotUpscale(t *testing.T) {
	solid := func(side int) *image.NRGBA {
		img := image.NewNRGBA(image.Rect(0, 0, side, side))
		fill(img, img.Bounds(), color.NRGBA{0xff, 0x7a, 0x2f, 0xff})
		return img
	}

	// 40x40 fills 16, 24 and 32 but not 48 or more.
	imgs := appIconImages(solid(40))
	if len(imgs) != 3 {
		t.Fatalf("appIconImages(40x40) returned %d images, want 3", len(imgs))
	}
	for i, size := range []int{16, 24, 32} {
		if b := imgs[i].Bounds(); b.Dx() != size || b.Dy() != size {
			t.Errorf("image %d is %dx%d, want %dx%d", i, b.Dx(), b.Dy(), size, size)
		}
	}

	// A source smaller than every entry keeps its own size instead of being
	// upscaled.
	imgs = appIconImages(solid(10))
	if len(imgs) != 1 {
		t.Fatalf("appIconImages(10x10) returned %d images, want 1", len(imgs))
	}
	if b := imgs[0].Bounds(); b.Dx() != 10 || b.Dy() != 10 {
		t.Errorf("image is %dx%d, want 10x10", b.Dx(), b.Dy())
	}
}
