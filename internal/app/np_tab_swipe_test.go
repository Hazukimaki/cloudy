package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/lyrics"
	"github.com/nya-owo/cloudy/internal/music"
)

// npSwipeApp opens Now Playing with thirty songs, lyrics, and calm disabled.
func npSwipeApp(t *testing.T, w, h float32) (*app, *ui.Tester) {
	t.Helper()
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.NpCalm = false
	var tracks []music.Track
	for i := 1; i <= 30; i++ {
		tracks = append(tracks, fixtureTrack(int64(i), music.Track{
			Name:     fmt.Sprintf("歌%02d", i),
			Duration: 200000,
			Artists:  []music.Artist{{Name: "歌手"}},
		}))
	}
	a.pl.Cue(tracks)
	a.pl.Next() // song 2 playing so both prev and next are distinct
	var lines []lyrics.Line
	for i := range 30 {
		lines = append(lines, lyrics.Line{At: time.Duration(i*4) * time.Second, Text: fmt.Sprintf("第 %d 行歌词内容", i+1)})
	}
	a.pl.SetLyrics(lines)
	a.nowPlaying = true
	a.npPane = paneLyrics
	tt := ui.NewTester(a.view, w, h)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	return a, tt
}

// swipeTrackpad plays a phased two-finger trackpad swipe at p across steps
// frames, followed by ScrollEnded and momentum.
func swipeTrackpad(tt *ui.Tester, p ui.Point, totalDX, totalDY float32, steps int, momentumDX float32) {
	tt.SendScroll(p, ui.ScrollEvent{DX: totalDX / float32(steps), DY: totalDY / float32(steps), Precise: true, Phase: ui.ScrollBegan})
	tt.Advance(16 * time.Millisecond)
	for i := 1; i < steps; i++ {
		tt.SendScroll(p, ui.ScrollEvent{DX: totalDX / float32(steps), DY: totalDY / float32(steps), Precise: true, Phase: ui.ScrollMoved})
		tt.Advance(16 * time.Millisecond)
	}
	tt.SendScroll(p, ui.ScrollEvent{Precise: true, Phase: ui.ScrollEnded})
	tt.Advance(16 * time.Millisecond)
	if momentumDX != 0 {
		for range 4 {
			tt.SendScroll(p, ui.ScrollEvent{DX: momentumDX / 4, Precise: true, Momentum: true})
			tt.Advance(16 * time.Millisecond)
		}
	}
	tt.Frame()
}

// Two fingers swiping horizontally on a trackpad step through Now Playing's
// tabs one tab per gesture, clamping at both ends, for songs and episodes.
func TestNowPlayingTrackpadSwipeSwitchesTabs(t *testing.T) {
	a, tt := npSwipeApp(t, 1200, 800)
	// Upper area stays clear of both the cover and the wall tiles across all tabs.
	at := ui.Point{X: 820, Y: 140}

	// Swiping right at the first tab stays on lyrics.
	swipeTrackpad(tt, at, -140, 0, 5, -160)
	if a.npPane != paneLyrics {
		t.Fatalf("swiped right at first tab: pane %d, want %d", a.npPane, paneLyrics)
	}

	// Each brisk swipe with heavy trailing momentum advances exactly one tab.
	for _, want := range []int{paneStage, paneAnalysis, paneQueue, paneWall, paneWiki} {
		swipeTrackpad(tt, at, 180, 0, 6, 240)
		if a.npPane != want {
			t.Fatalf("swiped left: pane %d, want %d", a.npPane, want)
		}
	}
	// Clamps at the last tab.
	swipeTrackpad(tt, at, 180, 0, 6, 200)
	if a.npPane != paneWiki {
		t.Fatalf("swiped left past last tab: pane %d, want %d", a.npPane, paneWiki)
	}

	// Swiping right steps back one tab at a time, including an immediate
	// follow-up swipe before momentum has rested.
	for _, want := range []int{paneWall, paneQueue, paneAnalysis, paneStage, paneLyrics} {
		swipeTrackpad(tt, at, -160, 0, 5, -200)
		if a.npPane != want {
			t.Fatalf("swiped right: pane %d, want %d", a.npPane, want)
		}
	}
	if id := a.pl.Current().ID; id != "2" {
		t.Errorf("tab swipes changed the song to %v", id)
	}

	// Episodes step between their own tabs too (简介, 字幕 if shown, 待播清单).
	ep := fixtureTrack(99, music.Track{Name: "播客节目", Duration: 200000, EpisodeID: "99"})
	a.pl.Cue([]music.Track{ep})
	a.npPane = paneProgram
	a.redraw()
	tt.Frame()
	epTabs := a.npTabs()
	for _, want := range epTabs[1:] {
		swipeTrackpad(tt, at, 140, 0, 5, 100)
		if a.npPane != want.pane {
			t.Fatalf("episode swipe left: pane %d, want %d (%s)", a.npPane, want.pane, want.label)
		}
	}
	for i := len(epTabs) - 2; i >= 0; i-- {
		want := epTabs[i]
		swipeTrackpad(tt, at, -140, 0, 5, -100)
		if a.npPane != want.pane {
			t.Fatalf("episode swipe right: pane %d, want %d (%s)", a.npPane, want.pane, want.label)
		}
	}
}

