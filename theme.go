package main

import (
	"fmt"
	"image/color"
)

// themeMode selects which interface the player draws. The mode can be switched
// while running (V) or at launch (-theme), so both interfaces live in the same
// binary and no rebuild is needed to compare them.
type themeMode int

const (
	// themeDark is the original dark interface.
	themeDark themeMode = iota
	// themeRetro is the bench-oscilloscope interface: olive metal case, a
	// brass-framed green CRT for the waveform and chunky beveled buttons.
	themeRetro
)

// themeNames are the -theme flag values, indexed by themeMode.
var themeNames = [...]string{"dark", "retro"}

// defaultTheme is the interface the player starts with when -theme is omitted:
// the retro bench-oscilloscope one. The dark interface stays one key away (V)
// and one flag away (-theme dark).
const defaultTheme = themeRetro

// parseTheme turns a -theme flag value into a themeMode.
func parseTheme(s string) (themeMode, error) {
	for i, name := range themeNames {
		if s == name {
			return themeMode(i), nil
		}
	}
	return themeDark, fmt.Errorf("unknown theme %q (want %q or %q)", s, themeNames[themeDark], themeNames[themeRetro])
}

// String returns the -theme name of the mode.
func (m themeMode) String() string {
	if m < 0 || int(m) >= len(themeNames) {
		return themeNames[defaultTheme]
	}
	return themeNames[m]
}

// label returns the capitalised interface name shown in the toggle toast.
func (m themeMode) label() string {
	if m == themeRetro {
		return "Retro"
	}
	return "Dark"
}

// theme collects every colour the interface is painted with. Keeping the
// palette in a value instead of package variables is what makes the interface
// switchable: each theme is one constant and Draw reads the active one.
type theme struct {
	retro bool // selects the oscilloscope drawing path

	// Shared colours.
	bg       color.RGBA // window background / metal case
	panel    color.RGBA // waveform panel
	border   color.RGBA // panel edge, slider track
	btn      color.RGBA // idle button in the dark theme
	btnHover color.RGBA // hovered button in the dark theme
	accent   color.RGBA // playhead, active buttons, progress
	text     color.RGBA // main text
	muted    color.RGBA // secondary text
	icon     color.RGBA // button icons
	iconDark color.RGBA // text on accent
	error    color.RGBA

	// Waveform panel (dark theme) / trace colours (retro theme).
	wavePeak color.RGBA // envelope band
	waveRMS  color.RGBA // RMS body
	waveZero color.RGBA // zero line

	// Oscilloscope glass (retro only).
	screen    color.RGBA // CRT glass
	grid      color.RGBA // graticule lines
	gridMain  color.RGBA // centre axes and ticks
	trace     color.RGBA // bright phosphor body
	traceDim  color.RGBA // envelope behind the trace
	traceGlow color.RGBA // translucent halo around the trace
	scopeText color.RGBA // LEFT / RIGHT captions

	// Brass bezel around the wave area (retro only).
	bezel    color.RGBA
	bezelHi  color.RGBA
	bezelLo  color.RGBA
	crtFrame int // bezel thickness in pixels; 0 in the dark theme

	// Metal case (retro only): banding, header strip, screws, LED readout.
	band    color.RGBA
	barBg   color.RGBA
	screw   color.RGBA
	ledBg   color.RGBA
	ledText color.RGBA

	// Beveled button faces (retro only): face, highlight and shadow. A key
	// that is off is white plastic; a key that is switched on takes the
	// colour of its function (PLAY green, FILTER red, ON TOP yellow, BAR
	// blue), so the white keys mirror the state of the player at a glance.
	btnOff, btnOffHi, btnOffLo          color.RGBA
	btnPlay, btnPlayHi, btnPlayLo       color.RGBA
	btnFilter, btnFilterHi, btnFilterLo color.RGBA
	btnYellow, btnYellowHi, btnYellowLo color.RGBA
	btnBlue, btnBlueHi, btnBlueLo       color.RGBA
	btnRim, btnRimHi                    color.RGBA
	btnLabel                            color.RGBA // label ink on the coloured keys
}

