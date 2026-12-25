package main

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadProgressReport(t *testing.T) {
	p := &loadProgress{}
	if got := p.get(); got != 0 {
		t.Errorf("fresh progress = %v, want 0", got)
	}
	p.report(0.25)
	if got := p.get(); got != 0.25 {
		t.Errorf("progress = %v, want 0.25", got)
	}
	p.report(0.5) // inside the throttle window: ignored
	if got := p.get(); got != 0.25 {
		t.Errorf("throttled progress = %v, want 0.25", got)
	}
	p.report(1) // completion is never throttled
	if got := p.get(); got != 1 {
		t.Errorf("final progress = %v, want 1", got)
	}

	// Out-of-range values are clamped.
	p2 := &loadProgress{}
	p2.report(-3)
	if got := p2.get(); got != 0 {
		t.Errorf("clamped low progress = %v, want 0", got)
	}
	p2.report(7)
	if got := p2.get(); got != 1 {
		t.Errorf("clamped high progress = %v, want 1", got)
	}
}

func TestGoodFeelingLine(t *testing.T) {
	tests := []struct {
		pos  time.Duration
		name string
		want string
	}{
		{0, "01 - sweep.wav", "0:00.0\t01 - sweep.wav\n"},
		{42300 * time.Millisecond, "03 - beats.wav", "0:42.3\t03 - beats.wav\n"},
		{3725999 * time.Millisecond, "long.mp3", "1:02:05.9\tlong.mp3\n"},
	}
	for _, tc := range tests {
		if got := goodFeelingLine(tc.pos, tc.name); got != tc.want {
			t.Errorf("goodFeelingLine(%v, %q) = %q, want %q", tc.pos, tc.name, got, tc.want)
		}
	}
}