// Pausing without lifting used to let a single swipe switch tabs twice.
func TestNowPlayingTrackpadPause(t *testing.T) {
	a, tt := npSwipeApp(t, 1200, 800)
	at := ui.Point{X: 820, Y: 140}
	move := func(phase ui.ScrollPhase) {
		tt.SendScroll(at, ui.ScrollEvent{DX: 90, Precise: true, Phase: phase})
		tt.Frame()
	}
	move(ui.ScrollBegan)
	tt.Advance(250 * time.Millisecond)
	move(ui.ScrollMoved)
	if a.npPane != paneStage {
		t.Fatalf("paused swipe reached pane %d, want stage", a.npPane)
	}
	tt.SendScroll(at, ui.ScrollEvent{Precise: true, Phase: ui.ScrollEnded})

	// Without phases a pause is still the only indication of a new swipe.
	move(ui.ScrollNoPhase)
	move(ui.ScrollNoPhase)
	if a.npPane != paneAnalysis {
		t.Fatalf("unphased swipe reached pane %d, want analysis", a.npPane)
	}
	tt.Advance(250 * time.Millisecond)
	move(ui.ScrollNoPhase)
	if a.npPane != paneQueue {
		t.Fatalf("next unphased swipe reached pane %d, want queue", a.npPane)
	}
}

// Sideways drift while adjusting the volume used to switch tabs as well.
func TestNowPlayingTrackpadVolumeAxis(t *testing.T) {
	a, tt := npSwipeApp(t, 1200, 800)
	a.volume = 0.5
	r := find(t, tt, "静音")
	at := ui.Point{X: r.X + r.W + 40, Y: r.Y + r.H/2}
	tt.SendScroll(at, ui.ScrollEvent{DX: 2, DY: 20, Precise: true, Phase: ui.ScrollBegan})
	for range 6 {
		tt.SendScroll(at, ui.ScrollEvent{DX: 30, DY: 10, Precise: true, Phase: ui.ScrollMoved})
		tt.Advance(16 * time.Millisecond)
	}
	tt.SendScroll(at, ui.ScrollEvent{Precise: true, Phase: ui.ScrollEnded})
	tt.Frame()
	if a.npPane != paneLyrics || a.volume >= 0.5 {
		t.Fatalf("vertical gesture reached pane %d, volume %v", a.npPane, a.volume)
	}
	volume := a.volume
	swipeTrackpad(tt, at, 160, 10, 5, 100)
	if a.npPane != paneStage || a.volume != volume {
		t.Fatalf("horizontal gesture reached pane %d, volume %v, want stage and %v", a.npPane, a.volume, volume)
	}
}

