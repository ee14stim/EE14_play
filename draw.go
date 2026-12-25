package main

import (
	"fmt"
	"image"
	"image/color"
	"path/filepath"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// Palette (dark theme).
var (
	colBg       = color.RGBA{0x16, 0x18, 0x1c, 0xff}
	colPanel    = color.RGBA{0x1e, 0x21, 0x27, 0xff}
	colBorder   = color.RGBA{0x30, 0x35, 0x3d, 0xff}
	colBtn      = color.RGBA{0x26, 0x2a, 0x32, 0xff}
	colBtnHover = color.RGBA{0x35, 0x3b, 0x46, 0xff}
	colAccent   = color.RGBA{0xff, 0x7a, 0x2f, 0xff} // playhead + active "ON TOP"
	colText     = color.RGBA{0xe8, 0xeb, 0xef, 0xff}
	colMuted    = color.RGBA{0x8d, 0x96, 0xa3, 0xff}
	colIcon     = color.RGBA{0xd6, 0xdb, 0xe2, 0xff}
	colIconDark = color.RGBA{0x1b, 0x14, 0x0c, 0xff}
	colWavePeak = color.RGBA{0x5c, 0x66, 0x73, 0xff}
	colWaveRMS  = color.RGBA{0x9a, 0xa6, 0xb5, 0xff}
	colWaveZero = color.RGBA{0x2b, 0x30, 0x38, 0xff}
	colError    = color.RGBA{0xff, 0x6b, 0x6b, 0xff}
)

type align int

const (
	alignLeft align = iota
	alignCenter
	alignRight
)

// Layout implements ebiten.Game: the screen maps 1:1 to the window content.
func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	return outsideWidth, outsideHeight
}

// Draw implements ebiten.Game.
func (g *Game) Draw(screen *ebiten.Image) {
	w, h := screen.Bounds().Dx(), screen.Bounds().Dy()
	screen.Fill(colBg)

	mx, my := ebiten.CursorPosition()

	// Toolbar buttons.
	for _, b := range g.buttons(w) {
		g.drawButton(screen, b, contains(b.rect, mx, my))
	}

	// Header: file name on the left, stream info and time on the right.
	const hdrY0, hdrY1 = 0, topBarH
	timeText := g.timeText()
	timeW, _ := text.Measure(timeText, g.faceNormal, 0)
	drawTextIn(screen, timeText, g.faceNormal, w-sidePad, hdrY0, hdrY1, alignRight, colText)

	info := g.infoText()
	infoW := 0.0
	if w >= 760 && info != "" {
		infoW, _ = text.Measure(info, g.faceSmall, 0)
		drawTextIn(screen, info, g.faceSmall, w-sidePad-int(timeW)-16, hdrY0, hdrY1, alignRight, colMuted)
	}

	name := ""
	if len(g.files) > 0 {
		if g.track != nil {
			name = g.track.Name
		} else {
			name = filepath.Base(g.files[g.index])
		}
	}
	const nameX = btnBarX + btnBarW + 8
	avail := float64(w-sidePad) - timeW - 16 - float64(nameX)
	if infoW > 0 {
		avail -= infoW + 16
	}
	if name != "" && avail > 30 {
		drawTextIn(screen, truncateText(name, g.faceNormal, avail), g.faceNormal, nameX, hdrY0, hdrY1, alignLeft, colText)
	}

	// Waveform panel.
	r := g.waveRect(w, h)
	if !r.Empty() {
		vector.FillRect(screen, float32(r.Min.X), float32(r.Min.Y), float32(r.Dx()), float32(r.Dy()), colPanel, false)
		g.ensureWaveImage(r.Dx(), r.Dy())
		if g.waveImg != nil {
			op := &ebiten.DrawImageOptions{}
			op.GeoM.Translate(float64(r.Min.X), float64(r.Min.Y))
			screen.DrawImage(g.waveImg, op)
		}
		strokeRect(screen, r, colBorder)

		// Overlay messages.
		switch {
		case len(g.files) == 0:
			g.drawCentered(screen, r, truncateText("Drop a folder or .wav/.mp3 file here - none found in "+g.dir, g.faceSmall, float64(r.Dx()-20)), colMuted)
		case g.loading:
			g.drawLoading(screen, r, name)
		case g.loadErr != nil:
			g.drawCentered(screen, r, truncateText("Cannot play: "+g.loadErr.Error(), g.faceSmall, float64(r.Dx()-20)), colError)
		}

		// Short confirmation for the G key, drawn over the waveform.
		if g.toast != "" {
			if time.Now().Before(g.toastUntil) {
				g.drawCentered(screen, r, truncateText(g.toast, g.faceSmall, float64(r.Dx()-20)), colText)
			} else {
				g.toast = ""
			}
		}

		// Playhead with its time tag.
		if g.track != nil && g.track.Duration > 0 && !g.loading {
			g.drawPlayhead(screen, r)
		}
	}

	// Filter menu, drawn last so it covers the waveform.
	if g.filterMenuOpen {
		g.drawFilterMenu(screen, w, mx, my)
	}
}

