package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/picture"
)

func deckCardsTestApp() *app {
	a := newTestApp()
	accentHome(a)
	a.settings.DeckStyle = deckStyleCards
	a.profile = &music.Account{ID: "1", Name: "听众"}
	cover := func(url string, c [2]string) {
		img := deckLookCover(s.Hex(c[0]), s.Hex(c[1]))
		art := &artwork{
			bmp:      ui.NewBitmap(img),
			backdrop: ui.NewBitmap(img),
			tint:     s.Hex(c[0]),
			palette:  []s.Color{s.Hex(c[0]).Mix(s.Hex(c[1]), 0.4)},
			light:    meanLight(img),
			used:     time.Now(),
			size:     1,
		}
		for _, px := range []int{120, 160, 200, 240, 300, 400, 600} {
			a.art.add(picture.Sized(url, px), art)
			a.art.add(picture.Sized(url, px)+"#backdrop", art)
		}
	}
	cover("daily-0", [2]string{"#c8445a", "#f2a6b4"})
	cover("style-0", [2]string{"#2f7a4a", "#9fd3a8"})
	cover("style-1", [2]string{"#265c78", "#8ec5d6"})
	cover("style-2", [2]string{"#a36a2d", "#e8c48e"})
	cover("radar-0", [2]string{"#1f56c0", "#7fa8e8"})
	cover("radar-1", [2]string{"#6944a8", "#bfa4e8"})
	cover("radar-2", [2]string{"#2b7a78", "#8fd4cf"})
	cover("radar-3", [2]string{"#b55239", "#eba68d"})
	cover("week-0", [2]string{"#96565b", "#e8b49a"})
	cover("rec-0", [2]string{"#5a6b82", "#b9c8dc"})
	cover("rec-1", [2]string{"#8a5a34", "#e3c099"})
	cover("rec-2", [2]string{"#4d6591", "#a9bddb"})
	cover("rec-3", [2]string{"#5b7a5e", "#b8d4ba"})
	cover("rec-4", [2]string{"#7a5488", "#cfb5d9"})
	a.daily = []music.Track{
		fixtureTrack(1, music.Track{Name: "Nego_tiator", Duration: 200000, Artists: []music.Artist{{Name: "Nego_tiator"}}, Album: music.Album{ImageURL: "daily-0"}}),
		fixtureTrack(2, music.Track{Name: "ごめんなさいが言えなくて", Duration: 200000, Artists: []music.Artist{{Name: "Silent Siren"}}, Album: music.Album{ImageURL: "style-1"}}),
		fixtureTrack(3, music.Track{Name: "Star Anthem", Duration: 200000, Artists: []music.Artist{{Name: "nuphory"}}, Album: music.Album{ImageURL: "radar-0"}}),
	}
	a.style.songs = music.StyleSongs{
		Picked: music.StyleCategory{ID: "1000", Tags: []music.StyleTag{{ID: "1", Name: "电子 · ACG", Category: "0"}}},
		Tracks: []music.Track{
			fixtureTrack(101, music.Track{Name: "WHITE OUT", Duration: 200000, Artists: []music.Artist{{Name: "oiko"}}, Album: music.Album{ImageURL: "style-0"}}),
			fixtureTrack(102, music.Track{Name: "Electric Dawn", Duration: 200000, Artists: []music.Artist{{Name: "Sakuzyo"}}, Album: music.Album{ImageURL: "style-1"}}),
			fixtureTrack(103, music.Track{Name: "Neon Horizon", Duration: 200000, Artists: []music.Artist{{Name: "Mili"}}, Album: music.Album{ImageURL: "style-2"}}),
		},
	}
	a.style.loaded = true
	a.radar.lists = map[string]music.Playlist{
		radars[0].id: {ID: radars[0].id, Name: "从《Rotaeno》听起|私人雷达", ImageURL: "radar-0"},
		radars[1].id: {ID: radars[1].id, Name: "时光雷达", ImageURL: "radar-1"},
		radars[2].id: {ID: radars[2].id, Name: "新歌雷达", ImageURL: "radar-2"},
		radars[3].id: {ID: radars[3].id, Name: "宝藏雷达", ImageURL: "radar-3"},
	}
	a.recPlaylists = []music.Playlist{
		{ID: "201", Name: "深夜写代码时的纯音乐", ImageURL: "rec-0", PlayCount: 1280000},
		{ID: "202", Name: "日系电子与独立流行", ImageURL: "rec-1", PlayCount: 540000},
		{ID: "203", Name: "通勤路上的轻快节拍", ImageURL: "rec-2", PlayCount: 890000},
		{ID: "204", Name: "雨天窗边的爵士与灵魂", ImageURL: "rec-3", PlayCount: 310000},
		{ID: "205", Name: "高能音游精选合集", ImageURL: "rec-4", PlayCount: 2150000},
	}
	now := time.Now()
	withPlays(a,
		playAt(fixtureTrack(301, music.Track{Name: "常听曲目", Duration: 200000, Album: music.Album{ImageURL: "week-0"}}), now.Add(-time.Hour), 1200, ""),
		playAt(fixtureTrack(302, music.Track{Name: "常听曲目 2", Duration: 200000, Album: music.Album{ImageURL: "week-0"}}), now.Add(-26*time.Hour), 2400, ""),
		playAt(fixtureTrack(303, music.Track{Name: "常听曲目 3", Duration: 200000, Album: music.Album{ImageURL: "week-0"}}), now.Add(-50*time.Hour), 1800, ""),
	)
	return a
}