// paletteDark is the original dark palette, unchanged.
var paletteDark = theme{
	bg:       color.RGBA{0x16, 0x18, 0x1c, 0xff},
	panel:    color.RGBA{0x1e, 0x21, 0x27, 0xff},
	border:   color.RGBA{0x30, 0x35, 0x3d, 0xff},
	btn:      color.RGBA{0x26, 0x2a, 0x32, 0xff},
	btnHover: color.RGBA{0x35, 0x3b, 0x46, 0xff},
	accent:   color.RGBA{0xff, 0x7a, 0x2f, 0xff},
	text:     color.RGBA{0xe8, 0xeb, 0xef, 0xff},
	muted:    color.RGBA{0x8d, 0x96, 0xa3, 0xff},
	icon:     color.RGBA{0xd6, 0xdb, 0xe2, 0xff},
	iconDark: color.RGBA{0x1b, 0x14, 0x0c, 0xff},
	error:    color.RGBA{0xff, 0x6b, 0x6b, 0xff},

	wavePeak: color.RGBA{0x5c, 0x66, 0x73, 0xff},
	waveRMS:  color.RGBA{0x9a, 0xa6, 0xb5, 0xff},
	waveZero: color.RGBA{0x2b, 0x30, 0x38, 0xff},
}

// paletteRetro samples the bench-oscilloscope panel: an olive painted-metal
// case, a brass bezel around a dark green CRT, green phosphor trace and chunky
// keys that are white while off and lit green, red, yellow or blue while the
// switch they carry is on. Fields the retro path does not read stay zero,
// which is why colors() leaves them out.
var paletteRetro = theme{
	retro:    true,
	crtFrame: 10,

	bg:       color.RGBA{0x8f, 0x92, 0x85, 0xff},
	panel:    color.RGBA{0x86, 0x89, 0x7c, 0xff},
	border:   color.RGBA{0x5b, 0x5e, 0x53, 0xff},
	btn:      color.RGBA{0x6f, 0x75, 0x68, 0xff},
	btnHover: color.RGBA{0x7f, 0x85, 0x76, 0xff},
	accent:   color.RGBA{0xff, 0xc0, 0x4a, 0xff}, // amber cursor
	text:     color.RGBA{0x22, 0x24, 0x1c, 0xff}, // dark ink on the metal
	muted:    color.RGBA{0x45, 0x48, 0x3d, 0xff},
	icon:     color.RGBA{0xee, 0xf3, 0xe2, 0xff},
	iconDark: color.RGBA{0x17, 0x1a, 0x12, 0xff},
	error:    color.RGBA{0xff, 0x7b, 0x6b, 0xff},

	wavePeak: color.RGBA{0x1f, 0x7a, 0x45, 0xff},
	waveRMS:  color.RGBA{0x4d, 0xff, 0x86, 0xff},
	waveZero: color.RGBA{0x12, 0x3f, 0x26, 0xff},

	screen:    color.RGBA{0x06, 0x21, 0x0f, 0xff},
	grid:      color.RGBA{0x11, 0x36, 0x20, 0xff},
	gridMain:  color.RGBA{0x1b, 0x5c, 0x37, 0xff},
	trace:     color.RGBA{0x4d, 0xff, 0x86, 0xff},
	traceDim:  color.RGBA{0x1f, 0x7a, 0x45, 0xff},
	traceGlow: color.RGBA{0x4d, 0xff, 0x86, 0x3c},
	scopeText: color.RGBA{0x3c, 0xb8, 0x6c, 0xff},

	bezel:   color.RGBA{0xb3, 0x9a, 0x5f, 0xff},
	bezelHi: color.RGBA{0xd8, 0xc6, 0x90, 0xff},
	bezelLo: color.RGBA{0x6b, 0x5c, 0x36, 0xff},

	band:    color.RGBA{0x89, 0x8c, 0x7f, 0xff},
	barBg:   color.RGBA{0x7d, 0x80, 0x73, 0xff},
	screw:   color.RGBA{0x50, 0x53, 0x49, 0xff},
	ledBg:   color.RGBA{0x08, 0x1e, 0x11, 0xff},
	ledText: color.RGBA{0x6b, 0xff, 0x9c, 0xff},

	btnOff: color.RGBA{0xe7, 0xe9, 0xdc, 0xff}, btnOffHi: color.RGBA{0xfb, 0xfd, 0xf2, 0xff}, btnOffLo: color.RGBA{0xab, 0xae, 0x9d, 0xff},
	btnPlay: color.RGBA{0x2f, 0x7d, 0x3f, 0xff}, btnPlayHi: color.RGBA{0x4b, 0xa8, 0x5e, 0xff}, btnPlayLo: color.RGBA{0x1c, 0x4f, 0x27, 0xff},
	btnFilter: color.RGBA{0xb0, 0x44, 0x2a, 0xff}, btnFilterHi: color.RGBA{0xd0, 0x60, 0x3b, 0xff}, btnFilterLo: color.RGBA{0x76, 0x28, 0x17, 0xff},
	btnYellow: color.RGBA{0xd9, 0xa6, 0x2b, 0xff}, btnYellowHi: color.RGBA{0xf0, 0xc4, 0x4e, 0xff}, btnYellowLo: color.RGBA{0x93, 0x6d, 0x15, 0xff},
	btnBlue: color.RGBA{0x2c, 0x6d, 0x86, 0xff}, btnBlueHi: color.RGBA{0x44, 0x8e, 0xa8, 0xff}, btnBlueLo: color.RGBA{0x1a, 0x44, 0x55, 0xff},
	btnRim: color.RGBA{0x39, 0x3b, 0x32, 0xff}, btnRimHi: color.RGBA{0x8d, 0x90, 0x82, 0xff}, btnLabel: color.RGBA{0xf3, 0xf6, 0xea, 0xff},
}

