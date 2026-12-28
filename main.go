package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/png"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/gomonobold"
	"golang.org/x/image/font/gofont/goregular"
)

// Window and layout metrics (in logical pixels).
const (
	winW    = 920
	winH    = 170
	topBarH = 36
	sidePad = 8

	btnY = 5
	btnH = 26

	// Toolbar button geometry: x and width, left to right.
	btnPlayX   = 8
	btnPlayW   = 38
	btnPrevX   = 50
	btnPrevW   = 28
	btnNextX   = 82
	btnNextW   = 28
	btnTopX    = 114
	btnTopW    = 68
	btnFilterX = 186
	btnFilterW = 58
	btnBarX    = 248
	btnBarW    = 56

	seekStep = 5 * time.Second
)

// loadResult is sent by the background decoder.
type loadResult struct {
	gen     int
	track   *Track
	err     error
	preload bool
	isPrev  bool
}

// loadProgress carries the loading fraction from the background decoder to
// Draw: the decoder goroutine stores it, the main loop reads it.
type loadProgress struct {
	frac atomic.Uint64 // math.Float64bits of the fraction in [0, 1]
	last time.Time     // decoder goroutine only: throttles updates
}

// report records the load fraction f, clamped to [0, 1]. Updates below 1 are
// throttled so the decoder is not slowed down by per-chunk writes.
func (p *loadProgress) report(f float64) {
	if f < 0 {
		f = 0
	} else if f > 1 {
		f = 1
	}
	now := time.Now()
	if f < 1 && now.Sub(p.last) < 50*time.Millisecond {
		return
	}
	p.last = now
	p.frac.Store(math.Float64bits(f))
}

// get returns the last reported load fraction.
func (p *loadProgress) get() float64 {
	return math.Float64frombits(p.frac.Load())
}

// Game holds the whole player state. All fields are only touched from the
// Ebiten main loop.
type Game struct {
	dir   string
	files []string
	index int

	audio *audioPlayer
	track *Track

	// Background decoding.
	gen        int
	preloadSeq int
	results    chan loadResult
	loading    bool
	wantPlay   bool
	loadErr    error
	cancel     context.CancelFunc // stops the decode in flight, if any
	progress   *loadProgress      // load fraction of the decode in flight

	// Pre-loaded adjacent tracks for instant switching.
	// prevTrack/nextTrack hold the decoded Track for index-1 and index+1.
	prevTrack *Track
	nextTrack *Track
	// prevGen/nextGen track which generation the pre-loads belong to.
	prevGen int
	nextGen int
	// prevCancel/nextCancel allow cancelling in-flight pre-loads.
	prevCancel context.CancelFunc
	nextCancel context.CancelFunc

	// Cached waveform image, redrawn when the track, the panel size or the
	// interface changes. waveTheme records the interface it was drawn for.
	waveImg   *ebiten.Image
	waveTrack *Track
	waveW     int
	waveH     int
	waveTheme themeMode

	// Interface: which look is drawn (see theme.go). V switches it.
	theme themeMode

	// btnFlash lights the key that was last clicked for a moment, so a
	// momentary key (PREV, NEXT) answers the click even though it carries no
	// state that could keep it lit. Only the retro interface shows it.
	btnFlash      buttonKind
	btnFlashUntil time.Time

	// Development aid (-shot): shotPath is the PNG to write, shotFrames counts
	// the frames drawn so far and shotTaken stops the game once it is written.
	shotPath   string
	shotFrames int
	shotTaken  bool

	topmost   bool
	scrubbing bool
	// barHidden hides the native window bar (the one with the min, max and
	// close buttons); winDrag moves the window while its header is dragged.
	barHidden bool
	dragging  bool
	winDrag   windowDrag
	// Filter menu: filterMenuOpen shows the dropdown; filterDrag is 0 when no
	// slider is grabbed, or row+1 (1 = lower/high-pass, 2 = upper/low-pass)
	// while dragging.
	filterMenuOpen bool
	filterDrag     int
	// startTop applies the -top flag on the first frame, once the window exists.
	startTop bool

	// Transient confirmation text (G key), shown until toastUntil.
	toast      string
	toastUntil time.Time

	faceSmall  *text.GoTextFace
	faceNormal *text.GoTextFace
	faceTag    *text.GoTextFace
	// Retro interface: the mono faces for the scope captions, the LED readout
	// and the beveled button labels.
	faceMono     *text.GoTextFace
	faceMonoBold *text.GoTextFace
}

// buttonKind identifies a toolbar button.
type buttonKind int

const (
	btnPlayPause buttonKind = iota
	btnPrev
	btnNext
	btnTopmost
	btnFilter
	btnBar
)

// uiButton is a toolbar button placed in the top bar.
type uiButton struct {
	kind buttonKind
	rect image.Rectangle
}

