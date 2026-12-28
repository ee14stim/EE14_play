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

// Draw implements ebiten.Game. Every colour comes from the active theme (see
// theme.go), so the dark and the retro interface are drawn by the same code
// with retro-only branches for the bezel, the graticule, the beveled buttons
// and the metal case.
func (g *Game) Draw(screen *ebiten.Image) {
	w, h := screen.Bounds().Dx(), screen.Bounds().Dy()
	th := g.th()
	screen.Fill(th.bg)
	if th.retro {
		drawCaseTexture(screen, w, h, th)
	}

	mx, my := ebiten.CursorPosition()

	// Header strip: in the retro theme the buttons and readouts sit on a
	// recessed band of the case; the dark theme has no band.
	const hdrY0, hdrY1 = 0, topBarH
	if th.retro {
		vector.FillRect(screen, 0, 0, float32(w), topBarH-1, th.barBg, false)
		vector.FillRect(screen, 0, topBarH-1, float32(w), 1, th.border, false)
	}

	// Toolbar buttons.
	for _, b := range g.buttons(w) {
		g.drawButton(screen, b, contains(b.rect, mx, my))
	}

	// Header: file name on the left, stream info and time on the right.
	timeText := g.timeText()
	timeW, _ := text.Measure(timeText, g.timeFace(th), 0)
	if th.retro {
		// The LED readout is boxed, so its padding comes out of the space
		// left for the file name.
		timeW += 2 * readoutPadX
		g.drawTimeReadout(screen, timeText, w, hdrY0, hdrY1, th)
	} else {
		drawTextIn(screen, timeText, g.faceNormal, w-sidePad, hdrY0, hdrY1, alignRight, th.text)
	}

	info := g.infoText()
	infoW := 0.0
	if w >= 760 && info != "" {
		infoW, _ = text.Measure(info, g.faceSmall, 0)
		drawTextIn(screen, info, g.faceSmall, w-sidePad-int(timeW)-16, hdrY0, hdrY1, alignRight, th.muted)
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
		drawTextIn(screen, truncateText(name, g.faceNormal, avail), g.faceNormal, nameX, hdrY0, hdrY1, alignLeft, th.text)
	}

	// Waveform panel. r is the panel, sr the part of it the trace is drawn in:
	// the same rectangle in the dark theme, inset by the bezel in the retro
	// theme. Everything placed over the waveform uses sr so the trace, the
	// playhead and the mouse stay in step with each other.
	r := g.waveRect(w, h)
	sr := g.waveScreenRect(w, h)
	if !r.Empty() && !sr.Empty() {
		if th.retro {
			drawScopeBezel(screen, r, th)
		} else {
			vector.FillRect(screen, float32(r.Min.X), float32(r.Min.Y), float32(r.Dx()), float32(r.Dy()), th.panel, false)
		}
		g.ensureWaveImage(sr.Dx(), sr.Dy())
		if g.waveImg != nil {
			op := &ebiten.DrawImageOptions{}
			op.GeoM.Translate(float64(sr.Min.X), float64(sr.Min.Y))
			screen.DrawImage(g.waveImg, op)
		}
		if th.retro {
			strokeRect(screen, sr, th.bezelLo) // the glass edge inside the bezel
		} else {
			strokeRect(screen, r, th.border)
		}

		// Overlay messages.
		switch {
		case len(g.files) == 0:
			g.drawCentered(screen, sr, truncateText("Drop a folder or .wav/.mp3 file here - none found in "+g.dir, g.faceSmall, float64(sr.Dx()-20)), screenText(th))
		case g.loading:
			g.drawLoading(screen, sr, name)
		case g.loadErr != nil:
			g.drawCentered(screen, sr, truncateText("Cannot play: "+g.loadErr.Error(), g.faceSmall, float64(sr.Dx()-20)), th.error)
		}

		// Short confirmation for the G and V keys, drawn over the waveform.
		if g.toast != "" {
			if time.Now().Before(g.toastUntil) {
				g.drawCentered(screen, sr, truncateText(g.toast, g.faceSmall, float64(sr.Dx()-20)), screenBright(th))
			} else {
				g.toast = ""
			}
		}

		// Playhead with its time tag.
		if g.track != nil && g.track.Duration > 0 && !g.loading {
			g.drawPlayhead(screen, sr)
		}
	}

	// Filter menu, drawn last so it covers the waveform.
	if g.filterMenuOpen {
		g.drawFilterMenu(screen, w, mx, my)
	}

	// Development aid: -shot captures a frame and Update then stops the game.
	g.maybeShot(screen)
}