// themeFor returns the palette of a mode. Unknown modes fall back to the dark
// interface so a bad value can never leave the player unpainted.
func themeFor(m themeMode) *theme {
	if m == themeRetro {
		return &paletteRetro
	}
	return &paletteDark
}

// th returns the palette currently selected on the player.
func (g *Game) th() *theme {
	return themeFor(g.theme)
}

// retroButtonFace returns the face, highlight, shadow and label ink of a button
// in the retro interface. A key that is off is white plastic and a key that is
// switched on is lit in the colour of its function: PLAY green, FILTER red,
// ON TOP yellow, BAR blue. The momentary keys (PREV, NEXT) light up yellow
// while pressed. The white and the yellow faces are light, so their label is
// dark ink; the darker faces carry the light label.
func retroButtonFace(th *theme, kind buttonKind, on bool) (face, hi, lo, ink color.RGBA) {
	if !on {
		return th.btnOff, th.btnOffHi, th.btnOffLo, th.text
	}
	switch kind {
	case btnPlayPause:
		return th.btnPlay, th.btnPlayHi, th.btnPlayLo, th.btnLabel
	case btnFilter:
		return th.btnFilter, th.btnFilterHi, th.btnFilterLo, th.btnLabel
	case btnBar:
		return th.btnBlue, th.btnBlueHi, th.btnBlueLo, th.btnLabel
	default: // ON TOP, and the momentary PREV and NEXT keys
		return th.btnYellow, th.btnYellowHi, th.btnYellowLo, th.text
	}
}

// colors returns the named colours a palette is painted with, so tests can
// check that neither interface is left with a hole in its palette.
func (th *theme) colors() map[string]color.RGBA {
	m := map[string]color.RGBA{
		"bg":       th.bg,
		"panel":    th.panel,
		"border":   th.border,
		"btn":      th.btn,
		"btnHover": th.btnHover,
		"accent":   th.accent,
		"text":     th.text,
		"muted":    th.muted,
		"icon":     th.icon,
		"iconDark": th.iconDark,
		"error":    th.error,
		"wavePeak": th.wavePeak,
		"waveRMS":  th.waveRMS,
		"waveZero": th.waveZero,
	}
	if !th.retro {
		return m
	}
	retro := map[string]color.RGBA{
		"screen":      th.screen,
		"grid":        th.grid,
		"gridMain":    th.gridMain,
		"trace":       th.trace,
		"traceDim":    th.traceDim,
		"traceGlow":   th.traceGlow,
		"scopeText":   th.scopeText,
		"bezel":       th.bezel,
		"bezelHi":     th.bezelHi,
		"bezelLo":     th.bezelLo,
		"band":        th.band,
		"barBg":       th.barBg,
		"screw":       th.screw,
		"ledBg":       th.ledBg,
		"ledText":     th.ledText,
		"btnOff":      th.btnOff,
		"btnOffHi":    th.btnOffHi,
		"btnOffLo":    th.btnOffLo,
		"btnPlay":     th.btnPlay,
		"btnPlayHi":   th.btnPlayHi,
		"btnPlayLo":   th.btnPlayLo,
		"btnFilter":   th.btnFilter,
		"btnFilterHi": th.btnFilterHi,
		"btnFilterLo": th.btnFilterLo,
		"btnYellow":   th.btnYellow,
		"btnYellowHi": th.btnYellowHi,
		"btnYellowLo": th.btnYellowLo,
		"btnBlue":     th.btnBlue,
		"btnBlueHi":   th.btnBlueHi,
		"btnBlueLo":   th.btnBlueLo,
		"btnRim":      th.btnRim,
		"btnRimHi":    th.btnRimHi,
		"btnLabel":    th.btnLabel,
	}
	for k, v := range retro {
		m[k] = v
	}
	return m
}
