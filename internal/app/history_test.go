package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// The side buttons of a mouse go back and forward between pages.
func TestBackAndForward(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.playlists[neteaseRef(42)] = new(fixtureList(music.Playlist{ID: "42", Name: "飙升榜", Tracks: []music.Track{namedSong(1, "一张相片")}}))
	tt := ui.NewTester(a.view, 1200, 800)
	charts, list := route{page: pageCharts}, route{page: pagePlaylist, ref: neteaseRef(42)}
	a.open(charts)
	a.open(list)
	a.redraw()
	tt.Frame()

	tt.Key(0, ui.KeyBack)
	tt.Frame()
	if a.route != charts {
		t.Fatalf("back went to %+v", a.route)
	}
	tt.Key(0, ui.KeyForward)
	tt.Frame()
	if a.route != list {
		t.Fatalf("forward went to %+v", a.route)
	}

	// Back used to close Now Playing along with its comment drawer.
	a.pl.Cue([]music.Track{namedSong(1, "一张相片")})
	a.nowPlaying = true
	a.redraw()
	settle(tt)
	if err := tt.Click("评论"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !a.npComments {
		t.Fatal("comments did not open")
	}
	tt.Key(0, ui.KeyBack)
	settle(tt)
	if a.npComments || !a.nowPlaying || a.route != list {
		t.Fatalf("back with comments open: comments %v, player %v, page %+v", a.npComments, a.nowPlaying, a.route)
	}

	// The next press closes Now Playing before leaving the page under it.
	tt.Key(0, ui.KeyBack)
	tt.Frame()
	if a.nowPlaying || a.route != list {
		t.Fatalf("back with Now Playing open: open %v, page %+v", a.nowPlaying, a.route)
	}

	// A new page leaves nothing to go forward to.
	tt.Key(0, ui.KeyBack)
	tt.Frame()
	a.open(route{page: pageHome})
	a.redraw()
	tt.Key(0, ui.KeyForward)
	tt.Frame()
	if a.route != (route{page: pageHome}) {
		t.Fatalf("forward after a new page went to %+v", a.route)
	}
}
