package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/together"
)

// Neither automation nor a system command or an already open menu can skip a guest's local player ahead of the room.
func TestTogetherMultiGuestControls(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]music.Track{privateSong("1", "一"), privateSong("2", "二")})
	a.pl.Hold(9 * time.Second)
	mode := a.pl.Mode()
	actions := a.compactPlayerActions(a.pl.Current())
	a.together.in, a.together.multi = true, true
	for _, action := range actions {
		for _, group := range action.sub {
			for _, choice := range group {
				choice.do()
			}
		}
	}
	for _, cmd := range []mygo.MediaCommand{mygo.MediaPrevious, mygo.MediaNext, mygo.MediaSeek} {
		if !a.togetherMultiMedia(cmd, time.Minute) {
			t.Fatalf("system command %v reached local playback", cmd)
		}
	}
	if a.togetherMultiMedia(mygo.MediaPause, 0) {
		t.Fatal("local pause was blocked")
	}
	i, ms := 1, int64(20000)
	for _, action := range []string{"next", "previous", "seek", "play_queue_item", "set_play_mode"} {
		if err := a.automationAction(automationRequest{Action: action, Index: &i, PositionMS: &ms, Args: map[string]any{"mode": "shuffle"}}); err == nil {
			t.Fatalf("guest %s accepted", action)
		}
	}
	if err := a.automationPlay(automationRequest{Action: "play_song"}, automationFetched{tracks: []music.Track{privateSong("3", "三")}}); err == nil {
		t.Fatal("automation replaced shared playback")
	}
	if a.pl.Mode() != mode || a.pl.Position() != 9*time.Second || a.pl.Current().ID != "1" {
		t.Fatal("guest changed local playback")
	}
	a.together.in = false
	if a.togetherMultiMedia(mygo.MediaNext, 0) {
		t.Fatal("normal playback was intercepted")
	}
}

// Scrolling lets the host promote a song past the old five-row cutoff; swapping one peer refreshes its artwork.
func TestTogetherMultiScrollableQueue(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &music.Account{ID: "1"}
	s := &a.together
	s.in, s.multi, s.open = true, true, true
	s.since = time.Now()
	s.mroom = together.MultiRoom{ID: "r", Creator: "1", OnlineCount: 2, Members: []music.User{{ID: "2"}}, Permission: music.MultiRoomPermission{TopSong: true, SwitchSong: true, AddSong: true}}
	s.invite = &roomInvite{room: "r", user: "1", link: "https://st.music.163.com/listen-together/multishare/", done: true}
	s.mcur = music.MultiRoomSong{Song: "1", BizID: "b1"}
	s.mtracks = map[string]music.Track{"1": privateSong("1", "多人的房间")}
	a.pl.Cue([]music.Track{s.mtracks["1"]})
	for n := 2; n <= 9; n++ {
		id := fmt.Sprint(n)
		s.mtracks[id] = privateSong(id, "待播曲目 "+id)
		s.mqueue = append(s.mqueue, music.MultiRoomSong{Song: id, BizID: "b" + id})
	}
	api := &stubMultiAPI{state: music.MultiRoomState{Room: &music.MultiRoom{ID: "r"}}, opRes: music.MultiSongOpResult{OK: true}}
	api.operated = make(chan music.MultiSongOp, 1)
	s.ms = together.NewMulti(api, "1", time.Now)
	if _, _, _, err := s.ms.Restore(); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.view, 1100, 720)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	for _, peer := range []music.User{{ID: "3", ImageURL: "avatar-3"}, {ID: "3", ImageURL: "new-avatar-3"}} {
		art := &artwork{}
		a.art.art[sizedImage(peer.ImageURL, 126)] = art
		s.mroom.Members = []music.User{peer}
		a.redraw()
		tt.Frame()
		if art.used.IsZero() {
			t.Fatal("peer change did not request the new avatar")
		}
	}
	row, ok := tt.Find("顶歌")
	if !ok {
		t.Fatal("no room queue action")
	}
	p := ui.Point{X: row.X + row.W/2, Y: row.Y + row.H/2}
	tt.Scroll(p, 0, 500)
	tt.Advance(time.Second)
	tt.Frame()
	if dir := os.Getenv("NM_MULTI_FRAMES"); dir != "" {
		for _, dark := range []bool{false, true} {
			tt.SetDark(dark)
			tt.Frame()
			tt.Advance(time.Second)
			tt.Frame()
			f, err := os.Create(filepath.Join(dir, fmt.Sprintf("queue-dark-%v.png", dark)))
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(f, tt.Image())
			f.Close()
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	last, ok := tt.Find(s.mtracks["9"].Name)
	if !ok {
		t.Fatal("the last queued song was unreachable")
	}
	tt.ClickAt(ui.Point{X: p.X, Y: last.Y + last.H/2})
	tt.Frame()
	if s.busy != "op" {
		t.Fatal("last row not actionable after scrolling")
	}
	select {
	case op := <-api.operated:
		if op.Type != music.MultiOpTop || op.BizID != "b9" {
			t.Fatalf("scrolled selection promoted %+v", op)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no promotion received")
	}
}