func main() {
	dir := flag.String("dir", ".", "folder with .wav / .mp3 files to play (only files directly inside it)")
	top := flag.Bool("top", false, "start with the window always on top")
	themeFlag := flag.String("theme", themeNames[defaultTheme], "interface to start with: dark or retro (V switches it while running)")
	shot := flag.String("shot", "", "write one rendered frame to this PNG file and exit (development aid, needs a display)")
	flag.Usage = func() {
		out := flag.CommandLine.Output()
		fmt.Fprintf(out, "Usage: %s [flags] [folder-or-audio-file]\n\n", filepath.Base(os.Args[0]))
		fmt.Fprintln(out, "A folder or .wav/.mp3 file dropped onto the exe is passed as the positional")
		fmt.Fprintln(out, "argument; a file opens its folder with that track selected. A folder or audio")
		fmt.Fprintln(out, "file dropped onto the window switches the player the same way.")
		fmt.Fprintln(out, "")
		fmt.Fprintln(out, "Keys: Space play/pause · Left/Right seek 5s · P/N previous/next track ·")
		fmt.Fprintln(out, "Home restart · +/- volume · mouse wheel volume · T always on top · B window bar ·")
		fmt.Fprintln(out, "V switch interface between dark and retro ·")
		fmt.Fprintln(out, "F band filter menu (lower 500 Hz .. upper 20 kHz) · Shift+F filter on/off ·")
		fmt.Fprintln(out, "G save position and file name to \"good feelings.txt\" ·")
		fmt.Fprintln(out, "1-5 rate track (moves to 5_1-stars / 4_2-stars / 3_3-stars / 2_4-stars / 1_5-stars) ·")
		fmt.Fprintln(out, "Esc close the filter menu, or stop and rewind to 0:00 · Ctrl+Q quit (or close the window)")
		fmt.Fprintln(out, "")
		flag.PrintDefaults()
	}
	flag.Parse()

	// The interface is chosen here so a bad -theme stops the player with a
	// message instead of drawing something unexpected.
	mode, err := parseTheme(*themeFlag)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ee14play:", err)
		os.Exit(1)
	}

	// A folder or file dragged onto ee14play.exe arrives as the first positional
	// argument; when present it takes precedence over -dir.
	absDir, wantFile, err := resolveTarget(*dir)
	if flag.NArg() > 0 {
		absDir, wantFile, err = resolveArgs(flag.Args())
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "ee14play:", err)
		os.Exit(1)
	}

	ebiten.SetWindowSize(winW, winH)
	ebiten.SetWindowSizeLimits(520, 130, -1, -1)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	ebiten.SetWindowTitle("EE14Play")

	// The icon is embedded, so a decode error means the build is broken; keep
	// playing with the default icon instead of refusing to start.
	if err := setWindowIcon(); err != nil {
		fmt.Fprintln(os.Stderr, "ee14play:", err)
	}

	// newGame selects the first track, which also sets the window title to
	// "EE14Play - <file>", so it must come after the plain title above.
	g, err := newGame(absDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "ee14play:", err)
		os.Exit(1)
	}
	g.startTop = *top
	g.theme = mode
	g.shotPath = *shot
	if wantFile != "" {
		// The dropped item was a file: select it in its folder.
		if err := g.openPath(wantFile); err != nil {
			fmt.Fprintln(os.Stderr, "ee14play:", err)
			os.Exit(1)
		}
	}

	if err := ebiten.RunGame(g); err != nil && !errors.Is(err, ebiten.Termination) {
		fmt.Fprintln(os.Stderr, "ee14play:", err)
		os.Exit(1)
	}
}

// resolveTarget turns a folder-or-file argument (from -dir or from dropping it
// onto ee14play.exe) into an absolute folder to scan and, when the argument is a
// file, the absolute path of the file to select.
func resolveTarget(target string) (dir, file string, err error) {
	abs, err := filepath.Abs(target)
	if err != nil {
		abs = target
	}
	st, err := os.Stat(abs)
	if err != nil {
		return "", "", fmt.Errorf("%q is not a folder or audio file: %w", target, err)
	}
	if st.IsDir() {
		return abs, "", nil
	}
	return filepath.Dir(abs), abs, nil
}

// resolveArgs resolves the positional arguments left after flag parsing. A
// folder or audio file dropped onto ee14play.exe arrives as one path; launchers
// that do not quote paths with spaces split it into several arguments, so a
// failed first attempt is retried with the arguments joined back together.
func resolveArgs(args []string) (dir, file string, err error) {
	dir, file, err = resolveTarget(args[0])
	if err != nil && len(args) > 1 {
		if d, f, e := resolveTarget(strings.Join(args, " ")); e == nil {
			return d, f, nil
		}
	}
	return dir, file, err
}

