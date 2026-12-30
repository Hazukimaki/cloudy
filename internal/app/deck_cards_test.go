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
}
