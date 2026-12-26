package app

import (
	"errors"
	"testing"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/together"
)

func redHeartRoom(t *testing.T) (*app, *stubMultiAPI, music.Track) {
	t.Helper()
	old := heartsPath
	heartsPath = func() (string, error) { return "", errors.New("no disk") }
	t.Cleanup(func() { heartsPath = old })
	a := newTestApp()
	a.profile = &music.Account{ID: "1"}
	tr := privateSong("300", "current")
	a.pl.Cue([]music.Track{tr})
	r := &a.together
	r.in, r.multi = true, true
	r.mcur = music.MultiRoomSong{Song: tr.ID, BizID: "first"}
	r.mtracks = map[string]music.Track{tr.ID: tr}
	cur := r.mcur
	api := &stubMultiAPI{state: music.MultiRoomState{Room: &music.MultiRoom{ID: "r"}, Playback: &music.MultiRoomPlayback{Play: &cur}}, operated: make(chan music.MultiSongOp, 4), opRes: music.MultiSongOpResult{OK: true}}
	r.ms = together.NewMulti(api, "1", time.Now)
	room, _, ok, err := r.ms.Restore()
	if !ok || err != nil {
		t.Fatal("restore", err)
	}
	r.mroom = room
	return a, api, tr
}

// Drive the single-track edit through its debounce boundary without a network request.
func pendingHeart(a *app, tr music.Track) {
	a.editLike(&tr)
	e := a.likeEdits[tr.Ref()]
	e.timer.Stop()
	e.timer = nil
	e.busy = true
}

// Only a confirmed personal save publishes activity; even a refused activity counts as one attempt.
func TestTogetherRedHeart(t *testing.T) {
	for _, success := range []bool{true, false} {
		a, api, tr := redHeartRoom(t)
		api.opRes = music.MultiSongOpResult{OK: success, Message: "room refused"}
		id := tr.Ref()
		a.toast = "personal"
		check := func(biz string) {
			t.Helper()
			select {
			case op := <-api.operated:
				if op != (music.MultiSongOp{Type: music.MultiOpRedHeart, Song: id.ID, BizID: biz}) {
					t.Fatalf("wrong operation: %+v", op)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("missing activity", biz)
			}
			if !a.liked[id] || a.toast != "personal" || a.together.busy != "" {
				t.Fatal("room activity affected personal save or controls")
			}
		}
		pendingHeart(a, tr)
		if a.together.mredHeart != "" {
			t.Fatal("reported optimistic heart")
		}
		a.likeAnswered(a.accountGen, id, true, nil)
		check("first")
		for _, like := range []bool{false, true, false} {
			pendingHeart(a, tr)
			a.likeAnswered(a.accountGen, id, like, nil)
		}
		next := music.MultiRoomSong{Song: id.ID, BizID: "second"}
		api.beat.Playback = &music.MultiRoomPlayback{Play: &next}
		f, err := a.together.ms.Poll()
		if err != nil || f == nil {
			t.Fatal("second entry", err)
		}
		a.together.mlocalPaused = true
		a.togetherMultiPlay(f, false)
		pendingHeart(a, tr)
		a.likeAnswered(a.accountGen, id, true, nil)
		check("second")
	}
}

// A failed, reversed, stale, detached or preview save must never schedule room activity.
func TestTogetherRedHeartGuards(t *testing.T) {
	for _, tc := range []string{"failed", "unlike", "other song", "other source", "cancel", "account", "profile", "leave", "rejoin", "switch", "same song new request", "missing request", "preview", "unavailable", "detached", "joined late", "already confirmed", "two person"} {
		t.Run(tc, func(t *testing.T) {
			a, _, tr := redHeartRoom(t)
			r := &a.together
			switch tc {
			case "unlike":
				a.setLiked(tr.Ref(), true)
			case "other song":
				tr.ID = "301"
			case "other source":
				tr.Source = "elsewhere"
			case "joined late":
				r.in = false
			}
			gen := a.accountGen
			pendingHeart(a, tr)
			var err error
			switch tc {
			case "failed":
				err = errors.New("personal refusal")
			case "cancel":
				a.editLike(&tr)
			case "account":
				a.accountGen++
			case "profile":
				a.profile = &music.Account{ID: "2"}
			case "leave":
				r.in = false
			case "rejoin":
				r.gen++
			case "switch":
				r.mcur.Song = "301"
			case "same song new request":
				r.mcur.BizID = "second"
			case "missing request":
				r.mcur.BizID = " "
			case "preview":
				a.pl.Current().Badges = []string{music.BadgePreview}
			case "unavailable":
				a.pl.Current().Unavailable = true
			case "detached":
				a.pl.Cue([]music.Track{privateSong("301", "local")})
			case "joined late":
				r.in = true
			case "already confirmed":
				a.likeEdits[tr.Ref()].confirmed = true
			case "two person":
				r.multi = false
			}
			a.likeAnswered(gen, tr.Ref(), tc != "unlike", err)
			if e := a.likeEdits[tr.Ref()]; e != nil && e.timer != nil {
				e.timer.Stop()
			}
			if r.mredHeart != "" {
				t.Fatal("scheduled activity", r.mredHeart)
			}
		})
	}
}