func newGame(dir string) (*Game, error) {
	src, err := text.NewGoTextFaceSource(bytes.NewReader(goregular.TTF))
	if err != nil {
		return nil, fmt.Errorf("load font: %w", err)
	}
	// The retro interface draws its captions, its LED readout and its button
	// labels in Go Mono; the sources come from the same golang.org/x/image
	// module as the proportional face, so no new dependency is added.
	monoSrc, err := text.NewGoTextFaceSource(bytes.NewReader(gomono.TTF))
	if err != nil {
		return nil, fmt.Errorf("load mono font: %w", err)
	}
	monoBoldSrc, err := text.NewGoTextFaceSource(bytes.NewReader(gomonobold.TTF))
	if err != nil {
		return nil, fmt.Errorf("load mono bold font: %w", err)
	}
	audio, err := newAudioPlayer()
	if err != nil {
		return nil, fmt.Errorf("open audio device: %w", err)
	}

	files, err := scanFolder(dir)
	if err != nil {
		return nil, err
	}

	g := &Game{
		dir:        dir,
		files:      files,
		audio:      audio,
		results:    make(chan loadResult, 4),
		faceSmall:  &text.GoTextFace{Source: src, Size: 11},
		faceNormal: &text.GoTextFace{Source: src, Size: 13},
		faceTag:    &text.GoTextFace{Source: src, Size: 10},
		// Mono 9 fits "FILTER OFF" into the 58px FILTER button; mono 11 suits
		// the scope captions and the LED time readout.
		faceMono:     &text.GoTextFace{Source: monoSrc, Size: 11},
		faceMonoBold: &text.GoTextFace{Source: monoBoldSrc, Size: 9},
		theme:        defaultTheme,
	}
	if len(files) > 0 {
		g.selectIndex(0, false)
	}
	return g, nil
}

// openPath switches the player to the folder named by target, or to the folder
// of the audio file and selects that file inside it. The folder-or-file
// command-line argument and items dropped onto the window both end up here.
func (g *Game) openPath(target string) error {
	dir, file, err := resolveTarget(target)
	if err != nil {
		return err
	}
	if !strings.EqualFold(dir, g.dir) {
		files, err := scanFolder(dir)
		if err != nil {
			return err
		}
		g.dir = dir
		g.files = files
		g.index = 0
		g.gen++ // ignore any decode still running for the old folder
		if g.cancel != nil {
			g.cancel()
			g.cancel = nil
		}
		// Cancel any in-flight pre-loads
		if g.prevCancel != nil {
			g.prevCancel()
			g.prevCancel = nil
		}
		if g.nextCancel != nil {
			g.nextCancel()
			g.nextCancel = nil
		}
		g.prevTrack = nil
		g.nextTrack = nil
		g.prevGen = 0
		g.nextGen = 0
		g.loading = false
		g.progress = nil
		g.track = nil
		g.loadErr = nil
		g.audio.load(nil)
		ebiten.SetWindowTitle("EE14Play")
	}
	if len(g.files) == 0 {
		return nil
	}
	idx := g.index
	if idx >= len(g.files) {
		idx = 0
	}
	if file != "" {
		idx = 0
		for i, f := range g.files {
			if strings.EqualFold(f, file) {
				idx = i
				break
			}
		}
	}
	// Same folder and same track already selected: keep decoding or playing it.
	if idx == g.index && (g.loading || g.track != nil) {
		return nil
	}
	g.selectIndex(idx, false)
	return nil
}

// goodFeelingsName is the file the G key appends to.
const goodFeelingsName = "good feelings.txt"

// goodFeelingLine formats one saved position: "0:42.3<TAB>03 - beats.wav".
func goodFeelingLine(pos time.Duration, name string) string {
	return formatTime(pos) + "\t" + name + "\n"
}

// appendLine appends one line to path, creating the file when needed.
func appendLine(path, line string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(line); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// saveGoodFeeling appends the current track's position and file name to
// "good feelings.txt" next to the track and shows a short confirmation. A
// folder that cannot be written to (e.g. a read-only share) falls back to the
// user's home folder.
func (g *Game) saveGoodFeeling() {
	if g.track == nil {
		return
	}
	pos := g.audio.pos()
	line := goodFeelingLine(pos, g.track.Name)
	path := filepath.Join(filepath.Dir(g.track.Path), goodFeelingsName)
	err := appendLine(path, line)
	if err != nil {
		if home, herr := os.UserHomeDir(); herr == nil {
			if alt := filepath.Join(home, goodFeelingsName); !strings.EqualFold(alt, path) {
				if aerr := appendLine(alt, line); aerr == nil {
					path, err = alt, nil
				}
			}
		}
	}
	if err != nil {
		g.toast = "Cannot save good feeling: " + err.Error()
	} else {
		g.toast = "Saved " + formatTime(pos) + " to " + path
	}
	g.toastUntil = time.Now().Add(2500 * time.Millisecond)
}

// rateTrack moves the current track to a rating folder (1_5-stars, 2_4-stars, etc.)
// based on the rating 1-5. The folders are created in the same directory as the music files.
func (g *Game) rateTrack(rating int) {
	if g.track == nil || rating < 1 || rating > 5 {
		return
	}

	// Folder names for each rating: 1=5-stars, 2=4-stars, 3=3-stars, 4=2-stars, 5=1-star
	ratingFolders := []string{
		"",          // index 0 unused
		"5_1-stars", // 1 star -> 1-star folder
		"4_2-stars", // 2 stars -> 2-stars folder
		"3_3-stars", // 3 stars -> 3-stars folder
		"2_4-stars", // 4 stars -> 4-stars folder
		"1_5-stars", // 5 stars -> 5-stars folder
	}

	folderName := ratingFolders[rating]
	destDir := filepath.Join(g.dir, folderName)

	// Create the destination directory if it doesn't exist
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		g.toast = "Cannot create rating folder: " + err.Error()
		g.toastUntil = time.Now().Add(2500 * time.Millisecond)
		return
	}

	srcPath := g.track.Path
	destPath := filepath.Join(destDir, g.track.Name)

	// Moving to the current rating again is already done.
	if filepath.Clean(srcPath) != filepath.Clean(destPath) {
		if err := os.Rename(srcPath, destPath); err != nil {
			g.toast = "Cannot move file: " + err.Error()
			g.toastUntil = time.Now().Add(2500 * time.Millisecond)
			return
		}
	}

	g.track.Path = destPath
	if g.index >= 0 && g.index < len(g.files) {
		g.files[g.index] = destPath
	}
	g.toast = fmt.Sprintf("Rated %d star(s) -> %s", rating, folderName)
	g.toastUntil = time.Now().Add(2500 * time.Millisecond)
}