func TestAppendLineAppends(t *testing.T) {
	path := filepath.Join(t.TempDir(), goodFeelingsName)
	if err := appendLine(path, goodFeelingLine(0, "a.wav")); err != nil {
		t.Fatalf("first appendLine: %v", err)
	}
	if err := appendLine(path, goodFeelingLine(time.Second, "b.wav")); err != nil {
		t.Fatalf("second appendLine: %v", err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	want := "0:00.0\ta.wav\n0:01.0\tb.wav\n"
	if string(b) != want {
		t.Errorf("file = %q, want %q", string(b), want)
	}
}

func TestRateTrackMovesFileAndUpdatesCurrentPath(t *testing.T) {
	dir := t.TempDir()
	src := writeTempFile(t, dir, "track.mp3", []byte("audio data"))
	g := &Game{
		dir:   dir,
		files: []string{src},
		index: 0,
		track: &Track{Path: src, Name: "track.mp3"},
	}

	g.rateTrack(5)

	ratedPath := filepath.Join(dir, "1_5-stars", "track.mp3")
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Errorf("original file still exists or could not be checked: %v", err)
	}
	got, err := os.ReadFile(ratedPath)
	if err != nil {
		t.Fatalf("rated file was not moved into place: %v", err)
	}
	if string(got) != "audio data" {
		t.Errorf("rated file contents = %q, want %q", got, "audio data")
	}
	if g.track.Path != ratedPath {
		t.Errorf("track path = %q, want %q", g.track.Path, ratedPath)
	}
	if g.files[0] != ratedPath {
		t.Errorf("file list path = %q, want %q", g.files[0], ratedPath)
	}

	g.rateTrack(3)
	reratedPath := filepath.Join(dir, "3_3-stars", "track.mp3")
	if _, err := os.Stat(ratedPath); !os.IsNotExist(err) {
		t.Errorf("previous rating file still exists or could not be checked: %v", err)
	}
	if _, err := os.Stat(reratedPath); err != nil {
		t.Errorf("re-rated file was not moved into place: %v", err)
	}

	g.rateTrack(1)
	oneStarPath := filepath.Join(dir, "5_1-stars", "track.mp3")
	if _, err := os.Stat(reratedPath); !os.IsNotExist(err) {
		t.Errorf("previous rating file still exists or could not be checked: %v", err)
	}
	if _, err := os.Stat(oneStarPath); err != nil {
		t.Errorf("1-star file was not moved into 5_1-stars: %v", err)
	}
}

func TestPollLoadDoesNotTreatPreloadAsMainResult(t *testing.T) {
	for _, isPrev := range []bool{true, false} {
		t.Run(map[bool]string{true: "previous", false: "next"}[isPrev], func(t *testing.T) {
			const gen = 3
			g := &Game{
				gen:     gen,
				prevGen: gen,
				nextGen: gen,
				loading: true,
				results: make(chan loadResult, 1),
			}
			g.results <- loadResult{
				gen:     gen,
				err:     errors.New("preload decode failed"),
				preload: true,
				isPrev:  isPrev,
			}

			g.pollLoad()

			if !g.loading {
				t.Error("preload result ended the main track load")
			}
			if g.loadErr != nil {
				t.Errorf("preload error surfaced as main load error: %v", g.loadErr)
			}
			if isPrev && g.prevGen != 0 {
				t.Errorf("previous preload generation = %d, want cleared", g.prevGen)
			}
			if !isPrev && g.nextGen != 0 {
				t.Errorf("next preload generation = %d, want cleared", g.nextGen)
			}
		})
	}
}

func TestPollLoadDoesNotShowCancellationAsDecodeFailure(t *testing.T) {
	g := &Game{
		gen:     2,
		loading: true,
		results: make(chan loadResult, 1),
	}
	g.results <- loadResult{gen: g.gen, err: context.Canceled}

	g.pollLoad()

	if g.loading {
		t.Error("canceled load left the player in loading state")
	}
	if g.loadErr != nil {
		t.Errorf("canceled load surfaced as playback error: %v", g.loadErr)
	}
}

func TestResolveTargetFolder(t *testing.T) {
	dir := t.TempDir()
	gotDir, gotFile, err := resolveTarget(dir)
	if err != nil {
		t.Fatalf("resolveTarget(%q): %v", dir, err)
	}
	if !strings.EqualFold(gotDir, dir) {
		t.Errorf("dir = %q, want %q", gotDir, dir)
	}
	if gotFile != "" {
		t.Errorf("file = %q, want empty", gotFile)
	}
}

func TestResolveTargetFile(t *testing.T) {
	dir := t.TempDir()
	path := writeTempFile(t, dir, "track.mp3", []byte("x"))
	gotDir, gotFile, err := resolveTarget(path)
	if err != nil {
		t.Fatalf("resolveTarget(%q): %v", path, err)
	}
	if !strings.EqualFold(gotDir, dir) {
		t.Errorf("dir = %q, want %q", gotDir, dir)
	}
	if !strings.EqualFold(gotFile, path) {
		t.Errorf("file = %q, want %q", gotFile, path)
	}
	// Dropping a file must select an entry that scanFolder reports for the
	// returned folder.
	files, err := scanFolder(gotDir)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, f := range files {
		if strings.EqualFold(f, gotFile) {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("scanFolder(%q) = %v, want it to contain %q", gotDir, files, gotFile)
	}
}

func TestResolveTargetMissing(t *testing.T) {
	if _, _, err := resolveTarget(filepath.Join(t.TempDir(), "nope")); err == nil {
		t.Fatal("resolveTarget on a missing path succeeded, want an error")
	}
}

func TestResolveArgsUnquotedPathWithSpaces(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "my music")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := writeTempFile(t, dir, "03 - beats.wav", []byte("x"))

	// A launcher that does not quote the dropped path splits it into several
	// arguments; resolveArgs must rejoin them.
	gotDir, gotFile, err := resolveArgs(strings.Split(path, " "))
	if err != nil {
		t.Fatalf("resolveArgs(split %q): %v", path, err)
	}
	if !strings.EqualFold(gotDir, dir) {
		t.Errorf("dir = %q, want %q", gotDir, dir)
	}
	if !strings.EqualFold(gotFile, path) {
		t.Errorf("file = %q, want %q", gotFile, path)
	}
}

// fakeDropEntry is a dropped item that reports its real path through
// AbsPath, like the entries of ebiten.DroppedFiles on desktops.
type fakeDropEntry struct {
	name string
	path string
	dir  bool
}

func (e fakeDropEntry) Name() string               { return e.name }
func (e fakeDropEntry) IsDir() bool                { return e.dir }
func (e fakeDropEntry) Type() fs.FileMode          { return 0 }
func (e fakeDropEntry) Info() (fs.FileInfo, error) { return nil, fs.ErrNotExist }
func (e fakeDropEntry) AbsPath() string            { return e.path }

func TestWindowDragFollowsCursor(t *testing.T) {
	var d windowDrag
	d.start(100, 10)

	// The cursor moves 10px right on screen while the window is still:
	// the client delta equals the screen movement.
	mdx, mdy := d.move(110, 10)
	if mdx != 10 || mdy != 0 {
		t.Errorf("first move = (%d, %d), want (10, 0)", mdx, mdy)
	}

	// The cursor holds still on screen; the window moved 10px, so the client
	// coordinates shift back by 10 and the window must not move further.
	mdx, mdy = d.move(100, 10)
	if mdx != 0 || mdy != 0 {
		t.Errorf("held cursor move = (%d, %d), want (0, 0)", mdx, mdy)
	}

	// Another 5px screen movement follows the same pattern.
	mdx, _ = d.move(105, 10)
	if mdx != 5 {
		t.Errorf("third move = %d, want 5", mdx)
	}
}

func TestDropTargetPrefersFolder(t *testing.T) {
	entries := []fs.DirEntry{
		fakeDropEntry{name: "notes.txt", path: `C:\music\notes.txt`},
		fakeDropEntry{name: "track.wav", path: `C:\music\track.wav`},
		fakeDropEntry{name: "album", path: `C:\music\album`, dir: true},
	}
	if got, want := dropTarget(entries), `C:\music\album`; got != want {
		t.Errorf("dropTarget = %q, want %q", got, want)
	}
}

func TestDropTargetAudioFile(t *testing.T) {
	entries := []fs.DirEntry{
		fakeDropEntry{name: "notes.txt", path: `C:\music\notes.txt`},
		fakeDropEntry{name: "03 - beats.mp3", path: `C:\music\03 - beats.mp3`},
		fakeDropEntry{name: "other.wav", path: `C:\music\other.wav`},
	}
	if got, want := dropTarget(entries), `C:\music\03 - beats.mp3`; got != want {
		t.Errorf("dropTarget = %q, want %q", got, want)
	}
}

func TestDropTargetIgnoresOtherFiles(t *testing.T) {
	entries := []fs.DirEntry{
		fakeDropEntry{name: "notes.txt", path: `C:\music\notes.txt`},
	}
	if got := dropTarget(entries); got != "" {
		t.Errorf("dropTarget = %q, want empty", got)
	}
	if got := dropTarget(nil); got != "" {
		t.Errorf("dropTarget(nil) = %q, want empty", got)
	}
}
