// Command tmpbbox reports the non-transparent bounding box of the icon webp.
package main

import (
	"bytes"
	"fmt"
	"os"

	"golang.org/x/image/webp"
)

func main() {
	b, err := os.ReadFile("icon/icon.webp")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	src, err := webp.Decode(bytes.NewReader(b))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	bb := src.Bounds()
	// Lossy WebP leaves faint noise; a row/column only counts as content when
	// it holds a meaningful number of solid pixels.
	const thresh = 3 // pixels with a >= 128 needed per row/column
	rowCount := make([]int, bb.Dy())
	colCount := make([]int, bb.Dx())
	for y := bb.Min.Y; y < bb.Max.Y; y++ {
		for x := bb.Min.X; x < bb.Max.X; x++ {
			_, _, _, a := src.At(x, y).RGBA()
			if a>>8 >= 128 {
				rowCount[y-bb.Min.Y]++
				colCount[x-bb.Min.X]++
			}
		}
	}
	first := func(c []int) int {
		for i, v := range c {
			if v >= thresh {
				return i
			}
		}
		return -1
	}
	last := func(c []int) int {
		for i := len(c) - 1; i >= 0; i-- {
			if c[i] >= thresh {
				return i
			}
		}
		return -1
	}
	x0, x1 := bb.Min.X+first(colCount), bb.Min.X+last(colCount)
	y0, y1 := bb.Min.Y+first(rowCount), bb.Min.Y+last(rowCount)
	fmt.Printf("image: %dx%d\n", bb.Dx(), bb.Dy())
	fmt.Printf("visual content box: x %d..%d, y %d..%d (%dx%d)\n", x0, x1, y0, y1, x1-x0+1, y1-y0+1)
	fmt.Printf("margins: left %d, right %d, top %d, bottom %d\n", x0-bb.Min.X, bb.Max.X-1-x1, y0-bb.Min.Y, bb.Max.Y-1-y1)
}