// A two-finger swipe over the album cover still flings to the next or previous
// song without switching tabs, even with large amplitude near its edges where
// the sliding cover leaves the pointer, in both wide and portrait layouts.
func TestNowPlayingTrackpadSwipePreservesCoverGesture(t *testing.T) {
	for _, tc := range []struct {
		name string
		w, h float32
		pane int
	}{
		{"wide-lyrics", 1200, 800, paneLyrics},
		{"wide-queue", 1200, 800, paneQueue},
		{"portrait-lyrics", 700, 1000, paneLyrics},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, tt := npSwipeApp(t, tc.w, tc.h)
			a.choosePane(tc.pane)
			a.redraw()
			tt.Frame()
			r, ok := tt.Find("专辑封面")
			if !ok {
				t.Fatal("no cover")
			}
			// Large-amplitude swipe starting near the right edge of the cover:
			// the cover slides completely out from under the pointer mid-swipe,
			// yet the gesture must still fling to the next song and never switch tabs.
			rightEdge := ui.Point{X: r.X + r.W*0.85, Y: r.Y + r.H/2}
			swipeTrackpad(tt, rightEdge, r.W*1.6, 0, 12, r.W*0.8)
			tt.Advance(time.Second)
			tt.Frame()
			if id := a.pl.Current().ID; id != "3" {
				t.Fatalf("large cover swipe left near edge: playing %v, want 3", id)
			}
			if a.npPane != tc.pane {
				t.Fatalf("large cover swipe left switched tab to %d, want %d", a.npPane, tc.pane)
			}

			// Large-amplitude swipe right starting near the left edge of the cover.
			leftEdge := ui.Point{X: r.X + r.W*0.15, Y: r.Y + r.H/2}
			swipeTrackpad(tt, leftEdge, -r.W*1.6, 0, 12, -r.W*0.8)
			tt.Advance(time.Second)
			tt.Frame()
			if id := a.pl.Current().ID; id != "2" {
				t.Fatalf("large cover swipe right near edge: playing %v, want 2", id)
			}
			if a.npPane != tc.pane {
				t.Fatalf("large cover swipe right switched tab to %d, want %d", a.npPane, tc.pane)
			}

			// Short or vertical/diagonal swipes over the cover never switch tabs either.
			swipeTrackpad(tt, r.Center(), 40, 120, 6, 40)
			if a.npPane != tc.pane {
				t.Fatalf("diagonal swipe over cover switched tab to %d, want %d", a.npPane, tc.pane)
			}

			// Outside the cover, a horizontal swipe switches tabs and keeps the song.
			paneAt := ui.Point{X: tc.w - 120, Y: tc.h - 240}
			wantNext := paneStage
			if tc.pane == paneQueue {
				wantNext = paneWall
			}
			swipeTrackpad(tt, paneAt, 150, 0, 5, 100)
			if a.npPane != wantNext {
				t.Fatalf("swipe outside cover: pane %d, want %d", a.npPane, wantNext)
			}
			if id := a.pl.Current().ID; id != "2" {
				t.Errorf("tab swipe outside cover changed song to %v", id)
			}
		})
	}
}