// drawLoading shows the loading message and, once the decoder reports a
// fraction, a slim progress bar underneath it.
func (g *Game) drawLoading(dst *ebiten.Image, r image.Rectangle, name string) {
	frac := 0.0
	if g.progress != nil {
		frac = g.progress.get()
	}
	label := "Loading " + name + " ..."
	if frac > 0 {
		label = fmt.Sprintf("Loading %s ... %d%%", name, int(frac*100+0.5))
	}

	// Message a little above the centre so the bar fits right below it.
	const gap, barH = 12, 6
	cy := (r.Min.Y + r.Max.Y) / 2
	msgRect := image.Rect(r.Min.X, cy-gap-12, r.Max.X, cy-gap+4)
	drawTextIn(dst, truncateText(label, g.faceSmall, float64(r.Dx()-20)), g.faceSmall,
		(r.Min.X+r.Max.X)/2, msgRect.Min.Y, msgRect.Max.Y, alignCenter, colMuted)

	barW := r.Dx() - 60
	if barW > 360 {
		barW = 360
	}
	if barW < 60 {
		barW = r.Dx() - 12 // very narrow window: use what fits
	}
	if barW <= 0 {
		return
	}
	x0 := float32(r.Min.X) + float32(r.Dx()-barW)/2
	y0 := float32(cy + gap - 6)
	vector.FillRect(dst, x0, y0, float32(barW), barH, colBorder, false)
	if frac > 0 {
		w := float32(frac) * float32(barW)
		if w < 2 {
			w = 2
		}
		vector.FillRect(dst, x0, y0, w, barH, colAccent, false)
	}
}

// drawPlayhead draws the vertical play marker and its time tag.
func (g *Game) drawPlayhead(dst *ebiten.Image, r image.Rectangle) {
	pos := g.audio.pos()
	frac := float64(pos) / float64(g.track.Duration)
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	x := float32(r.Min.X) + float32(frac*float64(r.Dx()))

	// Vertical line, kept inside the panel.
	lineX := x - 1
	if lineX < float32(r.Min.X) {
		lineX = float32(r.Min.X)
	}
	if lineX > float32(r.Max.X)-2 {
		lineX = float32(r.Max.X) - 2
	}
	vector.FillRect(dst, lineX, float32(r.Min.Y), 2, float32(r.Dy()), colAccent, false)

	// Time tag near the bottom of the line.
	label := formatTime(pos)
	tw, th := text.Measure(label, g.faceTag, 0)
	tagW := float32(tw) + 10
	tagH := float32(th) + 3
	tagX := x - tagW/2
	if tagX < float32(r.Min.X)+2 {
		tagX = float32(r.Min.X) + 2
	}
	if tagX+tagW > float32(r.Max.X)-2 {
		tagX = float32(r.Max.X) - 2 - tagW
	}
	tagY := float32(r.Max.Y) - tagH - 4
	vector.FillRect(dst, tagX, tagY, tagW, tagH, colAccent, false)
	drawTextIn(dst, label, g.faceTag, int(tagX+tagW/2), int(tagY), int(tagY+tagH), alignCenter, colIconDark)
}