// drawLoading shows the loading message and, once the decoder reports a
// fraction, a slim progress bar underneath it.
func (g *Game) drawLoading(dst *ebiten.Image, r image.Rectangle, name string) {
	th := g.th()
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
		(r.Min.X+r.Max.X)/2, msgRect.Min.Y, msgRect.Max.Y, alignCenter, screenText(th))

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
	// The dark theme fills the bar with the accent colour; the retro theme
	// uses the graticule green and the phosphor trace so it sits on the CRT.
	barBg, barClr := color.Color(th.border), color.Color(th.accent)
	if th.retro {
		barBg, barClr = th.gridMain, th.trace
	}
	vector.FillRect(dst, x0, y0, float32(barW), barH, barBg, false)
	if frac > 0 {
		w := float32(frac) * float32(barW)
		if w < 2 {
			w = 2
		}
		vector.FillRect(dst, x0, y0, w, barH, barClr, false)
	}
}

// drawPlayhead draws the vertical play marker and its time tag.
func (g *Game) drawPlayhead(dst *ebiten.Image, r image.Rectangle) {
	th := g.th()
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
	vector.FillRect(dst, lineX, float32(r.Min.Y), 2, float32(r.Dy()), th.accent, false)

	// Time tag near the bottom of the line.
	label := formatTime(pos)
	tw, thh := text.Measure(label, g.faceTag, 0)
	tagW := float32(tw) + 10
	tagH := float32(thh) + 3
	tagX := x - tagW/2
	if tagX < float32(r.Min.X)+2 {
		tagX = float32(r.Min.X) + 2
	}
	if tagX+tagW > float32(r.Max.X)-2 {
		tagX = float32(r.Max.X) - 2 - tagW
	}
	tagY := float32(r.Max.Y) - tagH - 4
	vector.FillRect(dst, tagX, tagY, tagW, tagH, th.accent, false)
	drawTextIn(dst, label, g.faceTag, int(tagX+tagW/2), int(tagY), int(tagY+tagH), alignCenter, th.iconDark)
}

// readoutPadX is the padding inside the retro LED time readout.
const readoutPadX = 6

// timeFace returns the font the playhead time is drawn in for a theme.
func (g *Game) timeFace(th *theme) text.Face {
	if th.retro {
		return g.faceMono
	}
	return g.faceNormal
}

// drawTimeReadout shows the playhead time in a green-on-black LED box, the way
// the retro interface displays it in the header strip.
func (g *Game) drawTimeReadout(dst *ebiten.Image, s string, w, y0, y1 int, th *theme) {
	tw, _ := text.Measure(s, g.faceMono, 0)
	boxW := float32(tw) + 2*readoutPadX
	boxH := float32(y1-y0) - 12
	x1 := float32(w - sidePad)
	x0 := x1 - boxW
	by := float32(y0) + (float32(y1-y0)-boxH)/2
	box := image.Rect(int(x0), int(by), int(x0+boxW), int(by+boxH))
	vector.FillRect(dst, x0, by, boxW, boxH, th.ledBg, false)
	strokeRect(dst, box, th.bezel) // brass rim, like the CRT frame
	drawTextIn(dst, s, g.faceMono, int(x1-readoutPadX), box.Min.Y, box.Max.Y, alignRight, th.ledText)
}

// drawButton renders one toolbar button.
func (g *Game) drawButton(dst *ebiten.Image, b uiButton, hovered bool) {
	th := g.th()
	if th.retro {
		g.drawRetroButton(dst, b, hovered, th)
		return
	}
	r := b.rect
	clr := th.btn
	var iconClr color.Color = th.icon
	if (b.kind == btnTopmost && g.topmost) || (b.kind == btnFilter && g.filterMenuOpen) || (b.kind == btnBar && g.barHidden) {
		clr = th.accent
		iconClr = th.iconDark
	} else if hovered {
		clr = th.btnHover
	}
	vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Dx()), float32(r.Dy()), clr, false)
	g.drawButtonGlyph(dst, b.kind, r, g.faceSmall, iconClr)
}