// dropTarget returns what to open for the items dropped onto the window: the
// first dropped folder wins, otherwise the first dropped audio file, or ""
// when nothing usable was dropped.
func dropTarget(entries []fs.DirEntry) string {
	var file string
	for _, e := range entries {
		p := e.Name()
		if ap, ok := e.(ebiten.AbsPather); ok {
			p = ap.AbsPath()
		}
		if e.IsDir() {
			return p
		}
		if file != "" {
			continue
		}
		switch strings.ToLower(filepath.Ext(p)) {
		case ".wav", ".mp3":
			file = p
		}
	}
	return file
}

// handleDrop opens a folder or audio file dropped onto the window. Ebiten
// reports a drop on one frame through DroppedFiles; on desktops the entries
// carry the real path via AbsPather.
func (g *Game) handleDrop() {
	fsys := ebiten.DroppedFiles()
	if fsys == nil {
		return
	}
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return
	}
	target := dropTarget(entries)
	if target == "" {
		return
	}
	if err := g.openPath(target); err != nil {
		g.loading = false
		g.track = nil
		g.loadErr = err
	}
}

// scanFolder returns the .wav and .mp3 files directly inside dir, sorted by
// name. Sub-folders are ignored.
func scanFolder(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		switch strings.ToLower(filepath.Ext(e.Name())) {
		case ".wav", ".mp3":
			files = append(files, filepath.Join(dir, e.Name()))
		}
	}
	return files, nil
}

