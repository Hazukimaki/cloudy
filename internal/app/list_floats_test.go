package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// A long playlist has, at its lower right, a button to the song playing
// while it is out of view, and above it, scrolled well down, one back to
// the top.
func TestListFloats(t *testing.T) {
	a := editTestApp()
	var tracks []music.Track
	for i := range 80 {
		tracks = append(tracks, fixtureTrack(int64(100+i), music.Track{Name: fmt.Sprintf("第%d首", i), Duration: 200000}))
	}
	a.playlists[neteaseRef(10)].Tracks = tracks
	a.pl.Cue(tracks[60:])
	tt := ui.NewTester(a.view, 1200, 800)
	settle := func() {
		for range 4 {
			tt.Advance(time.Second / 2)
			tt.Frame()
		}
	}
	settle()
	if _, ok := tt.Find("回到顶部"); ok {
		t.Fatal("at the top, the button back to it shows")
	}
	locate, ok := tt.Find("定位到正在播放")
	if !ok {
		t.Fatal("the song playing is out of view and no button goes to it")
	}
	tt.ClickAt(ui.Point{X: locate.X + locate.W/2, Y: locate.Y + locate.H/2})
	// A quarter second, by frames of which Advance and Frame make two.
	for range 7 {
		tt.Advance(time.Second / 60)
		tt.Frame()
	}
	if mid, _ := a.trackList.Visible(); mid == 0 || mid >= a.trackRow[60]-8 {
		t.Fatalf("locating jumped: first row %d a quarter second in", mid)
	}
	settle()
	if first, last := a.trackList.Visible(); a.trackRow[60] < first || a.trackRow[60] > last {
		t.Fatalf("locating left row %d out of view (%d–%d)", a.trackRow[60], first, last)
	}
	if _, ok := tt.Find("定位到正在播放"); ok {
		t.Fatal("the song in view, the locate button stays")
	}
	// By its role: it came down under the pointer, and its tooltip, over it,
	// says the same.
	button, ok := tt.AccessByRole(ui.RoleButton, "回到顶部")
	if !ok {
		t.Fatal("scrolled down, no button back to the top")
	}
	top := button.Bounds
	before, _ := a.trackList.Visible()
	tt.ClickAt(ui.Point{X: top.X + top.W/2, Y: top.Y + top.H/2})
	// It glides there: rows between show on the way.
	glides := false
	for range 60 {
		tt.Frame()
		if mid, _ := a.trackList.Visible(); mid > 0 && mid < before {
			glides = true
		}
	}
	if !glides {
		mid, _ := a.trackList.Visible()
		t.Fatalf("back to the top did not glide: row %d, then %d, at %v", before, mid, a.pageScroll.Y())
	}
	settle()
	if first, _ := a.trackList.Visible(); first != 0 {
		t.Fatalf("back to the top left the list at row %d", first)
	}
}