// drawRetroButton renders one toolbar button as a chunky beveled key: a dark
// rim, a face with a highlight along the top and a shadow along the bottom, and
// the label on top. The face is white plastic while the switch the key carries
// is off and turns into the colour of its function while it is on (see
// retroButtonFace); a lit key is drawn pressed in, a pixel lower and without
// the top highlight.
func (g *Game) drawRetroButton(dst *ebiten.Image, b uiButton, hovered bool, th *theme) {
	r := b.rect
	lit := g.retroButtonLit(b.kind)
	face, hi, lo, ink := retroButtonFace(th, b.kind, lit)

	// Rim: the dark metal collar the key sits in, with a glint on its top edge.
	fillRoundRect(dst, r, 5, th.btnRim)
	vector.FillRect(dst, float32(r.Min.X)+5, float32(r.Min.Y), float32(r.Dx())-10, 1, th.btnRimHi, false)

	// Face: shadow base, face on top, so the shadow shows along the edges.
	fr := r.Inset(2)
	if hovered {
		face = hi
	}
	if lit {
		fr = fr.Add(image.Pt(0, 1))
	}
	fillRoundRect(dst, fr, 4, lo)
	fillRoundRect(dst, fr.Inset(1), 3, face)
	if !lit {
		vector.FillRect(dst, float32(fr.Min.X)+4, float32(fr.Min.Y)+1, float32(fr.Dx())-8, 1, hi, false)
	}

	g.drawButtonGlyph(dst, b.kind, fr, g.faceMonoBold, ink)
}