// drawButton renders one toolbar button.
func (g *Game) drawButton(dst *ebiten.Image, b uiButton, hovered bool) {
	r := b.rect
	clr := colBtn
	var iconClr color.Color = colIcon
	if (b.kind == btnTopmost && g.topmost) || (b.kind == btnFilter && g.filterMenuOpen) || (b.kind == btnBar && g.barHidden) {
		clr = colAccent
		iconClr = colIconDark
	} else if hovered {
		clr = colBtnHover
	}
	vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Dx()), float32(r.Dy()), clr, false)

	cx := float32(r.Min.X+r.Max.X) / 2
	cy := float32(r.Min.Y+r.Max.Y) / 2
	switch b.kind {
	case btnPlayPause:
		if g.audio.playing {
			vector.FillRect(dst, cx-6, cy-7, 4, 14, iconClr, false)
			vector.FillRect(dst, cx+2, cy-7, 4, 14, iconClr, false)
		} else {
			fillTriangle(dst, cx-5, cy-7, cx+7, cy, cx-5, cy+7, iconClr)
		}
	case btnPrev:
		vector.FillRect(dst, cx-9, cy-7, 3, 14, iconClr, false)
		fillTriangle(dst, cx+6, cy-7, cx-4, cy, cx+6, cy+7, iconClr)
	case btnNext:
		fillTriangle(dst, cx-6, cy-7, cx+4, cy, cx-6, cy+7, iconClr)
		vector.FillRect(dst, cx+6, cy-7, 3, 14, iconClr, false)
	case btnTopmost:
		drawTextIn(dst, "ON TOP", g.faceSmall, int(cx), r.Min.Y, r.Max.Y, alignCenter, iconClr)
	case btnFilter:
		label := "FILTER"
		if !g.audio.filterEnabled {
			label = "FILTER OFF"
		}
		drawTextIn(dst, label, g.faceSmall, int(cx), r.Min.Y, r.Max.Y, alignCenter, iconClr)
	case btnBar:
		label := "BAR"
		if g.barHidden {
			label = "BAR OFF"
		}
		drawTextIn(dst, label, g.faceSmall, int(cx), r.Min.Y, r.Max.Y, alignCenter, iconClr)
	}
}

// filterRowCount is the number of cutoff sliders in the filter menu: row 0 is
// the lower cutoff (high-pass) and row 1 the upper one (low-pass).
const filterRowCount = 2

// filterMenuRect returns the dropdown panel drawn under the FILTER button.
func (g *Game) filterMenuRect(w int) image.Rectangle {
	const menuW, menuH = 268, 76
	x0 := btnFilterX
	if x0+menuW > w-sidePad {
		x0 = w - sidePad - menuW
	}
	if x0 < sidePad {
		x0 = sidePad
	}
	y0 := topBarH + 2
	return image.Rect(x0, y0, x0+menuW, y0+menuH)
}

// filterRowRect returns the strip of menu row i inside the panel.
func (g *Game) filterRowRect(w, i int) image.Rectangle {
	m := g.filterMenuRect(w)
	const padY, rowH = 8, 30
	y := m.Min.Y + padY + i*rowH
	return image.Rect(m.Min.X+10, y, m.Max.X-10, y+rowH)
}

// filterTrackRect returns the slider track of row i: the part of the row
// between the label and the frequency readout.
func (g *Game) filterTrackRect(w, i int) image.Rectangle {
	row := g.filterRowRect(w, i)
	const labelW, valueW = 46, 62
	x0 := row.Min.X + labelW
	x1 := row.Max.X - valueW
	cy := (row.Min.Y + row.Max.Y) / 2
	return image.Rect(x0, cy-2, x1, cy+2)
}