// The cover wall allows free 2D panning across its region (and reports that
// region for unrailed touchpad input) while leaving its header, bar and
// comment drawer outside it.
func TestWallFreePanRegionAnd2DScroll(t *testing.T) {
	a, tt := wallApp(t, 300, 150)
	a.choosePane(paneLyrics)
	a.redraw()
	tt.Frame()
	if a.wallFreePanAt(600, 520) {
		t.Fatal("wallFreePanAt reported true on lyrics pane")
	}
	a.choosePane(paneWall)
	a.redraw()
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()

	// Inside the wall vs outside (song header, bottom bar, comment drawer).
	if !a.wallFreePanAt(600, 520) {
		t.Fatalf("wallFreePanAt(600, 520) = false, freeRect = %+v", a.wallState.freeRect)
	}
	if a.wallFreePanAt(600, 140) {
		t.Error("wallFreePanAt reported true over wallSong header")
	}
	if a.wallFreePanAt(600, 770) {
		t.Error("wallFreePanAt reported true over wallBar controls")
	}
	a.npComments = true
	if a.wallFreePanAt(1100, 520) {
		t.Error("wallFreePanAt reported true over open comment drawer")
	}
	a.npComments = false

	// One continuous gesture that starts horizontal and curves vertical+diagonal
	// pans freely on both axes without locking to either axis or switching tabs.
	at := ui.Point{X: 600, Y: 520}
	start := a.wallState.pan
	tt.SendScroll(at, ui.ScrollEvent{DX: 40, DY: 0, Precise: true, Phase: ui.ScrollBegan})
	tt.SendScroll(at, ui.ScrollEvent{DX: 30, DY: 35, Precise: true, Phase: ui.ScrollMoved})
	tt.SendScroll(at, ui.ScrollEvent{DX: -20, DY: 45, Precise: true, Phase: ui.ScrollMoved})
	tt.SendScroll(at, ui.ScrollEvent{Precise: true, Phase: ui.ScrollEnded})
	tt.Frame()
	if a.npPane != paneWall {
		t.Fatalf("free 2D wall pan switched pane to %d", a.npPane)
	}
	if a.wallState.pan.X == start.X || a.wallState.pan.Y == start.Y {
		t.Fatalf("free 2D wall pan stayed locked on an axis: start %+v, got %+v", start, a.wallState.pan)
	}

	// Direct unrailed callback (used on Windows production builds) pans freely
	// on both axes too.
	beforeDirect := a.wallState.pan
	if a.wallState.freePan == nil {
		t.Fatal("wallState.freePan is nil while on wall pane")
	}
	a.wallState.freePan(-35, 25)
	tt.Frame()
	if a.wallState.pan.X == beforeDirect.X || a.wallState.pan.Y == beforeDirect.Y {
		t.Fatalf("direct freePan did not move both axes: before %+v, got %+v", beforeDirect, a.wallState.pan)
	}
}

// DirectManipulation used to miss the wall and pan the wrong distance at non-default zoom.
func TestWallFreePanZoom(t *testing.T) {
	a, tt := wallApp(t, 300, 150)
	for _, zoom := range []float64{1.5, 0.8} {
		a.settings.UIZoom = zoom
		a.redraw()
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		r := a.wallState.freeRect
		top, bottom := float64(r.Y)*zoom, float64(r.Y+r.H)*zoom
		if a.wallFreePanAt(600, top-10) || !a.wallFreePanAt(600, top+10) ||
			!a.wallFreePanAt(600, bottom-10) || a.wallFreePanAt(600, bottom+10) {
			t.Fatalf("zoom %v: expected wall between %v and %v window DIPs", zoom, top, bottom)
		}
		a.npComments = true
		left := float64(r.W-npDrawerWidth(r.W)-16) * zoom
		if !a.wallFreePanAt(left-10, top+10) || a.wallFreePanAt(left+10, top+10) {
			t.Fatalf("zoom %v: expected comment drawer to start at %v", zoom, left)
		}
		a.npComments = false
		before := a.wallState.pan
		a.wallState.freePan(30*float32(zoom), 20*float32(zoom))
		if delta := subPoint(before, a.wallState.pan); delta != (ui.Point{X: 30, Y: 20}) {
			t.Fatalf("zoom %v: pan in content DIPs = %v", zoom, delta)
		}
	}
}

