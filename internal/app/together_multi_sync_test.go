package app

import (
	"testing"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/together"
)

// Share used to keep both the old position and pause when joining on the same song.
func TestTogetherMultiSameSongSync(t *testing.T) {
	for _, fresh := range []bool{true, false} {
		a := newTestApp()
		a.pl.Cue([]music.Track{privateSong("1", "一")})
		a.pl.Seek(4 * time.Second)
		a.together.in, a.together.multi = true, true
		f := &together.MultiFollow{Play: music.MultiRoomSong{Song: "1"}, Position: 45 * time.Second, ListChanged: true, ForceSync: !fresh}
		a.togetherMultiFollow(0, f, fresh)
		if !a.pl.Playing() || a.pl.Position() != f.Position {
			t.Fatalf("fresh=%v: playing=%v position=%v", fresh, a.pl.Playing(), a.pl.Position())
		}
		a.together.mlocalPaused = true
		a.pl.SetPlaying(false)
		f.Position, f.ForceSync = 50*time.Second, true
		a.togetherMultiFollow(0, f, false)
		if a.pl.Playing() || a.pl.Position() != 45*time.Second {
			t.Fatal("force sync overrode a local pause")
		}
	}
}

// Details may arrive out of order, partially, or after leaving and rejoining.
func TestTogetherMultiDetailsOrderAndRetry(t *testing.T) {
	a := newTestApp()
	tr1, tr2, tr3 := privateSong("1", "一"), privateSong("2", "二"), privateSong("3", "三")
	a.pl.Cue([]music.Track{tr1})
	a.pl.Hold(time.Second)
	s := &a.together
	s.in, s.multi, s.fresh = true, true, true
	old := &together.MultiFollow{Play: music.MultiRoomSong{Song: "3"}, Version: 1}
	latest := &together.MultiFollow{Play: music.MultiRoomSong{Song: "2"}, Next: []music.MultiRoomSong{{Song: "3"}}, Version: 2, ListChanged: true}
	s.mpending, s.mresolving, s.mtracks = latest, true, map[string]music.Track{}
	ids := []string{"2", "3"}
	a.togetherMultiResolved(0, old, ids, []music.Track{tr3})
	a.togetherMultiResolved(-1, latest, ids, []music.Track{tr2, tr3})
	if !s.mresolving || len(s.mtracks) != 0 {
		t.Fatal("obsolete response changed active lookup")
	}
	a.togetherMultiResolved(0, latest, ids, []music.Track{tr3})
	if s.mresolving || s.mpending == nil || !s.fresh || a.pl.Current().ID != "1" {
		t.Fatal("partial response skipped to a queued song or lost retry")
	}
	// The current song becomes available from the local cache. No new snapshot arrives.
	s.mtracks["2"] = tr2
	a.togetherMultiPolled(0, nil, nil, together.MultiRoom{}, false, false)
	if s.mpending != nil || s.fresh || s.mcur.Song != "2" || a.pl.Current().ID != "2" || len(a.pl.Queue()) != 2 {
		t.Fatal("unchanged heartbeat did not recover pending playback")
	}
	a.togetherMultiFollow(0, old, false)
	if a.pl.Current().ID != "2" {
		t.Fatal("older snapshot replaced latest playback")
	}
}

// Even an unchanged server snapshot must correct a local clock that fell behind.
func TestTogetherMultiLocalDrift(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]music.Track{privateSong("1", "一")})
	now := time.Unix(1700000000, 0)
	api := &stubMultiAPI{state: music.MultiRoomState{Room: &music.MultiRoom{ID: "r"}, Playback: &music.MultiRoomPlayback{Play: &music.MultiRoomSong{Song: "1"}, PlayedMS: 20000}}}
	s := &a.together
	s.in, s.multi = true, true
	s.ms = together.NewMulti(api, "me", func() time.Time { return now })
	room, _, _, err := s.ms.Restore()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		from, want time.Duration
		paused     bool
	}{{16, 20, false}, {23, 23, false}, {30, 20, false}, {11, 11, true}} {
		a.pl.Hold(tc.from * time.Second)
		s.mlocalPaused = tc.paused
		a.togetherMultiPolled(0, nil, nil, room, true, false)
		if a.pl.Position() != tc.want*time.Second {
			t.Fatalf("from %v paused=%v got %v", tc.from, tc.paused, a.pl.Position())
		}
	}
}

// Picking a queued song in the wall never promotes or skips, even for the host.
func TestTogetherMultiWallClickNeverAutoTopsOrSwitches(t *testing.T) {
	for _, isHost := range []bool{true, false} {
		a, tt := wallApp(t, 6, 0)
		me := "2"
		if isHost {
			me = "1"
		}
		a.profile = &music.Account{ID: me}
		s := &a.together
		s.in, s.multi = true, true
		api := &stubMultiAPI{
			state: music.MultiRoomState{Room: &music.MultiRoom{ID: "r"}},
			opRes: music.MultiSongOpResult{OK: true},
		}
		s.ms = together.NewMulti(api, me, time.Now)
		if _, _, _, err := s.ms.Restore(); err != nil {
			t.Fatal(err)
		}
		s.mroom = together.MultiRoom{
			ID: "r", Creator: "1",
			Permission: music.MultiRoomPermission{SwitchSong: true, TopSong: true, AddSong: true},
		}
		s.mcur = music.MultiRoomSong{Song: "1", BizID: "b1"}
		s.mqueue = []music.MultiRoomSong{{Song: "2", BizID: "b2"}, {Song: "3", BizID: "b3"}}
		a.redraw()
		tt.Frame()
		if err := tt.Click("歌002"); err != nil {
			t.Fatalf("host=%v: click wall cover: %v", isHost, err)
		}
		tt.Frame()
		if s.busy != "" || a.pl.Current().Name != "歌000" {
			t.Fatalf("host=%v: wall click changed state: busy=%q cur=%s", isHost, s.busy, a.pl.Current().Name)
		}
		api.mu.Lock()
		gotOps := len(api.ops)
		api.mu.Unlock()
		if gotOps != 0 {
			t.Fatalf("host=%v: wall click sent ops: %+v", isHost, api.ops)
		}
	}
}