// filterHitRect returns the area that grabs the slider of row i: the track
// widened a little so the thin bar is easy to hit.
func (g *Game) filterHitRect(w, i int) image.Rectangle {
	row := g.filterRowRect(w, i)
	tr := g.filterTrackRect(w, i)
	return image.Rect(tr.Min.X-4, row.Min.Y, tr.Max.X+4, row.Max.Y)
}

// drawFilterMenu renders the band-filter dropdown: one logarithmic slider per
// cutoff, the lower one (high-pass) and the upper one (low-pass), each with a
// live readout in Hz.
func (g *Game) drawFilterMenu(dst *ebiten.Image, screenW, mx, my int) {
	r := g.filterMenuRect(screenW)
	// 1px border around the panel so it stands out from the waveform.
	vector.FillRect(dst, float32(r.Min.X-1), float32(r.Min.Y-1), float32(r.Dx()+2), float32(r.Dy()+2), colBorder, false)
	vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Dx()), float32(r.Dy()), colPanel, false)

	for i := 0; i < filterRowCount; i++ {
		row := g.filterRowRect(screenW, i)
		label, hz := "LOWER", g.audio.hpHz
		if i == 1 {
			label, hz = "UPPER", g.audio.lpHz
		}
		drawTextIn(dst, label, g.faceSmall, row.Min.X, row.Min.Y, row.Max.Y, alignLeft, colMuted)

		tr := g.filterTrackRect(screenW, i)
		vector.FillRect(dst, float32(tr.Min.X), float32(tr.Min.Y), float32(tr.Dx()), float32(tr.Dy()), colBorder, false)

		knobX := float32(filterXAt(hz, tr.Min.X, tr.Max.X, filterMinHz, filterMaxHz))
		knobClr := colAccent
		if g.filterDrag != i+1 && !contains(row, mx, my) {
			knobClr = colMuted
		}
		vector.FillRect(dst, knobX-2, float32(row.Min.Y)+6, 4, float32(row.Dy())-12, knobClr, false)

		drawTextIn(dst, fmt.Sprintf("%d Hz", hz), g.faceSmall, row.Max.X, row.Min.Y, row.Max.Y, alignRight, colText)
	}
}

// ensureWaveImage (re)renders the cached waveform image when the track or the
// panel size changed.
func (g *Game) ensureWaveImage(w, h int) {
	if g.waveImg != nil && g.waveTrack == g.track && g.waveW == w && g.waveH == h {
		return
	}
	img := ebiten.NewImage(w, h)
	img.Fill(colPanel)
	if g.track != nil && len(g.track.peaks[0]) > 0 {
		drawPeaks(img, g.track, w, h, g.faceTag)
	}
	g.waveImg = img
	g.waveTrack = g.track
	g.waveW, g.waveH = w, h
}

// drawPeaks renders the waveform into img: one lane per channel, each with an
// envelope (min/max) band plus a brighter RMS body, one vertical bar per pixel
// column. Stereo sources get two stacked lanes ("L" above "R"), mono sources
// get a single full-height lane.
func drawPeaks(img *ebiten.Image, t *Track, w, h int, face text.Face) {
	lanes := 1
	if t.SrcChans >= 2 && len(t.peaks[1]) > 0 {
		lanes = 2
	}
	laneH := h / lanes
	for i := 0; i < lanes; i++ {
		y0, lh := i*laneH, laneH
		if i == lanes-1 {
			lh = h - y0 // the last lane takes the remainder
		}
		drawLane(img, t.peaks[i], t.Frames(), w, y0, lh)

		if lanes == 2 {
			label := "L"
			if i == 1 {
				label = "R"
			}
			// Small channel badge in the lane's top-left corner.
			vector.FillRect(img, 3, float32(y0)+3, 15, 15, colPanel, false)
			drawTextIn(img, label, face, 10, y0+3, y0+18, alignCenter, colMuted)
		}
	}
	if lanes == 2 {
		vector.FillRect(img, 0, float32(laneH)-1, float32(w), 1, colWaveZero, false)
	}
}