// An effects dialog used to pass new contacts and ongoing inertia to the wall behind it.
func TestWallFreePanDialog(t *testing.T) {
	a, tt := wallApp(t, 300, 150)
	a.openEffects()
	tt.Advance(time.Second)
	tt.Frame()
	if a.dialogsUp == 0 || a.wallFreePanAt(600, 450) {
		t.Fatal("effects dialog did not block wall input")
	}
	before := a.wallState.pan
	a.wallState.freePan(30, 20)
	if a.wallState.pan != before {
		t.Fatal("wall kept panning behind the effects dialog")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(time.Second)
	tt.Frame()
	if !a.wallFreePanAt(600, 450) {
		t.Fatal("wall stayed blocked after closing the effects dialog")
	}
}

// The remaining movement and momentum of a tab-switch swipe do not fling a
// newly mounted cover or pan a newly mounted cover wall under the pointer.
func TestNowPlayingTrackpadSwipeTailDoesNotTriggerNewPaneCoverOrWall(t *testing.T) {
	a, tt := npSwipeApp(t, 1200, 800)
	coverRect, ok := tt.Find("专辑封面")
	if !ok {
		t.Fatal("no cover")
	}
	coverCenter := coverRect.Center()

	// Move to stage, then swipe right right where the lyrics cover will appear,
	// continuing with strong tail movement and momentum in the same gesture.
	a.choosePane(paneStage)
	a.redraw()
	tt.Frame()
	tt.SendScroll(coverCenter, ui.ScrollEvent{DX: -25, Precise: true, Phase: ui.ScrollBegan})
	tt.Advance(16 * time.Millisecond)
	tt.SendScroll(coverCenter, ui.ScrollEvent{DX: -60, Precise: true, Phase: ui.ScrollMoved})
	tt.Frame()
	if a.npPane != paneLyrics {
		t.Fatalf("stage swipe right: pane %d, want %d", a.npPane, paneLyrics)
	}
	// Rest the fingers over the newly mounted cover without lifting them.
	tt.Advance(250 * time.Millisecond)
	for range 6 {
		tt.SendScroll(coverCenter, ui.ScrollEvent{DX: -55, Precise: true, Phase: ui.ScrollMoved})
		tt.Advance(16 * time.Millisecond)
	}
	tt.SendScroll(coverCenter, ui.ScrollEvent{Precise: true, Phase: ui.ScrollEnded})
	for range 4 {
		tt.SendScroll(coverCenter, ui.ScrollEvent{DX: -60, Precise: true, Momentum: true})
		tt.Advance(16 * time.Millisecond)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if id := a.pl.Current().ID; id != "2" {
		t.Fatalf("tab-switch tail flung the newly mounted cover to song %v", id)
	}
	if a.npPane != paneLyrics {
		t.Fatalf("tab-switch tail changed pane to %d", a.npPane)
	}

	// A fresh gesture over the cover still works immediately.
	swipeTrackpad(tt, coverCenter, coverRect.W*0.65, 0, 8, coverRect.W*0.4)
	tt.Advance(time.Second)
	tt.Frame()
	if id := a.pl.Current().ID; id != "3" {
		t.Fatalf("fresh swipe over cover after tab switch: playing %v, want 3", id)
	}

	// Now switch from queue into the wall while the pointer is in the lower
	// area where the wall mounts: the same gesture's tail must not pan the wall.
	a.choosePane(paneQueue)
	a.redraw()
	tt.Frame()
	wallAt := ui.Point{X: 800, Y: 560}
	tt.SendScroll(wallAt, ui.ScrollEvent{DX: 30, Precise: true, Phase: ui.ScrollBegan})
	tt.Advance(16 * time.Millisecond)
	tt.SendScroll(wallAt, ui.ScrollEvent{DX: 60, Precise: true, Phase: ui.ScrollMoved})
	tt.Frame()
	if a.npPane != paneWall {
		t.Fatalf("queue swipe left: pane %d, want %d", a.npPane, paneWall)
	}
	panBefore := a.wallState.pan
	tt.Advance(250 * time.Millisecond)
	for range 5 {
		tt.SendScroll(wallAt, ui.ScrollEvent{DX: 50, Precise: true, Phase: ui.ScrollMoved})
		tt.Advance(16 * time.Millisecond)
	}
	tt.SendScroll(wallAt, ui.ScrollEvent{Precise: true, Phase: ui.ScrollEnded})
	for range 4 {
		tt.SendScroll(wallAt, ui.ScrollEvent{DX: 40, Precise: true, Momentum: true})
		tt.Advance(16 * time.Millisecond)
	}
	tt.Frame()
	if a.wallState.pan != panBefore {
		t.Fatalf("tab-switch tail panned the newly mounted wall from %v to %v", panBefore, a.wallState.pan)
	}

	// A fresh swipe over the wall pans the wall and does NOT leave the wall tab.
	swipeTrackpad(tt, wallAt, 160, 0, 5, 0)
	if a.npPane != paneWall {
		t.Fatalf("wall pan left the wall tab for %d", a.npPane)
	}
	if a.wallState.pan == panBefore {
		t.Fatalf("fresh swipe over the wall did not pan it")
	}

	// Swiping over the song header above the wall leaves the wall back to queue.
	swipeTrackpad(tt, ui.Point{X: 600, Y: 140}, -150, 0, 5, -100)
	if a.npPane != paneQueue {
		t.Fatalf("swipe over wall header: pane %d, want %d", a.npPane, paneQueue)
	}
}

// Vertical scrolling with slight horizontal drift, non-precise mouse wheels,
// modifier scrolls, comment drawer scrolls and calm overlays do not switch tabs.
func TestNowPlayingTrackpadSwipeIgnoresVerticalWheelCommentsAndCalm(t *testing.T) {
	a, tt := npSwipeApp(t, 1200, 800)
	lyricsAt := ui.Point{X: 820, Y: 420}

	// Vertical scroll that drifts sideways mid-gesture stays locked vertical.
	tt.SendScroll(lyricsAt, ui.ScrollEvent{DX: 2, DY: 20, Precise: true, Phase: ui.ScrollBegan})
	tt.Advance(16 * time.Millisecond)
	for range 6 {
		tt.SendScroll(lyricsAt, ui.ScrollEvent{DX: 30, DY: 10, Precise: true, Phase: ui.ScrollMoved})
		tt.Advance(16 * time.Millisecond)
	}
	tt.SendScroll(lyricsAt, ui.ScrollEvent{Precise: true, Phase: ui.ScrollEnded})
	tt.Frame()
	if a.npPane != paneLyrics {
		t.Fatalf("vertical gesture with sideways drift switched to pane %d", a.npPane)
	}

	// Non-precise wheel and modifier-held trackpad scrolls are ignored.
	tt.SendScroll(lyricsAt, ui.ScrollEvent{DX: 180, Precise: false})
	tt.SendScroll(lyricsAt, ui.ScrollEvent{DX: 180, Precise: true, Mods: ui.Ctrl, Phase: ui.ScrollBegan})
	tt.Frame()
	if a.npPane != paneLyrics {
		t.Fatalf("non-precise or modified scroll switched to pane %d", a.npPane)
	}

	// Horizontal scroll inside the open comment drawer does not switch tabs.
	a.npComments = true
	a.redraw()
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	closeBtn, ok := tt.Find("收起评论")
	if !ok {
		t.Fatal("no comment drawer")
	}
	swipeTrackpad(tt, ui.Point{X: closeBtn.X - 80, Y: closeBtn.Y + 120}, 160, 0, 5, 100)
	if a.npPane != paneLyrics || !a.npComments {
		t.Fatalf("swipe over comment drawer left pane %d, comments %v", a.npPane, a.npComments)
	}
	a.npComments = false
	a.redraw()
	tt.Frame()

	// While Now Playing is calm, the first scroll wakes it instead of switching tabs.
	prevCursor := npCursor
	npCursor = func() mygo.Point { return mygo.Point{X: 820, Y: 420} }
	defer func() { npCursor = prevCursor }()
	a.settings.NpCalm = true
	a.redraw()
	tt.MoveTo(lyricsAt)
	tt.Advance(npCalmStill + time.Second)
	tt.Frame()
	if !a.more.npCalm.calm {
		t.Fatal("Now Playing did not grow calm")
	}
	swipeTrackpad(tt, lyricsAt, 160, 0, 5, 100)
	if a.npPane != paneLyrics {
		t.Fatalf("scroll while calm switched tab to %d", a.npPane)
	}
	if a.more.npCalm.calm {
		t.Errorf("scroll while calm did not wake Now Playing")
	}
	// A fresh swipe once awake switches tabs normally.
	swipeTrackpad(tt, lyricsAt, 160, 0, 5, 100)
	if a.npPane != paneStage {
		t.Fatalf("swipe after waking calm: pane %d, want %d", a.npPane, paneStage)
	}
}