// Clicking a floating orb makes it shrink and fade out in place instead of
// flashing toward the lower-right corner as its container collapses.
func TestListFloatOrbExitsInPlace(t *testing.T) {
	a := editTestApp()
	a.settings.Motion = ""
	a.settings.GlassPanels = false
	var tracks []music.Track
	for i := range 80 {
		tracks = append(tracks, fixtureTrack(int64(100+i), music.Track{Name: fmt.Sprintf("第%d首", i), Duration: 200000}))
	}
	a.playlists[neteaseRef(10)].Tracks = tracks
	a.pl.Cue(tracks[60:])
	tt := ui.NewTester(a.view, 1200, 800)
	for range 4 {
		tt.Advance(time.Second / 2)
		tt.Frame()
	}
	locate, ok := tt.Find("定位到正在播放")
	if !ok {
		t.Fatal("missing locate orb")
	}
	// Baseline pixels just outside the orb's lower-right edge (where the
	// collapsed 0x0 column used to teleport the exiting orb to).
	before := tt.Image()
	scale := before.Bounds().Dx() / 1200
	probeX := int((locate.X + locate.W + 12) * float32(scale))
	probeY := int((locate.Y + locate.H + 12) * float32(scale))
	refPx := before.RGBAAt(probeX, probeY)

	// Click the orb directly so the list glides to the playing track and wait
	// until the playing row enters view so the orb begins its exit animation.
	if err := tt.Click("定位到正在播放"); err != nil {
		t.Fatal(err)
	}
	frameDir := os.Getenv("NM_FRAMES")
	saveFrame := func(name string) {
		if frameDir == "" {
			return
		}
		os.MkdirAll(frameDir, 0o755)
		f, err := os.Create(filepath.Join(frameDir, name))
		if err != nil {
			t.Fatal(err)
		}
		png.Encode(f, tt.Image())
		f.Close()
	}
	exiting := false
	for range 80 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
		if _, still := tt.Find("定位到正在播放"); !still {
			exiting = true
			break
		}
	}
	if !exiting {
		t.Fatal("locate orb never began exiting after click")
	}
	saveFrame("orb-exit-00.png")
	for i := range 10 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
		if i == 0 || i == 2 || i == 5 || i == 9 {
			saveFrame(fmt.Sprintf("orb-exit-%02d.png", i+1))
		}
		img := tt.Image()
		got := img.RGBAAt(probeX, probeY)
		dr := int(got.R) - int(refPx.R)
		dg := int(got.G) - int(refPx.G)
		db := int(got.B) - int(refPx.B)
		if dr < 0 {
			dr = -dr
		}
		if dg < 0 {
			dg = -dg
		}
		if db < 0 {
			db = -db
		}
		if _, still := tt.Find("定位到正在播放"); still {
			t.Fatalf("frame %d: exiting orb should not remain active", i)
		}
		// Verify the orb's own bounding container did not shift right/down:
		// check right outside the page padding margin (beyond locate.X+locate.W+12).
		if probeX < img.Bounds().Dx() && dr+dg+db > 120 {
			t.Fatalf("frame %d: exiting orb jumped into lower-right corner at (%d,%d): ref=%v got=%v", i, probeX, probeY, refPx, got)
		}
	}

	// Now only 回到顶部 remains at the bottom slot. Clicking it as the sole orb
	// must also shrink and fade strictly in place instead of collapsing to 0x0.
	for range 12 {
		tt.Advance(32 * time.Millisecond)
		tt.Frame()
	}
	if _, ok := tt.Find("回到顶部"); !ok {
		t.Fatal("missing back-to-top orb after scrolling down")
	}
	beforeTop := tt.Image()
	refTopPx := beforeTop.RGBAAt(probeX, probeY)
	if err := tt.Click("回到顶部"); err != nil {
		t.Fatal(err)
	}
	topExiting := false
	for range 80 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
		if _, still := tt.Find("回到顶部"); !still {
			topExiting = true
			break
		}
	}
	if !topExiting {
		t.Fatal("back-to-top orb never began exiting after click")
	}
	saveFrame("orb-top-exit-00.png")
	for i := range 10 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
		if i == 0 || i == 2 || i == 5 || i == 9 {
			saveFrame(fmt.Sprintf("orb-top-exit-%02d.png", i+1))
		}
		img := tt.Image()
		got := img.RGBAAt(probeX, probeY)
		dr := int(got.R) - int(refTopPx.R)
		dg := int(got.G) - int(refTopPx.G)
		db := int(got.B) - int(refTopPx.B)
		if dr < 0 {
			dr = -dr
		}
		if dg < 0 {
			dg = -dg
		}
		if db < 0 {
			db = -db
		}
		if probeX < img.Bounds().Dx() && dr+dg+db > 120 {
			t.Fatalf("top orb frame %d: exiting sole orb jumped into lower-right corner at (%d,%d): ref=%v got=%v", i, probeX, probeY, refTopPx, got)
		}
	}
}