// drawLane renders one waveform lane into [y0, y0+laneH).
func drawLane(img *ebiten.Image, peaks []peak, frames, w, y0, laneH int) {
	if laneH <= 0 {
		return
	}
	minCols, maxCols, rmsCols := columnPeaks(peaks, frames, w)

	mid := float32(y0) + float32(laneH)/2
	scale := (float32(laneH)/2 - 3) / 32768
	if scale <= 0 {
		return
	}
	vector.FillRect(img, 0, mid, float32(w), 1, colWaveZero, false)

	for x := 0; x < w; x++ {
		top := mid - float32(maxCols[x])*scale
		bottom := mid - float32(minCols[x])*scale
		if bottom-top < 1 {
			bottom = top + 1
		}
		vector.FillRect(img, float32(x), top, 1, bottom-top, colWavePeak, false)

		if rms := float32(rmsCols[x]) * scale; rms > 0 {
			vector.FillRect(img, float32(x), mid-rms, 1, rms*2, colWaveRMS, false)
		}
	}
}

// drawCentered draws s centered inside r.
func (g *Game) drawCentered(dst *ebiten.Image, r image.Rectangle, s string, clr color.Color) {
	if s == "" {
		return
	}
	drawTextIn(dst, s, g.faceSmall, (r.Min.X+r.Max.X)/2, r.Min.Y, r.Max.Y, alignCenter, clr)
}

// drawTextIn draws s vertically centered in [y0, y1), anchored horizontally at
// anchorX according to al.
func drawTextIn(dst *ebiten.Image, s string, face text.Face, anchorX, y0, y1 int, al align, clr color.Color) {
	tw, th := text.Measure(s, face, 0)
	var x float64
	switch al {
	case alignCenter:
		x = float64(anchorX) - tw/2
	case alignRight:
		x = float64(anchorX) - tw
	default:
		x = float64(anchorX)
	}
	y := float64(y0) + (float64(y1-y0)-th)/2
	op := &text.DrawOptions{}
	op.GeoM.Translate(x, y)
	op.ColorScale.ScaleWithColor(clr)
	text.Draw(dst, s, face, op)
}

// truncateText shortens s with an ellipsis so it fits into maxWidth pixels.
func truncateText(s string, face text.Face, maxWidth float64) string {
	if w, _ := text.Measure(s, face, 0); w <= maxWidth {
		return s
	}
	const ellipsis = "…"
	r := []rune(s)
	for len(r) > 0 {
		r = r[:len(r)-1]
		candidate := string(r) + ellipsis
		if w, _ := text.Measure(candidate, face, 0); w <= maxWidth {
			return candidate
		}
	}
	return ellipsis
}

// strokeRect draws a 1px outline just inside r.
func strokeRect(dst *ebiten.Image, r image.Rectangle, clr color.Color) {
	x0, y0 := float32(r.Min.X), float32(r.Min.Y)
	w, h := float32(r.Dx()), float32(r.Dy())
	vector.FillRect(dst, x0, y0, w, 1, clr, false)         // top
	vector.FillRect(dst, x0, y0+h-1, w, 1, clr, false)     // bottom
	vector.FillRect(dst, x0, y0+1, 1, h-2, clr, false)     // left
	vector.FillRect(dst, x0+w-1, y0+1, 1, h-2, clr, false) // right
}

// fillTriangle fills the triangle (x1,y1)-(x2,y2)-(x3,y3).
func fillTriangle(dst *ebiten.Image, x1, y1, x2, y2, x3, y3 float32, clr color.Color) {
	var p vector.Path
	p.MoveTo(x1, y1)
	p.LineTo(x2, y2)
	p.LineTo(x3, y3)
	p.Close()
	vector.FillPath(dst, &p, nil, nil)
}