// selectIndex selects files[i] (wrapping around) and starts decoding it in the
// background. When autoplay is set, playback starts as soon as decoding ends.
// Also starts pre-loading adjacent tracks for instant switching.
func (g *Game) selectIndex(i int, autoplay bool) {
	if len(g.files) == 0 {
		return
	}
	if i < 0 {
		i = len(g.files) - 1
	}
	if i >= len(g.files) {
		i = 0
	}
	g.index = i
	g.gen++
	gen := g.gen
	g.toast = ""
	g.loading = true
	g.wantPlay = autoplay
	g.loadErr = nil
	g.track = nil
	g.audio.load(nil)
	// Abandon the decode still running, if any, and start a fresh one whose
	// progress is reported through g.progress.
	if g.cancel != nil {
		g.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	g.cancel = cancel
	progres := &loadProgress{}
	g.progress = progres

	path := g.files[i]
	ebiten.SetWindowTitle("EE14Play - " + filepath.Base(path))
	go func() {
		t, err := decodeFileCtx(ctx, path, progres.report)
		g.results <- loadResult{gen: gen, track: t, err: err}
	}()

	// Pre-load adjacent tracks for instant switching.
	g.preloadAdjacent()
}

// preloadAdjacent starts background decoding of the previous and next tracks.
func (g *Game) preloadAdjacent() {
	if len(g.files) <= 1 {
		return // No adjacent tracks to preload
	}

	// Previous track
	prevIdx := g.index - 1
	if prevIdx < 0 {
		prevIdx = len(g.files) - 1
	}
	g.preloadTrack(prevIdx, true)

	// Next track
	nextIdx := g.index + 1
	if nextIdx >= len(g.files) {
		nextIdx = 0
	}
	g.preloadTrack(nextIdx, false)
}

// preloadTrack starts background decoding of a single adjacent track.
func (g *Game) preloadTrack(idx int, isPrev bool) {
	g.preloadSeq++
	gen := g.preloadSeq
	if isPrev {
		g.prevGen = gen
		if g.prevCancel != nil {
			g.prevCancel()
		}
		ctx, cancel := context.WithCancel(context.Background())
		g.prevCancel = cancel
		go func() {
			t, err := decodeFileCtx(ctx, g.files[idx], nil)
			g.results <- loadResult{gen: gen, track: t, err: err, preload: true, isPrev: true}
		}()
	} else {
		g.nextGen = gen
		if g.nextCancel != nil {
			g.nextCancel()
		}
		ctx, cancel := context.WithCancel(context.Background())
		g.nextCancel = cancel
		go func() {
			t, err := decodeFileCtx(ctx, g.files[idx], nil)
			g.results <- loadResult{gen: gen, track: t, err: err, preload: true}
		}()
	}
}

// pollLoad picks up finished background decodes.
func (g *Game) pollLoad() {
	for {
		select {
		case res := <-g.results:
			if res.preload {
				if res.isPrev {
					if res.gen != g.prevGen {
						continue
					}
					if errors.Is(res.err, context.Canceled) {
						g.prevGen = 0
						g.prevCancel = nil
						continue
					}
					if res.err != nil {
						g.prevTrack = nil
					} else {
						g.prevTrack = res.track
					}
					g.prevGen = 0
					g.prevCancel = nil
				} else {
					if res.gen != g.nextGen {
						continue
					}
					if errors.Is(res.err, context.Canceled) {
						g.nextGen = 0
						g.nextCancel = nil
						continue
					}
					if res.err != nil {
						g.nextTrack = nil
					} else {
						g.nextTrack = res.track
					}
					g.nextGen = 0
					g.nextCancel = nil
				}
				continue
			}
			// Main track load result
			if res.gen != g.gen {
				continue // stale result from an earlier selection
			}
			if errors.Is(res.err, context.Canceled) {
				g.loading = false
				g.progress = nil
				g.cancel = nil
				continue
			}
			g.loading = false
			g.progress = nil
			g.cancel = nil
			if res.err != nil {
				g.loadErr = res.err
				g.track = nil
				g.audio.load(nil)
				continue
			}
			g.track = res.track

			// Auto-disable the band filter for prefiltered files whose name
			// contains "500-20k" (they already have the band applied).
			if strings.Contains(strings.ToLower(res.track.Name), "500-20k") {
				g.audio.setFilterEnabled(false)
				g.toast = "Filter off (prefiltered)"
			} else {
				g.audio.setFilterEnabled(true)
			}
			g.toastUntil = time.Now().Add(2000 * time.Millisecond)

			g.audio.load(res.track)
			if g.wantPlay {
				g.audio.play()
			}
		default:
			return
		}
	}
}

// buttons returns the toolbar buttons for a window of width w.
func (g *Game) buttons(w int) []uiButton {
	y := btnY
	return []uiButton{
		{btnPlayPause, image.Rect(btnPlayX, y, btnPlayX+btnPlayW, y+btnH)},
		{btnPrev, image.Rect(btnPrevX, y, btnPrevX+btnPrevW, y+btnH)},
		{btnNext, image.Rect(btnNextX, y, btnNextX+btnNextW, y+btnH)},
		{btnTopmost, image.Rect(btnTopX, y, btnTopX+btnTopW, y+btnH)},
		{btnFilter, image.Rect(btnFilterX, y, btnFilterX+btnFilterW, y+btnH)},
		{btnBar, image.Rect(btnBarX, y, btnBarX+btnBarW, y+btnH)},
	}
}

// windowDrag follows the cursor while the window is moved by dragging its
// header. Ebiten reports the cursor in client coordinates, so moving the
// window shifts those coordinates by the opposite amount: each frame's window
// movement must add the previous frame's movement to the client-coordinate
// delta, which cancels the shift and makes the window track the cursor's true
// screen movement.
type windowDrag struct {
	lastX, lastY   int // cursor client position last frame
	prevDX, prevDY int // window movement applied last frame
}

// start begins a drag with the cursor at client position (x, y).
func (d *windowDrag) start(x, y int) {
	d.lastX, d.lastY = x, y
	d.prevDX, d.prevDY = 0, 0
}

// move returns the window offset for this frame from the cursor's new client
// position (x, y).
func (d *windowDrag) move(x, y int) (mdx, mdy int) {
	mdx = x - d.lastX + d.prevDX
	mdy = y - d.lastY + d.prevDY
	d.prevDX, d.prevDY = mdx, mdy
	d.lastX, d.lastY = x, y
	return mdx, mdy
}

// waveRect returns the waveform panel rectangle for a window of size w x h.
func (g *Game) waveRect(w, h int) image.Rectangle {
	r := image.Rect(sidePad, topBarH+6, w-sidePad, h-8)
	if r.Dx() < 1 || r.Dy() < 1 {
		return image.Rectangle{}
	}
	return r
}

// waveScreenRect returns the part of the wave panel the trace is drawn in: the
// panel itself in the dark theme, inset by the CRT bezel in the retro theme.
// The playhead, the overlay messages and the mouse all use this rectangle so
// the trace and the cursor stay in step. Degenerate sizes give the empty rect.
func (g *Game) waveScreenRect(w, h int) image.Rectangle {
	r := g.waveRect(w, h)
	f := g.th().crtFrame
	if r.Empty() || f <= 0 {
		return r
	}
	sr := r.Inset(f)
	if sr.Dx() < 1 || sr.Dy() < 1 {
		return image.Rectangle{}
	}
	return sr
}

// toggleTheme switches the interface between dark and retro. The waveform image
// is redrawn by the next Draw because the theme is part of its cache key;
// nothing else changes, so playback, volume and the filter carry over.
func (g *Game) toggleTheme() {
	if g.theme == themeRetro {
		g.theme = themeDark
	} else {
		g.theme = themeRetro
	}
	g.toast = "Interface: " + g.theme.label()
	g.toastUntil = time.Now().Add(1500 * time.Millisecond)
}

// contains reports whether (x, y) lies inside r.
func contains(r image.Rectangle, x, y int) bool {
	return image.Pt(x, y).In(r)
}

// timeAtX maps a horizontal cursor position to a track position.
func (g *Game) timeAtX(x, w, h int) time.Duration {
	r := g.waveScreenRect(w, h)
	if r.Empty() || g.track == nil || g.track.Duration <= 0 {
		return 0
	}
	frac := float64(x-r.Min.X) / float64(r.Dx())
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	return time.Duration(frac * float64(g.track.Duration))
}

func (g *Game) pressButton(kind buttonKind) {
	// Light the clicked key for a moment; whether it stays lit is then decided
	// by the state of the player (see retroButtonLit).
	g.btnFlash = kind
	g.btnFlashUntil = time.Now().Add(btnFlashDur)
	if kind != btnFilter {
		g.closeFilterMenu()
	}
	switch kind {
	case btnPlayPause:
		g.audio.toggle()
	case btnPrev:
		prevIdx := g.index - 1
		if prevIdx < 0 {
			prevIdx = len(g.files) - 1
		}
		g.switchToTrack(prevIdx, g.prevTrack, true)
	case btnNext:
		nextIdx := g.index + 1
		if nextIdx >= len(g.files) {
			nextIdx = 0
		}
		g.switchToTrack(nextIdx, g.nextTrack, false)
	case btnTopmost:
		g.toggleTopmost()
	case btnFilter:
		g.toggleFilterMenu()
	case btnBar:
		g.toggleBar()
	}
}

// btnFlashDur is how long a clicked key stays lit on its own, so a momentary
// key such as PREV or NEXT is seen to answer the click.
const btnFlashDur = 200 * time.Millisecond

// retroButtonLit reports whether a toolbar key is drawn lit, in the colour of
// its function, in the retro interface. The switches follow the state of the
// player: PLAY is green while playing, ON TOP yellow while the window is
// pinned, FILTER red while the band filter is active or its menu is open, BAR
// blue while the window bar is hidden. The momentary keys (PREV, NEXT) are
// never on, they only flash right after a click.
func (g *Game) retroButtonLit(kind buttonKind) bool {
	if g.btnFlash == kind && time.Now().Before(g.btnFlashUntil) {
		return true
	}
	switch kind {
	case btnPlayPause:
		return g.audio != nil && g.audio.playing
	case btnTopmost:
		return g.topmost
	case btnFilter:
		return g.filterMenuOpen || (g.audio != nil && g.audio.filterEnabled)
	case btnBar:
		return g.barHidden
	}
	return false
}

// toggleBar hides or shows the native window bar, the strip with the title,
// the min, max and close buttons. With the bar hidden the window is moved by
// dragging its header (the file name area).
func (g *Game) toggleBar() {
	g.barHidden = !g.barHidden
	ebiten.SetWindowDecorated(!g.barHidden)
}

// toggleFilterMenu shows or hides the band-filter dropdown.
func (g *Game) toggleFilterMenu() {
	g.filterMenuOpen = !g.filterMenuOpen
	g.filterDrag = 0
}

// closeFilterMenu hides the band-filter dropdown.
func (g *Game) closeFilterMenu() {
	g.filterMenuOpen = false
	g.filterDrag = 0
}

// setFilterFromX sets the cutoff of menu row (0 = lower/high-pass, 1 =
// upper/low-pass) from a cursor x position. The cutoffs cannot cross: the
// lower one stops at the upper one and vice versa.
func (g *Game) setFilterFromX(row, x, w int) {
	tr := g.filterTrackRect(w, row)
	hz := filterHzAt(x, tr.Min.X, tr.Max.X, filterMinHz, filterMaxHz)
	hpHz, lpHz := g.audio.hpHz, g.audio.lpHz
	if row == 0 {
		hpHz = clampInt(hz, filterMinHz, lpHz)
	} else {
		lpHz = clampInt(hz, hpHz, filterMaxHz)
	}
	g.audio.setFilterBounds(hpHz, lpHz)
}

// toggleTopmost flips the "always on top" state of the window.
func (g *Game) toggleTopmost() {
	g.topmost = !g.topmost
	ebiten.SetWindowFloating(g.topmost)
}

// switchToTrack switches to a pre-loaded adjacent track if available,
// otherwise falls back to selectIndex which starts a new load.
func (g *Game) switchToTrack(newIndex int, preloadedTrack *Track, isPrev bool) {
	if preloadedTrack != nil {
		// Use the pre-loaded track instantly
		g.index = newIndex
		g.gen++
		g.toast = ""
		g.loading = false
		g.loadErr = nil
		g.progress = nil
		if g.cancel != nil {
			g.cancel()
			g.cancel = nil
		}
		g.track = preloadedTrack
		g.audio.load(preloadedTrack)
		ebiten.SetWindowTitle("EE14Play - " + preloadedTrack.Name)
		// Clear the pre-loaded track that was just used
		if isPrev {
			g.prevTrack = nil
			g.prevGen = 0
			g.prevCancel = nil
		} else {
			g.nextTrack = nil
			g.nextGen = 0
			g.nextCancel = nil
		}
		// Pre-load new adjacent tracks for the new position
		g.preloadAdjacent()
	} else {
		// Not pre-loaded yet, fall back to normal loading
		g.selectIndex(newIndex, false)
	}
}

// Update implements ebiten.Game.
func (g *Game) Update() error {
	// Apply the -top flag on the first frame, once the window exists.
	if g.startTop {
		g.startTop = false
		if !g.topmost {
			g.toggleTopmost()
		}
	}
	g.pollLoad()
	g.handleDrop()
	g.audio.poll() // install a finished band-filter render

	// Keyboard controls.
	if inpututil.IsKeyJustPressed(ebiten.KeySpace) {
		g.audio.toggle()
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowLeft) {
		g.audio.seek(g.audio.pos() - seekStep)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowRight) {
		g.audio.seek(g.audio.pos() + seekStep)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyP) {
		prevIdx := g.index - 1
		if prevIdx < 0 {
			prevIdx = len(g.files) - 1
		}
		g.switchToTrack(prevIdx, g.prevTrack, true)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyN) {
		nextIdx := g.index + 1
		if nextIdx >= len(g.files) {
			nextIdx = 0
		}
		g.switchToTrack(nextIdx, g.nextTrack, false)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyHome) {
		g.audio.seek(0)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyT) {
		g.toggleTopmost()
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyV) {
		g.toggleTheme()
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyB) {
		g.toggleBar()
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF) && ebiten.IsKeyPressed(ebiten.KeyShift) {
		// Shift+F toggles the band filter on/off manually.
		g.audio.setFilterEnabled(!g.audio.filterEnabled)
		if g.audio.filterEnabled {
			g.toast = "Filter on"
		} else {
			g.toast = "Filter off"
		}
		g.toastUntil = time.Now().Add(2000 * time.Millisecond)
		g.closeFilterMenu()
	} else if inpututil.IsKeyJustPressed(ebiten.KeyF) {
		g.toggleFilterMenu()
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyG) {
		g.saveGoodFeeling()
	}
	// Rating keys 1-5: move the current track to its rated folder.
	if inpututil.IsKeyJustPressed(ebiten.Key1) || inpututil.IsKeyJustPressed(ebiten.KeyKP1) {
		g.rateTrack(1)
	}
	if inpututil.IsKeyJustPressed(ebiten.Key2) || inpututil.IsKeyJustPressed(ebiten.KeyKP2) {
		g.rateTrack(2)
	}
	if inpututil.IsKeyJustPressed(ebiten.Key3) || inpututil.IsKeyJustPressed(ebiten.KeyKP3) {
		g.rateTrack(3)
	}
	if inpututil.IsKeyJustPressed(ebiten.Key4) || inpututil.IsKeyJustPressed(ebiten.KeyKP4) {
		g.rateTrack(4)
	}
	if inpututil.IsKeyJustPressed(ebiten.Key5) || inpututil.IsKeyJustPressed(ebiten.KeyKP5) {
		g.rateTrack(5)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyMinus) || inpututil.IsKeyJustPressed(ebiten.KeyKPSubtract) {
		g.audio.setVolume(g.audio.volume - 0.05)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEqual) || inpututil.IsKeyJustPressed(ebiten.KeyKPAdd) {
		g.audio.setVolume(g.audio.volume + 0.05)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		if g.filterMenuOpen {
			g.closeFilterMenu()
		} else {
			// Esc stops playback and rewinds to the start instead of quitting.
			g.audio.stop()
			g.wantPlay = false
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyQ) &&
		(ebiten.IsKeyPressed(ebiten.KeyControl) || ebiten.IsKeyPressed(ebiten.KeyControlLeft)) {
		return ebiten.Termination
	}

	// Mouse controls.
	w, h := ebiten.WindowSize()
	mx, my := ebiten.CursorPosition()
	leftJust := inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft)
	leftDown := ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft)

	if leftJust {
		onButton := false
		for _, b := range g.buttons(w) {
			if contains(b.rect, mx, my) {
				onButton = true
				g.pressButton(b.kind)
			}
		}
		switch {
		case onButton:
			// The toolbar buttons handled their own click (FILTER toggles the menu).
		case g.filterMenuOpen && contains(g.filterMenuRect(w), mx, my):
			for row := 0; row < filterRowCount; row++ {
				if contains(g.filterHitRect(w, row), mx, my) {
					g.filterDrag = row + 1
					g.setFilterFromX(row, mx, w)
				}
			}
		default:
			g.closeFilterMenu()
			switch {
			case contains(g.waveScreenRect(w, h), mx, my):
				g.scrubbing = true
			case my < topBarH:
				// Header strip (the file name area): drag the window.
				g.dragging = true
				g.winDrag.start(mx, my)
			}
		}
	}
	if g.dragging {
		if leftDown {
			if mdx, mdy := g.winDrag.move(mx, my); mdx != 0 || mdy != 0 {
				wx, wy := ebiten.WindowPosition()
				ebiten.SetWindowPosition(wx+mdx, wy+mdy)
			}
		} else {
			g.dragging = false
		}
	}
	if g.filterDrag > 0 {
		if leftDown {
			g.setFilterFromX(g.filterDrag-1, mx, w)
		} else {
			g.filterDrag = 0
		}
	}
	if !leftDown {
		g.scrubbing = false
	}
	if g.scrubbing && g.track != nil {
		g.audio.seek(g.timeAtX(mx, w, h))
	}

	if _, wy := ebiten.Wheel(); wy != 0 {
		g.audio.setVolume(g.audio.volume + wy*0.05)
	}

	// Auto-advance to the next file when the track ends (left paused; no autoplay).
	if g.audio.tick() {
		if g.index+1 < len(g.files) {
			g.selectIndex(g.index+1, false)
		}
	}

	// The -shot development aid: Draw counts the frames and captures one, then
	// the game stops here on the following frame.
	if g.shotPath != "" {
		if g.shotTaken {
			return ebiten.Termination
		}
		g.shotFrames++
	}
	return nil
}