// drawButtonGlyph draws the icon or label of a button centred in r. The dark
// theme passes its small proportional face, the retro theme its mono face.
func (g *Game) drawButtonGlyph(dst *ebiten.Image, kind buttonKind, r image.Rectangle, face text.Face, clr color.Color) {
	cx := float32(r.Min.X+r.Max.X) / 2
	cy := float32(r.Min.Y+r.Max.Y) / 2
	switch kind {
	case btnPlayPause:
		if g.audio.playing {
			vector.FillRect(dst, cx-6, cy-7, 4, 14, clr, false)
			vector.FillRect(dst, cx+2, cy-7, 4, 14, clr, false)
		} else {
			fillTriangle(dst, cx-5, cy-7, cx+7, cy, cx-5, cy+7, clr)
		}
	case btnPrev:
		vector.FillRect(dst, cx-9, cy-7, 3, 14, clr, false)
		fillTriangle(dst, cx+6, cy-7, cx-4, cy, cx+6, cy+7, clr)
	case btnNext:
		fillTriangle(dst, cx-6, cy-7, cx+4, cy, cx-6, cy+7, clr)
		vector.FillRect(dst, cx+6, cy-7, 3, 14, clr, false)
	case btnTopmost:
		drawTextIn(dst, "ON TOP", face, int(cx), r.Min.Y, r.Max.Y, alignCenter, clr)
	case btnFilter:
		label := "FILTER"
		if !g.audio.filterEnabled {
			label = "FILTER OFF"
		}
		drawTextIn(dst, label, face, int(cx), r.Min.Y, r.Max.Y, alignCenter, clr)
	case btnBar:
		label := "BAR"
		if g.barHidden {
			label = "BAR OFF"
		}
		drawTextIn(dst, label, face, int(cx), r.Min.Y, r.Max.Y, alignCenter, clr)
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
// live readout in Hz. In the retro theme the panel is brass-rimmed so it reads
// as a lid opening on the case.
func (g *Game) drawFilterMenu(dst *ebiten.Image, screenW, mx, my int) {
	th := g.th()
	r := g.filterMenuRect(screenW)
	// 1px border around the panel so it stands out from the waveform.
	edge := color.Color(th.border)
	if th.retro {
		edge = th.bezel
	}
	vector.FillRect(dst, float32(r.Min.X-1), float32(r.Min.Y-1), float32(r.Dx()+2), float32(r.Dy()+2), edge, false)
	vector.FillRect(dst, float32(r.Min.X), float32(r.Min.Y), float32(r.Dx()), float32(r.Dy()), th.panel, false)

	for i := 0; i < filterRowCount; i++ {
		row := g.filterRowRect(screenW, i)
		label, hz := "LOWER", g.audio.hpHz
		if i == 1 {
			label, hz = "UPPER", g.audio.lpHz
		}
		drawTextIn(dst, label, g.faceSmall, row.Min.X, row.Min.Y, row.Max.Y, alignLeft, th.muted)

		tr := g.filterTrackRect(screenW, i)
		trackClr := color.Color(th.border)
		if th.retro {
			trackClr = th.bezelLo // recessed slot in the metal
		}
		vector.FillRect(dst, float32(tr.Min.X), float32(tr.Min.Y), float32(tr.Dx()), float32(tr.Dy()), trackClr, false)

		knobX := float32(filterXAt(hz, tr.Min.X, tr.Max.X, filterMinHz, filterMaxHz))
		knobClr := color.Color(th.accent)
		if g.filterDrag != i+1 && !contains(row, mx, my) {
			knobClr = th.muted
		}
		vector.FillRect(dst, knobX-2, float32(row.Min.Y)+6, 4, float32(row.Dy())-12, knobClr, false)

		drawTextIn(dst, fmt.Sprintf("%d Hz", hz), g.faceSmall, row.Max.X, row.Min.Y, row.Max.Y, alignRight, th.text)
	}
}

// waveCacheValid reports whether the cached waveform image still matches the
// track, the image size and the active interface.
func (g *Game) waveCacheValid(w, h int) bool {
	return g.waveImg != nil && g.waveTrack == g.track && g.waveW == w && g.waveH == h && g.waveTheme == g.theme
}

// ensureWaveImage (re)renders the cached waveform image when the track, the
// size or the active interface changed. The retro theme paints the graticule
// onto the glass under the trace, so the theme is part of the cache key and a
// switch in V rebuilds the image.
func (g *Game) ensureWaveImage(w, h int) {
	if g.waveCacheValid(w, h) {
		return
	}
	th := g.th()
	img := ebiten.NewImage(w, h)
	if th.retro {
		img.Fill(th.screen)
		drawScopeGrid(img, w, h, th)
	} else {
		img.Fill(th.panel)
	}
	if g.track != nil && len(g.track.peaks[0]) > 0 {
		drawPeaks(img, g.track, w, h, th, g.faceTag, g.faceMono)
	}
	g.waveImg = img
	g.waveTrack = g.track
	g.waveW, g.waveH = w, h
	g.waveTheme = g.theme
}

// drawPeaks renders the waveform into img: one lane per channel, each with an
// envelope (min/max) band plus a brighter RMS body, one vertical bar per pixel
// column. Stereo sources get two stacked lanes ("L" above "R" badges in the
// dark theme, LEFT / RIGHT captions on the CRT in the retro theme), mono
// sources get a single full-height lane.
func drawPeaks(img *ebiten.Image, t *Track, w, h int, th *theme, faceTag, faceMono text.Face) {
	lanes := 1
	if t.SrcChans >= 2 && len(t.peaks[1]) > 0 {
		lanes = 2
	}
	laneH := h / lanes

	// The retro captions are printed on the glass under the trace: the beam
	// writes over them, so they read cleanly where the music is quiet instead
	// of blurring into the phosphor where it is loud.
	if th.retro {
		if lanes == 2 {
			drawTextIn(img, "LEFT", faceMono, 8, 4, 18, alignLeft, th.scopeText)
			drawTextIn(img, "RIGHT", faceMono, 8, laneH+4, laneH+18, alignLeft, th.scopeText)
		}
		caption := "MONO SOUNDWAVE"
		if lanes == 2 {
			caption = "STEREO SOUNDWAVE"
		}
		drawTextIn(img, caption, faceMono, w/2, h-17, h-3, alignCenter, th.scopeText)
	}

	for i := 0; i < lanes; i++ {
		y0, lh := i*laneH, laneH
		if i == lanes-1 {
			lh = h - y0 // the last lane takes the remainder
		}
		drawLane(img, t.peaks[i], t.Frames(), w, y0, lh, th)

		if lanes < 2 || th.retro {
			continue
		}
		label := "L"
		if i == 1 {
			label = "R"
		}
		// Small channel badge in the lane's top-left corner.
		vector.FillRect(img, 3, float32(y0)+3, 15, 15, th.panel, false)
		drawTextIn(img, label, faceTag, 10, y0+3, y0+18, alignCenter, th.muted)
	}
	if lanes == 2 {
		clr := color.Color(th.waveZero)
		if th.retro {
			clr = th.gridMain
		}
		vector.FillRect(img, 0, float32(laneH)-1, float32(w), 1, clr, false)
	}
}

// drawLane renders one waveform lane into [y0, y0+laneH).
func drawLane(img *ebiten.Image, peaks []peak, frames, w, y0, laneH int, th *theme) {
	if laneH <= 0 {
		return
	}
	minCols, maxCols, rmsCols := columnPeaks(peaks, frames, w)

	mid := float32(y0) + float32(laneH)/2
	scale := (float32(laneH)/2 - 3) / 32768
	if scale <= 0 {
		return
	}
	envClr, bodyClr := color.Color(th.wavePeak), color.Color(th.waveRMS)
	if th.retro {
		// On the CRT the envelope is dim phosphor and the RMS body the bright
		// trace; a wider translucent pass behind them gives the tube glow.
		envClr, bodyClr = th.traceDim, th.trace
		for x := 0; x < w; x++ {
			top, bottom := laneSpan(mid, scale, minCols[x], maxCols[x])
			vector.FillRect(img, float32(x)-1, top-1, 3, bottom-top+2, th.traceGlow, false)
		}
	} else {
		vector.FillRect(img, 0, mid, float32(w), 1, th.waveZero, false)
	}

	for x := 0; x < w; x++ {
		top, bottom := laneSpan(mid, scale, minCols[x], maxCols[x])
		vector.FillRect(img, float32(x), top, 1, bottom-top, envClr, false)

		if rms := float32(rmsCols[x]) * scale; rms > 0 {
			vector.FillRect(img, float32(x), mid-rms, 1, rms*2, bodyClr, false)
		}
	}
}

// laneSpan returns the top and bottom of one column's envelope bar, at least
// one pixel tall so silence still draws a line.
func laneSpan(mid, scale float32, minPk, maxPk int16) (top, bottom float32) {
	top = mid - float32(maxPk)*scale
	bottom = mid - float32(minPk)*scale
	if bottom-top < 1 {
		bottom = top + 1
	}
	return top, bottom
}

// drawScopeGrid draws the graticule of the oscilloscope glass: a fine grid over
// the whole tube, brighter centre axes with tick marks every few pixels along
// them, the way the graticule of a bench scope is ruled.
func drawScopeGrid(dst *ebiten.Image, w, h int, th *theme) {
	const step = 24
	fw, fh := float32(w), float32(h)
	for x := step; x < w; x += step {
		vector.FillRect(dst, float32(x), 0, 1, fh, th.grid, false)
	}
	for y := step; y < h; y += step {
		vector.FillRect(dst, 0, float32(y), fw, 1, th.grid, false)
	}

	// Centre axes.
	midY := float32(h / 2)
	midX := w / 2
	vector.FillRect(dst, 0, midY, fw, 1, th.gridMain, false)
	vector.FillRect(dst, float32(midX), 0, 1, fh, th.gridMain, false)

	// Ticks on the horizontal axis every 6px, taller on the grid lines.
	for x := 6; x < w; x += 6 {
		th2 := float32(2)
		if x%step == 0 {
			th2 = 4
		}
		vector.FillRect(dst, float32(x), midY-th2/2, 1, th2, th.gridMain, false)
	}
	// Ticks on the vertical axis every 8px, longer on the grid lines.
	for y := 8; y < h; y += 8 {
		wd := float32(2)
		if y%step == 0 {
			wd = 4
		}
		vector.FillRect(dst, float32(midX)-wd/2, float32(y), wd, 1, th.gridMain, false)
	}
}

// drawScopeBezel draws the brass frame that holds the CRT: a dark outer edge, a
// bright frame with a lit top edge and a shadowed bottom edge, the recess the
// glass sits in, and a screw in each corner.
func drawScopeBezel(dst *ebiten.Image, r image.Rectangle, th *theme) {
	fillRoundRect(dst, r, 8, th.bezelLo)
	frame := r.Inset(1)
	fillRoundRect(dst, frame, 7, th.bezel)
	vector.FillRect(dst, float32(frame.Min.X)+8, float32(frame.Min.Y)+1, float32(frame.Dx())-16, 1, th.bezelHi, false)
	vector.FillRect(dst, float32(frame.Min.X)+8, float32(frame.Max.Y)-2, float32(frame.Dx())-16, 1, th.bezelLo, false)
	// The recess under the glass: the wave image covers all but a 2px shadow.
	fillRoundRect(dst, r.Inset(th.crtFrame-2), 4, th.bezelLo)
	for _, p := range [4]image.Point{
		{r.Min.X + 5, r.Min.Y + 5},
		{r.Max.X - 5, r.Min.Y + 5},
		{r.Min.X + 5, r.Max.Y - 5},
		{r.Max.X - 5, r.Max.Y - 5},
	} {
		vector.FillCircle(dst, float32(p.X), float32(p.Y), 2, th.screw, true)
	}
}

// drawCaseTexture gives the retro case its painted-metal look with a fine
// horizontal banding across the whole window.
func drawCaseTexture(dst *ebiten.Image, w, h int, th *theme) {
	for y := 2; y < h; y += 4 {
		vector.FillRect(dst, 0, float32(y), float32(w), 1, th.band, false)
	}
}

// screenText returns the colour of secondary text drawn over the wave area:
// muted grey on the dark panel, phosphor green on the CRT glass.
func screenText(th *theme) color.Color {
	if th.retro {
		return th.scopeText
	}
	return th.muted
}

// screenBright returns the colour of prominent text drawn over the wave area:
// main text on the dark panel, the bright trace green on the CRT glass.
func screenBright(th *theme) color.Color {
	if th.retro {
		return th.trace
	}
	return th.text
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
	fillPath(dst, &p, clr, false)
}

// fillPath fills p with clr. vector.FillPath takes its colour through a
// ColorScale, whose zero value is white, so the colour has to be set
// explicitly or the path comes out white whatever is passed in.
func fillPath(dst *ebiten.Image, p *vector.Path, clr color.Color, antialias bool) {
	var cs ebiten.ColorScale
	cs.ScaleWithColor(clr)
	vector.FillPath(dst, p, nil, &vector.DrawPathOptions{ColorScale: cs, AntiAlias: antialias})
}

// roundRectPath builds the outline of a rounded rectangle.
func roundRectPath(x, y, w, h, rad float32) *vector.Path {
	if rad > w/2 {
		rad = w / 2
	}
	if rad > h/2 {
		rad = h / 2
	}
	if rad < 0 {
		rad = 0
	}
	p := &vector.Path{}
	p.MoveTo(x+rad, y)
	p.LineTo(x+w-rad, y)
	p.QuadTo(x+w, y, x+w, y+rad)
	p.LineTo(x+w, y+h-rad)
	p.QuadTo(x+w, y+h, x+w-rad, y+h)
	p.LineTo(x+rad, y+h)
	p.QuadTo(x, y+h, x, y+h-rad)
	p.LineTo(x, y+rad)
	p.QuadTo(x, y, x+rad, y)
	p.Close()
	return p
}

// fillRoundRect fills a rounded rectangle with a solid colour.
func fillRoundRect(dst *ebiten.Image, r image.Rectangle, rad float32, clr color.Color) {
	if r.Dx() < 1 || r.Dy() < 1 {
		return
	}
	p := roundRectPath(float32(r.Min.X), float32(r.Min.Y), float32(r.Dx()), float32(r.Dy()), rad)
	fillPath(dst, p, clr, true)
}
