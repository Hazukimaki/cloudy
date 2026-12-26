package app

import (
	"context"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/together"
)

type removeRoomAPI struct {
	*stubMultiAPI
	refreshed chan struct{}
}

func (r *removeRoomAPI) Heartbeat(ctx context.Context, id string) (music.MultiRoomBeat, error) {
	beat, err := r.stubMultiAPI.Heartbeat(ctx, id)
	close(r.refreshed)
	return beat, err
}

func removeFrames(t *testing.T, tt *ui.Tester, pane string) {
	t.Helper()
	dir := os.Getenv("NM_MULTI_FRAMES")
	if dir == "" {
		return
	}
	for _, name := range []string{"light", "dark"} {
		tt.SetDark(name == "dark")
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		file, err := os.Create(filepath.Join(dir, "remove-"+pane+"-"+name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(file, tt.Image())
		file.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
}

// Both the hover button and the menu must remove the listener's specific request, not the first duplicate.
func TestTogetherMultiRemoveQueue(t *testing.T) {
	for _, action := range []string{"hover", "menu"} {
		t.Run(action, func(t *testing.T) {
			a := newTestApp()
			a.settings = defaultSettings()
			a.profile = &music.Account{ID: "1"}
			s := &a.together
			s.in, s.multi = true, true
			s.mroom = together.MultiRoom{ID: "r", Creator: "1"}
			s.mcur = music.MultiRoomSong{Song: "1", BizID: "current", RcmdUID: "1"}
			s.mqueue = []music.MultiRoomSong{{Song: "2", BizID: "other", RcmdUID: "2", RcmdName: "另一位听众"}, {Song: "2", BizID: "mine", RcmdUID: "1"}, {Song: "3", BizID: "auto", System: true}}
			a.pl.Cue([]music.Track{privateSong("1", "正在播放"), privateSong("2", "重复歌曲 · 第一次点播"), privateSong("2", "重复歌曲 · 第二次点播"), privateSong("3", "自动推荐")})
			api := &stubMultiAPI{state: music.MultiRoomState{Room: &music.MultiRoom{ID: "r"}}, operated: make(chan music.MultiSongOp, 1), opRes: music.MultiSongOpResult{OK: true}}
			s.ms = together.NewMulti(api, "1", time.Now)
			if _, _, _, err := s.ms.Restore(); err != nil {
				t.Fatal(err)
			}
			tt := ui.NewTester(a.view, 1200, 800)
			tt.Advance(time.Second)
			if err := tt.Click("播放列表"); err != nil {
				t.Fatal(err)
			}
			tt.Advance(time.Second)
			const label = "从房间待播移除"
			const name = "重复歌曲 · 第二次点播"
			if action == "hover" {
				if err := tt.Hover(name); err != nil {
					t.Fatal(err)
				}
				tt.Advance(time.Second)
				removeFrames(t, tt, "queue")
				if err := tt.Click(label); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := tt.RightClick(name); err != nil {
					t.Fatal(err)
				}
				tt.Advance(time.Second)
				removeFrames(t, tt, "menu")
				if !a.menu.open {
					t.Fatal("no queue menu")
				}
				if err := tt.Click(label); err != nil {
					t.Fatal(err)
				}
			}
			tt.Frame()
			select {
			case op := <-api.operated:
				if op.Type != music.MultiOpRemove || op.BizID != "mine" || op.Song != "2" {
					t.Fatalf("wrong request: %+v", op)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("room removal not sent")
			}
			if len(a.pl.Queue()) != 4 {
				t.Fatal("local queue edited without server snapshot")
			}
		})
	}
}

// A host may only withdraw their own pending request, even for duplicate songs or stale menu actions.
func TestTogetherMultiRemovePermissions(t *testing.T) {
	a := newTestApp()
	a.profile = &music.Account{ID: "1"}
	s := &a.together
	s.in, s.multi = true, true
	s.mroom.Creator = "1"
	s.mcur = music.MultiRoomSong{Song: "1", BizID: "current", RcmdUID: "1"}
	own := music.MultiRoomSong{Song: "1", BizID: "own", RcmdUID: "1"}
	s.mqueue = []music.MultiRoomSong{
		own,
		{Song: "1", BizID: "other", RcmdUID: "2"},
		{Song: "2", BizID: "auto", System: true, RcmdUID: "1"},
		{Song: "1", RcmdUID: "1"},
		s.mcur,
	}
	if !a.togetherMultiCanRemove(own) {
		t.Fatal("own repeat request was blocked")
	}
	for _, bad := range s.mqueue[1:] {
		if a.togetherMultiCanRemove(bad) {
			t.Fatalf("host allowed to remove %+v", bad)
		}
	}
	s.mroom.Creator = "2"
	if !a.togetherMultiCanRemove(own) {
		t.Fatal("guest cannot withdraw own request")
	}
	s.mqueue[0].RcmdUID = "2"
	if a.togetherMultiCanRemove(own) {
		t.Fatal("stale request allowed after owner changed")
	}
	s.mqueue = nil
	if a.togetherMultiCanRemove(own) {
		t.Fatal("stale request allowed after queue changed")
	}
}

// The panel removes the right duplicate and immediately polls when the operation returns no playback.
func TestTogetherMultiRemovePanel(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &music.Account{ID: "1"}
	s := &a.together
	s.in, s.multi, s.open = true, true, true
	s.since = time.Now()
	s.mroom = together.MultiRoom{ID: "r", Creator: "1", OnlineCount: 2, Permission: music.MultiRoomPermission{TopSong: true, SwitchSong: true}}
	s.invite = &roomInvite{room: "r", user: "1", link: "https://st.music.163.com/listen-together/multishare/", done: true}
	cur := music.MultiRoomSong{Song: "1", BizID: "current", RcmdUID: "1", RcmdName: "我"}
	other := music.MultiRoomSong{Song: "2", BizID: "other", RcmdUID: "2", RcmdName: "另一位听众"}
	mine := music.MultiRoomSong{Song: "2", BizID: "mine", RcmdUID: "1", RcmdName: "我"}
	next := []music.MultiRoomSong{other, {Song: "3", BizID: "missing", System: true}, mine}
	api := &removeRoomAPI{
		stubMultiAPI: &stubMultiAPI{
			state: music.MultiRoomState{
				Room:     &music.MultiRoom{ID: "r"},
				Playback: &music.MultiRoomPlayback{Play: &cur, Next: next, Version: 1},
			},
			opRes:    music.MultiSongOpResult{OK: true},
			operated: make(chan music.MultiSongOp, 1),
			beat:     music.MultiRoomBeat{Playback: &music.MultiRoomPlayback{Play: &cur, Next: next[:2], Version: 2}},
		},
		refreshed: make(chan struct{}),
	}
	s.ms = together.NewMulti(api, "1", time.Now)
	_, f, ok, err := s.ms.Restore()
	if err != nil || !ok {
		t.Fatal("restore", err)
	}
	s.mtracks = map[string]music.Track{"1": privateSong("1", "多人一起听"), "2": privateSong("2", "一首很长很长的测试歌曲标题 · 用来检查窄窗口省略和操作按钮")}
	a.pl.Cue([]music.Track{s.mtracks["1"]})
	a.togetherMultiPlay(f, true)
	for i, want := range []music.MultiRoomSong{other, mine} {
		if got, ok := a.togetherMultiQueueAt(i + 1); !ok || got != want {
			t.Fatalf("player row %d: got %+v, want %+v", i+1, got, want)
		}
	}
	tt := ui.NewTester(a.view, 1100, 720)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	removeFrames(t, tt, "room")
	if err := tt.Click("删除"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	select {
	case op := <-api.operated:
		if op.Type != music.MultiOpRemove || op.Song != "2" || op.BizID != "mine" {
			t.Fatalf("wrong removal %+v", op)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no removal")
	}
	select {
	case <-api.refreshed:
	case <-time.After(3 * time.Second):
		t.Fatal("no immediate refresh")
	}
}