// shotWarmupFrames is how many frames -shot draws before capturing, so the
// window has its final size, the fonts have settled and the cached waveform
// image exists.
const shotWarmupFrames = 30

// maybeShot implements the -shot development aid: once enough frames have been
// drawn it writes the window content to shotPath as a PNG, and Update then stops
// the game. On a normal run shotPath is empty and this does nothing.
func (g *Game) maybeShot(screen *ebiten.Image) {
	if g.shotPath == "" || g.shotTaken || g.shotFrames < shotWarmupFrames {
		return
	}
	g.shotTaken = true
	if err := captureFrame(screen, g.shotPath); err != nil {
		fmt.Fprintln(os.Stderr, "ee14play: shot:", err)
	}
}

// captureFrame reads back the rendered window and writes it to path as a PNG.
func captureFrame(screen *ebiten.Image, path string) error {
	b := screen.Bounds()
	pix := make([]byte, 4*b.Dx()*b.Dy())
	screen.ReadPixels(pix)
	img := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	copy(img.Pix, pix) // ReadPixels returns premultiplied RGBA, which is what image.RGBA holds
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// timeText formats the playhead position and the track length.
func (g *Game) timeText() string {
	var dur time.Duration
	if g.track != nil {
		dur = g.track.Duration
	}
	return formatTime(g.audio.pos()) + " / " + formatTime(dur)
}

// infoText describes the current stream, like "3 / 7 · MP3 192 kbps · 44100 Hz · Stereo".
func (g *Game) infoText() string {
	if g.track == nil {
		if len(g.files) > 0 {
			return fmt.Sprintf("%d / %d", g.index+1, len(g.files))
		}
		return ""
	}
	t := g.track
	chans := "Mono"
	if t.SrcChans >= 2 {
		chans = "Stereo"
	}
	parts := []string{fmt.Sprintf("%d / %d", g.index+1, len(g.files))}
	if t.Kind == "MP3" && t.BitrateKbps > 0 {
		parts = append(parts, fmt.Sprintf("MP3 %d kbps", t.BitrateKbps))
	} else {
		parts = append(parts, t.Kind)
	}
	parts = append(parts,
		fmt.Sprintf("%d Hz", t.SrcRate),
		chans,
		fmt.Sprintf("%d-bit", t.SrcBits),
		fmt.Sprintf("Vol %d%%", int(math.Round(g.audio.volume*100))),
	)
	return strings.Join(parts, " · ")
}

// formatTime renders a duration as m:ss.t (or h:mm:ss.t for long tracks).
func formatTime(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	tenths := int64(d / (100 * time.Millisecond))
	cs := tenths % 10
	totalSec := tenths / 10
	sec := totalSec % 60
	totalMin := totalSec / 60
	min := totalMin % 60
	hour := totalMin / 60
	if hour > 0 {
		return fmt.Sprintf("%d:%02d:%02d.%d", hour, min, sec, cs)
	}
	return fmt.Sprintf("%d:%02d.%d", min, sec, cs)
}
