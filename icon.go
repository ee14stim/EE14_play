package main

import (
	"bytes"
	_ "embed"
	"fmt"
	"image"

	"github.com/hajimehoshi/ebiten/v2"
	"golang.org/x/image/draw"
	"golang.org/x/image/webp"
)

// appIconPath is the application icon. The file is compiled into ee14play.exe so
// the player keeps its icon wherever the exe is copied to.
const appIconPath = "icon/icon.webp"

//go:embed icon/icon.webp
var appIconWebP []byte

// appIconSizes are the edge lengths, in pixels, of the images handed to
// ebiten.SetWindowIcon. The window manager picks the one closest to the size it
// needs: 16 is the title bar on Windows, 32 and 48 the taskbar and Alt+Tab,
// 256 the large icon of docks and desktop environments that scale it up.
var appIconSizes = []int{16, 24, 32, 48, 64, 128, 256}

// decodeAppIcon decodes the embedded application icon.
func decodeAppIcon() (image.Image, error) {
	img, err := webp.Decode(bytes.NewReader(appIconWebP))
	if err != nil {
		return nil, fmt.Errorf("decode %s: %w", appIconPath, err)
	}
	return img, nil
}

// scaleIcon scales src to a size x size square. A source that is not square is
// centre-cropped rather than stretched, so the icon keeps its proportions.
func scaleIcon(src image.Image, size int) *image.RGBA {
	sb := src.Bounds()
	side := sb.Dx()
	if sb.Dy() < side {
		side = sb.Dy()
	}
	crop := image.Rect(0, 0, side, side).Add(image.Pt(
		sb.Min.X+(sb.Dx()-side)/2,
		sb.Min.Y+(sb.Dy()-side)/2,
	))
	dst := image.NewRGBA(image.Rect(0, 0, size, size))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, crop, draw.Over, nil)
	return dst
}

// appIconImages returns the application icon scaled to each size in
// appIconSizes that the source can fill without upscaling. A source smaller
// than every entry (an odd icon file) yields a single image of its own size.
func appIconImages(src image.Image) []image.Image {
	sb := src.Bounds()
	side := sb.Dx()
	if sb.Dy() < side {
		side = sb.Dy()
	}
	if side <= 0 {
		return nil
	}
	var imgs []image.Image
	for _, size := range appIconSizes {
		if size <= side {
			imgs = append(imgs, scaleIcon(src, size))
		}
	}
	if len(imgs) == 0 {
		imgs = append(imgs, scaleIcon(src, side))
	}
	return imgs
}

// setWindowIcon installs the icon from the icon folder as the icon of the game
// window: title bar, taskbar button and Alt+Tab entry on Windows, the window
// manager's icon on Linux and the BSDs. macOS windows carry no icon, so the
// call is a no-op there.
func setWindowIcon() error {
	src, err := decodeAppIcon()
	if err != nil {
		return err
	}
	ebiten.SetWindowIcon(appIconImages(src))
	return nil
}