// The on-page edit button in cards mode opens the content editor popover and
// lets the listener remove and re-add home cards, then close with Escape.
func TestDeckCardsEditPopover(t *testing.T) {
	a := deckCardsTestApp()
	tt := ui.NewTester(a.view, 1280, 780)
	defer tt.Close()
	tt.Advance(time.Second)
	tt.Frame()

	if err := tt.Click("编辑首页卡片"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !a.deck.editing {
		t.Fatal("edit popover did not open")
	}
	if err := tt.Click("删除 私人 FM"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if !slices.Contains(a.settings.DeckOff, "fm") || slices.Contains(a.deckPages(), deckFM) {
		t.Fatalf("expected fm removed, DeckOff=%v", a.settings.DeckOff)
	}
	if err := tt.Click("添加 私人 FM"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if slices.Contains(a.settings.DeckOff, "fm") || !slices.Contains(a.deckPages(), deckFM) {
		t.Fatalf("expected fm restored, DeckOff=%v", a.settings.DeckOff)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	if a.deck.editing {
		t.Fatal("Escape did not close the edit popover")
	}
}

// Removing the only card with data used to take the editor away with it.
func TestDeckCardsRestoreLastVisible(t *testing.T) {
	a := deckCardsTestApp()
	withPlays(a)
	a.settings.DeckOff = []string{"fm", "radar", "style"}
	tt := ui.NewTester(a.view, 1080, 720)
	defer tt.Close()
	if err := chooseItem(tt, "编辑首页卡片", "删除 每日推荐"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if len(a.deckPages()) != 0 || !a.deck.editing {
		t.Fatal("expected an empty deck with the editor still open")
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if a.deck.editing {
		t.Fatal("the editor disappeared without handling Escape")
	}
	if err := chooseItem(tt, "编辑首页卡片", "添加 每日推荐"); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(a.deckPages(), deckDaily) {
		t.Fatal("could not restore the daily card")
	}
}

// Pausing and resuming on the radar card used to restart the first song.
func TestDeckCardsRadarPause(t *testing.T) {
	a := deckCardsTestApp()
	tracks := []music.Track{missing(t, -11), missing(t, -22)}
	ref := accountRef(radars[0].id)
	a.playlists[ref] = &music.Playlist{ID: ref.ID, Tracks: tracks}
	a.pl.PlayQueue(tracks, 1)
	tt := ui.NewTester(a.view, 1280, 780)
	defer tt.Close()
	settle(tt)
	card, ok := tt.Find("私人雷达")
	if !ok {
		t.Fatal("no radar card")
	}
	// Its transport is at the bottom right of the square artwork.
	p := ui.Point{X: card.X + card.W - 28, Y: card.Y + card.W - 28}
	tt.MoveTo(p)
	for _, playing := range []bool{false, true} {
		settle(tt)
		tt.ClickAt(p)
		if a.pl.Playing() != playing || playsNow(a) != -22 {
			t.Fatalf("playing=%v, song=%d, want playing=%v on the second song", a.pl.Playing(), playsNow(a), playing)
		}
	}
}

// The weekly card follows ledger and service updates, and opens the week it shows.
func TestDeckCardsWeek(t *testing.T) {
	start := weekStartOf(time.Now())
	past := start.AddDate(0, 0, -7)
	for _, current := range []bool{false, true} {
		a := deckCardsTestApp()
		withPlays(a, playAt(song(1, "last week"), past, 120, ""))
		a.listen.syncing = true
		a.week = weekState{tab: weekTabAll}
		tt := ui.NewTester(a.view, 1280, 780)
		defer tt.Close()
		settle(tt)
		want := weekState{tab: weekTabPast, pick: past.Unix()}
		if !tt.HasText(weekLength(120)) || !tt.HasText("上周听歌") {
			t.Fatal("missing last week's listening time")
		}
		if current {
			want = weekState{tab: weekTabNow}
			a.listen.plays = append(a.listen.plays, playAt(song(2, "this week"), start, 180, "phone"))
			a.listen.gen++
			a.listen.netLoading = true
			a.redraw()
			settle(tt)
			if !tt.HasText(weekLength(180)) || !tt.HasText("本周听歌") {
				t.Fatal("the first play of the week did not replace last week's total")
			}
			a.gotNetWeek(start, [7]int{12}, true, nil)
			a.redraw()
			settle(tt)
			if !tt.HasText(weekLength(720)) {
				t.Fatal("the card did not update when the service answered")
			}
		}
		if err := tt.Click("听歌周报"); err != nil {
			t.Fatal(err)
		}
		if a.route.page != pageWeek || a.week != want {
			t.Fatalf("opened page %v, week %+v, want weekly report %+v", a.route.page, a.week, want)
		}
	}
}

// The weekly card used the ledger's stale unavailability even after a recheck.
func TestDeckCardsWeekPrivileges(t *testing.T) {
	a := deckCardsTestApp()
	first := missing(t, -1)
	other := fixtureTrack(302, music.Track{Unavailable: true})
	now := time.Now()
	withPlays(a, playAt(first, now, 120, ""), playAt(first, now, 120, ""), playAt(other, now, 60, ""))
	a.privKnown = map[music.Ref]playbackHint{other.Ref(): {}}
	a.flatDeckItemOf(deckWeek).play()
	q := a.pl.Queue()
	if len(q) != 2 || q[1].Ref() != other.Ref() || q[1].Unavailable {
		t.Fatal("the queue did not include the newly playable song as available")
	}
}

// Disabling motion stops a turning record without taking away the style picker.
func TestDeckCardsReducedMotion(t *testing.T) {
	a := deckCardsTestApp()
	a.style.cats = []music.StyleCategory{a.style.songs.Picked}
	tt := ui.NewTester(a.view, 1280, 780)
	defer tt.Close()
	for _, level := range []string{"full", "lite", "off", "system"} {
		a.settings.Motion = level
		tt.SetReduceMotion(level == "system")
		a.redraw()
		settle(tt)
		r, ok := tt.Find("每日推荐")
		if !ok {
			t.Fatal("no daily card")
		}
		tt.MoveTo(r.Center())
		settle(tt)
		if (a.dailySpin.speed > 0) != (level == "full") {
			t.Fatalf("motion %s, record speed %v", level, a.dailySpin.speed)
		}
		tt.MoveTo(ui.Point{})
	}
	r, ok := tt.Find("风格推荐")
	if !ok {
		t.Fatal("no style card")
	}
	tt.MoveTo(r.Center())
	settle(tt)
	if err := tt.Click("换风格"); err != nil {
		t.Fatal(err)
	}
	if !a.style.open {
		t.Fatal("reduced motion prevented changing styles")
	}
}

// Settings defaults to cards for new or upgraded profiles and persists switching
// back to the flip calendar.
func TestDeckStyleSettingPersistence(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(path, []byte(`{"volume":0.5}`), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded := loadSettingsFrom(path)
	if loaded.DeckStyle != deckStyleCards {
		t.Fatalf("upgraded profile DeckStyle = %q, want %q", loaded.DeckStyle, deckStyleCards)
	}
	loaded.DeckStyle = deckStyleCalendar
	if err := loaded.save(); err != nil {
		t.Fatal(err)
	}
	again := loadSettingsFrom(path)
	if again.DeckStyle != deckStyleCalendar {
		t.Fatalf("saved calendar DeckStyle = %q, want %q", again.DeckStyle, deckStyleCalendar)
	}
}

// The flat animated cards must not keep requesting frames while the home page
// sits idle.
func TestDeckCardsIdleFrames(t *testing.T) {
	for _, dark := range []bool{false, true} {
		a := deckCardsTestApp()
		tt := ui.NewTester(a.view, 1280, 780)
		tt.SetDark(dark)
		tt.Advance(2 * time.Second)
		tt.Frame()
		pending := tt.FrameRequested()
		tt.Close()
		if pending {
			t.Fatalf("cards mode kept requesting frames while idle (dark=%v)", dark)
		}
	}
}

// Opening daily, weekly report or FM from the home cards must not start a
// cover flight (their pages have no header cover to land on), and returning
// from a page without a skeleton must not replay home card entrance fades.
func TestDeckCardsNoStrayCoverFlightAndNoRefade(t *testing.T) {
	a := deckCardsTestApp()
	a.sawSkeleton()
	tt := ui.NewTester(a.view, 1280, 780)
	defer tt.Close()
	settle(tt)

	for _, tc := range []struct {
		label string
		page  pageKind
	}{
		{"每日推荐", pageDaily},
		{"听歌周报", pageWeek},
		{"私人 FM", pageFM},
	} {
		if err := tt.Click(tc.label); err != nil {
			t.Fatalf("click %s: %v", tc.label, err)
		}
		tt.Frame()
		if a.route.page != tc.page {
			t.Fatalf("clicked %s: route=%v, want %v", tc.label, a.route.page, tc.page)
		}
		if a.flight.url != "" || a.flight.n != 0 {
			t.Fatalf("opening %s started a stray cover flight: %+v", tc.label, a.flight)
		}
		if a.mk.hasSkeleton && a.mk.skeleton == (route{page: pageHome}) {
			t.Fatalf("opening %s left home skeleton state active", tc.label)
		}
		tt.Advance(400 * time.Millisecond)
		tt.Frame()
		a.back()
		a.redraw()
		tt.Frame()
		if a.route.page != pageHome {
			t.Fatalf("back from %s did not return home: %v", tc.label, a.route.page)
		}
		if a.flight.url != "" || a.flight.n != 0 {
			t.Fatalf("backing out of %s started a stray cover flight: %+v", tc.label, a.flight)
		}
		if a.mk.hasSkeleton {
			t.Fatalf("returning from %s re-enabled skeleton card entrance", tc.label)
		}
		settle(tt)
	}
}

// Returning from 私人雷达 opened via the top deck card must fly back to the top
// card's inner cover rather than being hijacked by the lower radar section.
func TestDeckCardsRadarReturnTargetsTopCard(t *testing.T) {
	a := deckCardsTestApp()
	a.settings.HomeOrder = []string{"radar", "daily", "charts", "playlists"}
	ref := accountRef(radars[0].id)
	a.playlists[ref] = &music.Playlist{
		ID:       ref.ID,
		Name:     "从《Rotaeno》听起|私人雷达",
		ImageURL: "radar-0",
		Tracks:   []music.Track{fixtureTrack(11, music.Track{Name: "Rotaeno", Duration: 180000, Album: music.Album{ImageURL: "radar-0"}})},
	}
	tt := ui.NewTester(a.view, 1280, 960)
	defer tt.Close()
	settle(tt)

	topCard, ok := tt.Find("私人雷达")
	if !ok {
		t.Fatal("missing top 私人雷达 card")
	}
	tt.ClickAt(topCard.Center())
	tt.Frame()
	if a.route.page != pagePlaylist || a.route.ref != ref {
		t.Fatalf("did not open radar playlist: %+v", a.route)
	}
	if a.flight.url != "radar-0" || a.flight.tag != "deck-radar" {
		t.Fatalf("unexpected forward flight: %+v", a.flight)
	}
	if a.flight.from.W >= topCard.W {
		t.Fatalf("forward flight used outer card (%v) instead of inner cover inside %v", a.flight.from, topCard)
	}
	settle(tt)

	a.back()
	a.redraw()
	tt.Frame()
	tt.Frame()
	if !a.flight.back || a.flight.tag != "deck-radar" || !a.flight.to.Valid() {
		t.Fatalf("expected return flight to top radar card, got %+v", a.flight)
	}
	land := a.flight.to.LayoutBounds()
	if land.Y < topCard.Y || land.Y+land.H > topCard.Y+topCard.H || land.W >= topCard.W {
		t.Fatalf("return flight landed at %v, outside top radar card %v", land, topCard)
	}
	settle(tt)
	if a.flight.url != "" {
		t.Fatalf("return flight did not finish: %+v", a.flight)
	}

	// Opening 私人雷达 from the lower radar section must fly back to that lower
	// card rather than the top deck card.
	var lowerCard ui.Rect
	for _, n := range tt.AccessAll() {
		if n.Role == ui.RoleButton && n.Name == "私人雷达" && n.Bounds.Y > topCard.Y+topCard.H {
			lowerCard = n.Bounds
			break
		}
	}
	if lowerCard.W == 0 {
		t.Fatal("missing lower radar section 私人雷达 card")
	}
	tt.ClickAt(lowerCard.Center())
	tt.Frame()
	if a.route.page != pagePlaylist || a.flight.tag != "" {
		t.Fatalf("unexpected lower radar forward flight: route=%+v flight=%+v", a.route, a.flight)
	}
	settle(tt)
	a.back()
	a.redraw()
	tt.Frame()
	tt.Frame()
	if !a.flight.back || a.flight.tag != "" || !a.flight.to.Valid() {
		t.Fatalf("expected return flight to lower radar card, got %+v", a.flight)
	}
	lowerLand := a.flight.to.LayoutBounds()
	if lowerLand.Y < lowerCard.Y || lowerLand.Y+lowerLand.H > lowerCard.Y+lowerCard.H {
		t.Fatalf("lower radar return landed at %v, outside lower card %v", lowerLand, lowerCard)
	}
	settle(tt)
}

// Returning from 风格推荐 opened via the top deck card flies back to the front
// cover inside the card, even after the picked style changes on the page.
func TestDeckCardsStyleReturnTargetsFrontCover(t *testing.T) {
	a := deckCardsTestApp()
	tt := ui.NewTester(a.view, 1280, 780)
	defer tt.Close()
	settle(tt)

	card, ok := tt.Find("风格推荐")
	if !ok {
		t.Fatal("missing 风格推荐 card")
	}
	tt.ClickAt(card.Center())
	tt.Frame()
	if a.route.page != pageStyle {
		t.Fatalf("did not open style page: %+v", a.route)
	}
	if a.flight.url != "style-0" || a.flight.tag != "deck-style" {
		t.Fatalf("unexpected style forward flight: %+v", a.flight)
	}
	settle(tt)

	// Switch the style's first cover before returning.
	a.style.songs.Tracks[0].Album.ImageURL = "style-1"
	a.redraw()
	tt.Frame()

	a.back()
	a.redraw()
	tt.Frame()
	tt.Frame()
	if !a.flight.back || a.flight.url != "style-1" || a.flight.tag != "deck-style" || !a.flight.to.Valid() {
		t.Fatalf("expected return flight to updated style cover, got %+v", a.flight)
	}
	land := a.flight.to.LayoutBounds()
	if land.Y < card.Y || land.Y+land.H > card.Y+card.H || land.W >= card.W {
		t.Fatalf("style return flight landed at %v, outside card %v", land, card)
	}
	settle(tt)
}

// TestDeckCardsLookFrames saves rest, hover, 1080px, and edit-popover frames
// into NM_FRAMES for visual inspection.
func TestDeckCardsLookFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to a directory to save frames")
	}
	for _, dark := range []bool{false, true} {
		a := deckCardsTestApp()
		tt := ui.NewTester(a.view, 1360, 780)
		tt.SetDark(dark)
		tt.Advance(2 * time.Second)
		theme := "light"
		if dark {
			theme = "dark"
		}
		save := func(name string) {
			tt.Frame()
			f, err := os.Create(filepath.Join(dir, fmt.Sprintf("deck-cards-%s%s.png", theme, name)))
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(f, tt.Image())
			f.Close()
			if err != nil {
				t.Fatal(err)
			}
		}
		save("")
		if r, ok := tt.Find("每日推荐"); ok {
			tt.MoveTo(r.Center())
			tt.Advance(800 * time.Millisecond)
			save("-hover-daily")
		}
		if err := tt.Click("编辑首页卡片"); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		save("-edit")
		tt.Close()
	}

	// Standard 1080x720 window with 5 cards and with 4 cards.
	for _, off := range [][]string{nil, {"fm"}} {
		a := deckCardsTestApp()
		a.settings.DeckOff = off
		tt := ui.NewTester(a.view, 1080, 720)
		tt.Advance(2 * time.Second)
		tt.Frame()
		tag := "5"
		if len(off) > 0 {
			tag = "4"
		}
		f, err := os.Create(filepath.Join(dir, fmt.Sprintf("deck-cards-1080-%s.png", tag)))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, tt.Image())
		f.Close()
		tt.Close()
		if err != nil {
			t.Fatal(err)
		}
	}

	// Mid-flight return from 私人雷达 (must land on top card center, not lower radar section)
	// and enter/return of 听歌周报 (no floating cover flash).
	{
		a := deckCardsTestApp()
		a.settings.HomeOrder = []string{"radar", "daily", "charts", "playlists"}
		ref := accountRef(radars[0].id)
		a.playlists[ref] = &music.Playlist{
			ID:       ref.ID,
			Name:     "从《Rotaeno》听起|私人雷达",
			ImageURL: "radar-0",
			Tracks:   []music.Track{fixtureTrack(11, music.Track{Name: "Rotaeno", Duration: 180000, Album: music.Album{ImageURL: "radar-0"}})},
		}
		tt := ui.NewTester(a.view, 1280, 860)
		settle(tt)
		saveAt := func(name string) {
			f, err := os.Create(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(f, tt.Image())
			f.Close()
			if err != nil {
				t.Fatal(err)
			}
		}
		if r, ok := tt.Find("私人雷达"); ok {
			tt.ClickAt(r.Center())
			settle(tt)
			a.back()
			a.redraw()
			tt.Frame()
			tt.Frame()
			tt.Advance(180 * time.Millisecond)
			tt.Frame()
			saveAt("deck-radar-return-mid.png")
			settle(tt)
			saveAt("deck-radar-return-end.png")
		}
		if err := tt.Click("听歌周报"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Advance(100 * time.Millisecond)
		tt.Frame()
		saveAt("deck-week-enter-mid.png")
		tt.Close()
	}
}
