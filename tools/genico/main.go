// Command genico converts the application's WebP icon into a multi-size ICO
// file for embedding into ee14play.exe as a Windows resource. Run it from the
// module root whenever icon/icon.webp changes:
//
//	go run ./tools/genico
//
// The ICO holds PNG-compressed entries, which Windows has supported since
// Vista; Explorer and the taskbar pick the size they need.
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/png"
	"os"

	"golang.org/x/image/draw"
	"golang.org/x/image/webp"
)

// icoSizes are the icon entries written into the ICO file: 16 and 20 for
// small views, 32/48 for the taskbar and Alt+Tab, 256 for large icon views.
var icoSizes = []int{16, 20, 24, 32, 40, 48, 64, 96, 128, 256}

func main() {
	in := flag.String("in", "icon/icon.webp", "source WebP image")
	out := flag.String("out", "icon/icon.ico", "destination ICO file")
	flag.Parse()

	webpBytes, err := os.ReadFile(*in)
	if err != nil {
		fmt.Fprintln(os.Stderr, "genico:", err)
		os.Exit(1)
	}
	src, err := webp.Decode(bytes.NewReader(webpBytes))
	if err != nil {
		fmt.Fprintln(os.Stderr, "genico: decode", *in+":", err)
		os.Exit(1)
	}

	// Only keep sizes the source can fill without upscaling; a tiny source
	// still gets one entry of its own size.
	sb := src.Bounds()
	side := min(sb.Dx(), sb.Dy())
	var sizes []int
	for _, s := range icoSizes {
		if s <= side {
			sizes = append(sizes, s)
		}
	}
	if len(sizes) == 0 {
		sizes = []int{side}
	}

	if err := writeICO(*out, src, sizes); err != nil {
		fmt.Fprintln(os.Stderr, "genico:", err)
		os.Exit(1)
	}
	fmt.Printf("wrote %s (%d entries: %v)\n", *out, len(sizes), sizes)
}

// writeICO writes src scaled to each size in sizes as a PNG-compressed ICO
// file. Non-square sources are centre-cropped, matching the runtime window
// icon in icon.go.
func writeICO(path string, src image.Image, sizes []int) error {
	var pngs [][]byte
	for _, size := range sizes {
		dst := image.NewRGBA(image.Rect(0, 0, size, size))
		draw.CatmullRom.Scale(dst, dst.Bounds(), src, cropSquare(src.Bounds()), draw.Over, nil)
		var buf bytes.Buffer
		if err := png.Encode(&buf, dst); err != nil {
			return fmt.Errorf("encode %dpx PNG: %w", size, err)
		}
		pngs = append(pngs, buf.Bytes())
	}

	var ico bytes.Buffer
	// ICONDIR: reserved (must be 0), type 1 (icon), entry count.
	binary.Write(&ico, binary.LittleEndian, uint16(0))
	binary.Write(&ico, binary.LittleEndian, uint16(1))
	binary.Write(&ico, binary.LittleEndian, uint16(len(pngs)))

	// ICONDIRENTRY records: width/height bytes are 0 for 256, plane and bit
	// count are 1 and 32 for PNG entries; offsets are filled in below.
	offset := uint32(6 + 16*len(pngs))
	for i, data := range pngs {
		size := sizes[i]
		dim := byte(size)
		if size == 256 {
			dim = 0
		}
		ico.WriteByte(dim)                                  // width
		ico.WriteByte(dim)                                  // height
		ico.WriteByte(0)                                    // palette size
		ico.WriteByte(0)                                    // reserved
		binary.Write(&ico, binary.LittleEndian, uint16(1))  // planes
		binary.Write(&ico, binary.LittleEndian, uint16(32)) // bits per pixel
		binary.Write(&ico, binary.LittleEndian, uint32(len(data)))
		binary.Write(&ico, binary.LittleEndian, offset)
		offset += uint32(len(data))
	}
	for _, data := range pngs {
		ico.Write(data)
	}
	return os.WriteFile(path, ico.Bytes(), 0o644)
}

// cropSquare returns the largest centred square inside b.
func cropSquare(b image.Rectangle) image.Rectangle {
	side := min(b.Dx(), b.Dy())
	return image.Rect(0, 0, side, side).Add(image.Pt(
		b.Min.X+(b.Dx()-side)/2,
		b.Min.Y+(b.Dy()-side)/2,
	))
}
