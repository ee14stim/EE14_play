package main

import (
	"image/color"
	"math"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
)

func TestParseTheme(t *testing.T) {
	tests := []struct {
		in   string
		want themeMode
	}{
		{"dark", themeDark},
		{"retro", themeRetro},
	}
	for _, tc := range tests {
		got, err := parseTheme(tc.in)
		if err != nil {
			t.Errorf("parseTheme(%q) error = %v, want nil", tc.in, err)
		}
		if got != tc.want {
			t.Errorf("parseTheme(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
	for _, bad := range []string{"", "Dark", "RETRO", "dark ", "light"} {
		if got, err := parseTheme(bad); err == nil {
			t.Errorf("parseTheme(%q) = %v, want an error", bad, got)
		}
	}
}

func TestThemeNameRoundTrip(t *testing.T) {
	for _, m := range []themeMode{themeDark, themeRetro} {
		got, err := parseTheme(m.String())
		if err != nil || got != m {
			t.Errorf("parseTheme(%q) = %v, %v, want %v", m.String(), got, err, m)
		}
	}
	// An out-of-range mode falls back to the default name and interface.
	if got := themeMode(99).String(); got != themeNames[defaultTheme] {
		t.Errorf("themeMode(99).String() = %q, want %q", got, themeNames[defaultTheme])
	}
}

func TestThemeLabels(t *testing.T) {
	if got := themeDark.label(); got != "Dark" {
		t.Errorf("themeDark.label() = %q, want %q", got, "Dark")
	}
	if got := themeRetro.label(); got != "Retro" {
		t.Errorf("themeRetro.label() = %q, want %q", got, "Retro")
	}
}

func TestDefaultThemeIsRetro(t *testing.T) {
	// The player starts in the retro interface unless -theme says otherwise,
	// and the -theme flag takes its default from the same constant, so the two
	// can never drift apart.
	if defaultTheme != themeRetro {
		t.Errorf("defaultTheme = %v, want retro", defaultTheme)
	}
	if got := themeNames[defaultTheme]; got != "retro" {
		t.Errorf("themeNames[defaultTheme] = %q, want %q", got, "retro")
	}
	if got, err := parseTheme(themeNames[defaultTheme]); err != nil || got != defaultTheme {
		t.Errorf("parseTheme(%q) = %v, %v, want %v", themeNames[defaultTheme], got, err, defaultTheme)
	}
	if themeFor(defaultTheme) != &paletteRetro {
		t.Errorf("themeFor(defaultTheme) is not the retro palette")
	}

	// V flips from the default to the other interface and straight back.
	g := &Game{theme: defaultTheme}
	g.toggleTheme()
	if g.theme != themeDark {
		t.Errorf("V from the default theme = %v, want dark", g.theme)
	}
	g.toggleTheme()
	if g.theme != defaultTheme {
		t.Errorf("second V = %v, want %v again", g.theme, defaultTheme)
	}
}

func TestThemeForPicksPalette(t *testing.T) {
	if got := themeFor(themeDark); got != &paletteDark {
		t.Errorf("themeFor(themeDark) = %p, want the dark palette", got)
	}
	if got := themeFor(themeRetro); got != &paletteRetro {
		t.Errorf("themeFor(themeRetro) = %p, want the retro palette", got)
	}
	if got := themeFor(themeMode(99)); got != &paletteDark {
		t.Errorf("themeFor(99) = %p, want the dark palette", got)
	}
	g := &Game{theme: themeRetro}
	if g.th() != &paletteRetro {
		t.Errorf("Game.th() with the retro mode did not return the retro palette")
	}
	g.theme = themeDark
	if g.th() != &paletteDark {
		t.Errorf("Game.th() with the dark mode did not return the dark palette")
	}
}

func TestThemePalettesAreComplete(t *testing.T) {
	for _, m := range []themeMode{themeDark, themeRetro} {
		for name, c := range themeFor(m).colors() {
			if c.A == 0 {
				t.Errorf("%s palette: %s has zero alpha", m, name)
			}
			if c.R == 0 && c.G == 0 && c.B == 0 {
				t.Errorf("%s palette: %s is pure black", m, name)
			}
			// Only the phosphor glow is translucent; everything else is solid.
			if name != "traceGlow" && c.A != 0xff {
				t.Errorf("%s palette: %s alpha = %d, want 255", m, name, c.A)
			}
		}
	}
	// The retro interface needs a bezel to inset the trace by; the dark one
	// must not inset it, or the old layout would shift.
	if paletteRetro.crtFrame <= 0 {
		t.Errorf("paletteRetro.crtFrame = %d, want > 0", paletteRetro.crtFrame)
	}
	if paletteDark.crtFrame != 0 || paletteDark.retro {
		t.Errorf("paletteDark crtFrame = %d retro = %v, want 0 and false", paletteDark.crtFrame, paletteDark.retro)
	}
	if !paletteRetro.retro {
		t.Errorf("paletteRetro.retro = false, want true")
	}
}

// luma is the perceived brightness of a colour, 0..255. A retro button label is
// only readable when the ink is far enough from the face it is drawn on.
func luma(c color.RGBA) float64 {
	return 0.299*float64(c.R) + 0.587*float64(c.G) + 0.114*float64(c.B)
}

func TestRetroButtonFace(t *testing.T) {
	th := &paletteRetro

	// A key that is off is white plastic with dark ink, whatever it does.
	for _, kind := range []buttonKind{btnPlayPause, btnPrev, btnNext, btnTopmost, btnFilter, btnBar} {
		f, hi, lo, ink := retroButtonFace(th, kind, false)
		if f != th.btnOff || hi != th.btnOffHi || lo != th.btnOffLo || ink != th.text {
			t.Errorf("retroButtonFace(%v, off) = %v/%v/%v ink %v, want the white key", kind, f, hi, lo, ink)
		}
	}

	// Switched on, a key takes the face of its function. The light faces
	// (yellow) get dark ink, the darker ones (green, red, blue) the light label.
	lit := []struct {
		kind              buttonKind
		face, hi, lo, ink color.RGBA
	}{
		{btnPlayPause, th.btnPlay, th.btnPlayHi, th.btnPlayLo, th.btnLabel},
		{btnFilter, th.btnFilter, th.btnFilterHi, th.btnFilterLo, th.btnLabel},
		{btnTopmost, th.btnYellow, th.btnYellowHi, th.btnYellowLo, th.text},
		{btnBar, th.btnBlue, th.btnBlueHi, th.btnBlueLo, th.btnLabel},
		{btnPrev, th.btnYellow, th.btnYellowHi, th.btnYellowLo, th.text},
		{btnNext, th.btnYellow, th.btnYellowHi, th.btnYellowLo, th.text},
	}
	for _, tc := range lit {
		f, hi, lo, ink := retroButtonFace(th, tc.kind, true)
		if f != tc.face || hi != tc.hi || lo != tc.lo || ink != tc.ink {
			t.Errorf("retroButtonFace(%v, on) = %v/%v/%v ink %v, want %v/%v/%v ink %v",
				tc.kind, f, hi, lo, ink, tc.face, tc.hi, tc.lo, tc.ink)
		}
	}

	// Every face is its own colour, so the lit keys can be told apart at a
	// glance and from the white ones, and every label reads on its face.
	faces := map[string]color.RGBA{
		"off/white": th.btnOff,
		"play":      th.btnPlay,
		"filter":    th.btnFilter,
		"yellow":    th.btnYellow,
		"bar/blue":  th.btnBlue,
	}
	seen := map[color.RGBA]string{}
	for name, c := range faces {
		if other, dup := seen[c]; dup {
			t.Errorf("retro button faces %q and %q are the same colour %v", name, other, c)
		}
		seen[c] = name
	}
	for name, c := range faces {
		ink := th.btnLabel
		if name == "off/white" || name == "yellow" {
			ink = th.text
		}
		if d := math.Abs(luma(c) - luma(ink)); d < 90 {
			t.Errorf("%s key: face and ink differ by %.0f in brightness, want at least 90", name, d)
		}
	}
}

func TestRetroButtonLit(t *testing.T) {
	// The defaults: the band filter starts on, so FILTER is lit and the rest
	// are white.
	g := &Game{audio: &audioPlayer{filterEnabled: true}}
	for _, kind := range []buttonKind{btnPlayPause, btnPrev, btnNext, btnTopmost, btnBar} {
		if g.retroButtonLit(kind) {
			t.Errorf("retroButtonLit(%v) = true on an idle player, want false", kind)
		}
	}
	if !g.retroButtonLit(btnFilter) {
		t.Errorf("retroButtonLit(filter) = false with the filter on, want true")
	}

	// Playing, pinned, frameless: all three switches are lit.
	g.audio.playing = true
	g.topmost = true
	g.barHidden = true
	for _, kind := range []buttonKind{btnPlayPause, btnTopmost, btnBar} {
		if !g.retroButtonLit(kind) {
			t.Errorf("retroButtonLit(%v) = false with the switch on, want true", kind)
		}
	}

	// Pausing turns PLAY white again.
	g.audio.playing = false
	if g.retroButtonLit(btnPlayPause) {
		t.Errorf("retroButtonLit(play) = true while paused, want false")
	}

	// FILTER is red while its menu is open even with the filter bypassed, and
	// white again once the menu closes.
	g.audio.filterEnabled = false
	g.filterMenuOpen = true
	if !g.retroButtonLit(btnFilter) {
		t.Errorf("retroButtonLit(filter) = false with the menu open, want true")
	}
	g.filterMenuOpen = false
	if g.retroButtonLit(btnFilter) {
		t.Errorf("retroButtonLit(filter) = true with the filter off and the menu closed, want false")
	}

	// A momentary key is lit only while its flash lasts, and only that key.
	g.btnFlash = btnPrev
	g.btnFlashUntil = time.Now().Add(time.Second)
	if !g.retroButtonLit(btnPrev) {
		t.Errorf("retroButtonLit(prev) = false during the flash, want true")
	}
	if g.retroButtonLit(btnNext) {
		t.Errorf("retroButtonLit(next) = true while prev flashes, want false")
	}
	g.btnFlashUntil = time.Now().Add(-time.Second)
	if g.retroButtonLit(btnPrev) {
		t.Errorf("retroButtonLit(prev) = true after the flash, want false")
	}

	// A Game without an audio player lights nothing instead of panicking.
	var bare Game
	for _, kind := range []buttonKind{btnPlayPause, btnPrev, btnNext, btnTopmost, btnFilter, btnBar} {
		if bare.retroButtonLit(kind) {
			t.Errorf("retroButtonLit(%v) = true on a bare Game, want false", kind)
		}
	}
}

func TestWaveScreenRect(t *testing.T) {
	// The dark theme draws the trace in the whole panel.
	dark := &Game{theme: themeDark}
	r := dark.waveRect(winW, winH)
	if got := dark.waveScreenRect(winW, winH); got != r {
		t.Errorf("dark waveScreenRect = %v, want waveRect %v", got, r)
	}

	// The retro theme insets it by the bezel thickness on every side.
	retro := &Game{theme: themeRetro}
	f := paletteRetro.crtFrame
	if got, want := retro.waveScreenRect(winW, winH), r.Inset(f); got != want {
		t.Errorf("retro waveScreenRect = %v, want %v", got, want)
	}
	if got := retro.waveScreenRect(winW, winH); got.Dx() != r.Dx()-2*f || got.Dy() != r.Dy()-2*f {
		t.Errorf("retro waveScreenRect size = %dx%d, want %dx%d", got.Dx(), got.Dy(), r.Dx()-2*f, r.Dy()-2*f)
	}

	// A window so small the bezel would eat the glass gives the empty
	// rectangle instead of a negative one.
	if got := retro.waveScreenRect(sidePad*2+1, topBarH+14+f); !got.Empty() {
		t.Errorf("waveScreenRect on a tiny window = %v, want empty", got)
	}
	if got := retro.waveScreenRect(0, 0); !got.Empty() {
		t.Errorf("waveScreenRect(0, 0) = %v, want empty", got)
	}
	// A window narrower than the panel padding has no panel at all: the dark
	// theme must give the empty rectangle there, never a negative one.
	if got := dark.waveScreenRect(sidePad*2, winH); !got.Empty() {
		t.Errorf("dark waveScreenRect of a too-narrow window = %v, want empty", got)
	}
}

func TestTimeAtXFollowsBezel(t *testing.T) {
	const dur = 100 * time.Second
	retro := &Game{theme: themeRetro, track: &Track{Duration: dur}}
	r := retro.waveScreenRect(winW, winH)

	if got := retro.timeAtX(r.Min.X, winW, winH); got != 0 {
		t.Errorf("timeAtX at the glass' left edge = %v, want 0", got)
	}
	if got := retro.timeAtX(r.Max.X, winW, winH); got != dur {
		t.Errorf("timeAtX at the glass' right edge = %v, want %v", got, dur)
	}
	// The bezel counts as the start of the track, never as a position outside
	// it, so grabbing just beside the glass does not jump the playhead.
	if got := retro.timeAtX(r.Min.X-5, winW, winH); got != 0 {
		t.Errorf("timeAtX on the bezel = %v, want 0", got)
	}
	// The middle of the glass is the middle of the track.
	if got := retro.timeAtX((r.Min.X+r.Max.X)/2, winW, winH); got < dur/2-time.Second || got > dur/2+time.Second {
		t.Errorf("timeAtX at the centre of the glass = %v, want about %v", got, dur/2)
	}

	// The dark theme maps over the whole panel, so the same x reads slightly
	// later there: the bezel is not part of its track.
	dark := &Game{theme: themeDark, track: &Track{Duration: dur}}
	if got := dark.timeAtX(r.Min.X, winW, winH); got <= 0 {
		t.Errorf("dark timeAtX inside the panel = %v, want > 0", got)
	}
}

func TestWaveCacheValidKeyedOnTheme(t *testing.T) {
	g := &Game{waveImg: new(ebiten.Image), waveW: 100, waveH: 40, waveTheme: themeDark}
	if !g.waveCacheValid(100, 40) {
		t.Errorf("cache should be valid for the same size and theme")
	}
	if g.waveCacheValid(101, 40) || g.waveCacheValid(100, 41) {
		t.Errorf("cache should be invalid for a new size")
	}

	// Switching the interface must rebuild the image: the retro glass carries
	// the graticule and the phosphor colours.
	g.theme = themeRetro
	if g.waveCacheValid(100, 40) {
		t.Errorf("cache stayed valid after the theme changed")
	}
	g.theme = themeDark
	if !g.waveCacheValid(100, 40) {
		t.Errorf("cache should be valid again once the theme switched back")
	}

	if (&Game{}).waveCacheValid(100, 40) {
		t.Errorf("cache should be invalid before the first image is built")
	}
}

func TestToggleTheme(t *testing.T) {
	g := &Game{theme: themeDark}
	g.toggleTheme()
	if g.theme != themeRetro {
		t.Errorf("after one toggle theme = %v, want retro", g.theme)
	}
	if g.toast != "Interface: Retro" {
		t.Errorf("toast = %q, want %q", g.toast, "Interface: Retro")
	}
	if !g.toastUntil.After(time.Now()) {
		t.Errorf("toastUntil = %v, want a time in the future", g.toastUntil)
	}
	g.toggleTheme()
	if g.theme != themeDark {
		t.Errorf("after two toggles theme = %v, want dark", g.theme)
	}
	if g.toast != "Interface: Dark" {
		t.Errorf("toast = %q, want %q", g.toast, "Interface: Dark")
	}

	// The first toggle from an unset Game lands on the retro interface, which
	// is what a fresh Game (themeMode zero is themeDark) must do.
	if got := (&Game{}).theme; got != themeDark {
		t.Errorf("zero Game theme = %v, want dark", got)
	}
}

func TestLaneSpan(t *testing.T) {
	const mid, scale = float32(50), float32(0.001)

	// Silence still draws a one-pixel line on the centre line.
	top, bottom := laneSpan(mid, scale, 0, 0)
	if bottom-top != 1 {
		t.Errorf("silence laneSpan height = %v, want 1", bottom-top)
	}

	// Peaks of +/-10000 rise and fall 10px from the centre line.
	top, bottom = laneSpan(mid, scale, -10000, 10000)
	if math.Abs(float64(top-40)) > 0.01 || math.Abs(float64(bottom-60)) > 0.01 {
		t.Errorf("laneSpan = (%v, %v), want (40, 60)", top, bottom)
	}
}
