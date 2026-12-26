package app

import (
	"context"
	"image/png"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/plugin"
	"github.com/nya-owo/cloudy/internal/together"
)

type stubMultiAPI struct {
	mu          sync.Mutex
	state       music.MultiRoomState
	beat        music.MultiRoomBeat
	opRes       music.MultiSongOpResult
	inv         music.MultiInvitation
	ops         []music.MultiSongOp
	operated    chan music.MultiSongOp
	left        []string
	created     int
	createdNext []string
}

func (s *stubMultiAPI) Status(context.Context) (music.MultiRoomState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state, nil
}
func (s *stubMultiAPI) Create(_ context.Context, _ string, next []string, _ int64, _ []string) (music.MultiRoomState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.created++
	s.createdNext = append([]string(nil), next...)
	return s.state, nil
}
func (s *stubMultiAPI) Parse(context.Context, string) (music.MultiInvitation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.inv, nil
}
func (s *stubMultiAPI) Link(_ context.Context, room, inviter string) (string, error) {
	return "https://st.music.163.com/listen-together/multishare/?roomId=" + room + "&inviterUid=" + inviter + "&isFLT=false", nil
}
func (s *stubMultiAPI) Join(context.Context, string, string) (music.MultiRoomState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state, nil
}
func (s *stubMultiAPI) Invite(context.Context, string, []string) error { return nil }
func (s *stubMultiAPI) Heartbeat(context.Context, string) (music.MultiRoomBeat, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.beat, nil
}
func (s *stubMultiAPI) Operate(_ context.Context, _ string, op music.MultiSongOp) (music.MultiSongOpResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ops = append(s.ops, op)
	if s.operated != nil {
		s.operated <- op
	}
	return s.opRes, nil
}
func (s *stubMultiAPI) Leave(_ context.Context, room string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.left = append(s.left, room)
	return nil
}

// togetherCandidate extracts multi-person share URLs with inviterUid and isFLT,
// while rejecting non-invite URLs.
func TestTogetherCandidateMultiLinks(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		isMulti bool
	}{
		{
			in:      "快来一起听 https://st.music.163.com/listen-together/multishare/?roomId=room_123&inviterUid=9988&isFLT=false&extra=1 吧",
			want:    "https://st.music.163.com/listen-together/multishare/?inviterUid=9988&isFLT=false&roomId=room_123",
			isMulti: true,
		},
		{
			in:      "https://st.music.163.com/listen-together/multishare/index.html?roomId=r-2&inviterId=77&isFLT=true",
			want:    "https://st.music.163.com/listen-together/multishare/index.html?inviterUid=77&isFLT=true&roomId=r-2",
			isMulti: true,
		},
		{
			in:      "https://st.music.163.com/listen-together/share/?roomId=r-1&inviterId=77",
			want:    "https://st.music.163.com/listen-together/share/?inviterId=77&roomId=r-1",
			isMulti: false,
		},
		{
			in:      "https://example.com/listen-together/multishare/?roomId=r-1",
			want:    "",
			isMulti: false,
		},
	}
	for _, c := range cases {
		got := togetherCandidate(c.in)
		if got != c.want {
			t.Errorf("togetherCandidate(%q) = %q, want %q", c.in, got, c.want)
		}
		if got != "" && isMultiTogetherLink(got) != c.isMulti {
			t.Errorf("isMultiTogetherLink(%q) = %v, want %v", got, isMultiTogetherLink(got), c.isMulti)
		}
	}
}

// In a multi-person room, a shareable song's menu offers 点歌到一起听 instead of
// 下一首播放, and clicking it sends MultiOpAdd.
func TestTogetherMultiSongMenu(t *testing.T) {
	api := &stubMultiAPI{
		state: music.MultiRoomState{
			Room: &music.MultiRoom{
				ID: "mr1", Creator: "1", OnlineCount: 3,
				Permission: music.MultiRoomPermission{AddSong: true, SwitchSong: true, TopSong: true},
			},
			Playback: &music.MultiRoomPlayback{Play: &music.MultiRoomSong{Song: "1", BizID: "b1"}, Version: 1},
		},
		opRes: music.MultiSongOpResult{OK: true, Message: "点歌成功", BizID: "b5"},
	}
	a := newTestApp()
	a.profile = &music.Account{ID: "1", Name: "我"}
	a.together.ms = together.NewMulti(api, "1", time.Now)
	if _, _, _, err := a.together.ms.Restore(); err != nil {
		t.Fatal(err)
	}
	a.together.in = true
	a.together.multi = true
	a.together.mroom = together.MultiRoom{
		ID: "mr1", Creator: "1", OnlineCount: 3,
		Permission: music.MultiRoomPermission{AddSong: true, SwitchSong: true, TopSong: true},
	}

	tr := privateSong("5", "五")
	act := a.togetherAction(tr)
	if act.label != "点歌到一起听" || act.note != "3 人" {
		t.Fatalf("got %q %q, want 点歌到一起听 / 3 人", act.label, act.note)
	}
	if next := a.nextActions(tr); len(next) != 0 {
		t.Fatalf("multi room should not offer 下一首播放, got %+v", next)
	}

	done := make(chan struct{})
	prevPost := a.post
	_ = prevPost
	act.do()
	deadline := time.After(3 * time.Second)
	for {
		api.mu.Lock()
		n := len(api.ops)
		var op music.MultiSongOp
		if n > 0 {
			op = api.ops[0]
		}
		api.mu.Unlock()
		if n > 0 {
			if op.Type != music.MultiOpAdd || op.Song != "5" {
				t.Fatalf("op = %+v, want ADD song 5", op)
			}
			break
		}
		select {
		case <-deadline:
			close(done)
			t.Fatal("timed out waiting for MultiOpAdd")
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// Local pause in a multi-person room sets mlocalPaused without touching the
// room, and resuming jumps back to the room's live clock.
func TestTogetherMultiLocalPauseAndResume(t *testing.T) {
	now := time.Unix(1700000000, 0)
	api := &stubMultiAPI{
		state: music.MultiRoomState{
			Room: &music.MultiRoom{ID: "mr1", Creator: "1", OnlineCount: 2},
			Playback: &music.MultiRoomPlayback{
				Play:       &music.MultiRoomSong{Song: "1", BizID: "b1"},
				PlayedMS:   15000,
				DurationMS: 180000,
				Version:    1,
			},
		},
	}
	a := newTestApp()
	a.profile = &music.Account{ID: "1", Name: "我"}
	a.pl.Cue([]music.Track{privateSong("1", "一")})
	a.pl.Hold(15 * time.Second)
	a.pl.SetPlaying(true)
	a.together.ms = together.NewMulti(api, "1", func() time.Time { return now })
	if _, _, _, err := a.together.ms.Restore(); err != nil {
		t.Fatal(err)
	}
	a.together.in = true
	a.together.multi = true
	a.together.mroom = together.MultiRoom{ID: "mr1", Creator: "1", OnlineCount: 2}
	a.together.mcur = music.MultiRoomSong{Song: "1", BizID: "b1"}
	a.together.mtracks = map[string]music.Track{"1": privateSong("1", "一")}

	// Pause locally.
	a.pl.SetPlaying(false)
	a.togetherNoteLocal()
	if !a.together.mlocalPaused {
		t.Fatal("expected mlocalPaused to be true")
	}

	// Advance room clock by 20s, then resume sync.
	now = now.Add(20 * time.Second)
	a.togetherMultiResumeSync()
	if a.together.mlocalPaused {
		t.Fatal("expected mlocalPaused to clear on resume")
	}
	if !a.pl.Playing() || a.pl.Position() < 34*time.Second || a.pl.Position() > 36*time.Second {
		t.Fatalf("playing=%v pos=%v, want playing near 35s", a.pl.Playing(), a.pl.Position())
	}
}

// The start panel toggles between 双人 and 多人 when MultiTogether is available,
// and the multi-person room panel triggers like, switch, and top song actions.
func TestTogetherMultiPanelInteractions(t *testing.T) {
	api := &stubMultiAPI{
		state: music.MultiRoomState{
			Room: &music.MultiRoom{
				ID: "mr1", Creator: "1", OnlineCount: 3,
				Users: []music.User{
					{ID: "1", Name: "我"},
					{ID: "2", Name: "阿梨"},
					{ID: "3", Name: "鲸落"},
				},
				Permission: music.MultiRoomPermission{AddSong: true, SwitchSong: true, TopSong: true},
			},
			Playback: &music.MultiRoomPlayback{
				Play:       &music.MultiRoomSong{Song: "1", BizID: "b1"},
				Next:       []music.MultiRoomSong{{Song: "2", BizID: "b2"}},
				PlayedMS:   41000,
				DurationMS: 180000,
				Version:    2,
			},
		},
		opRes: music.MultiSongOpResult{OK: true},
	}

	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &music.Account{ID: "1", Name: "我"}
	tr1 := privateSong("1", "かたわれ時")
	tr2 := privateSong("2", "Citrus Love")
	a.pl.Cue([]music.Track{tr1, tr2})
	a.pl.Hold(41 * time.Second)
	a.together.s = together.New(nil, "1", time.Now)
	a.together.ms = together.NewMulti(api, "1", time.Now)
	a.together.open = true

	tt := ui.NewTester(a.view, 1100, 720)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	// Toggle mode segment to 多人.
	if _, ok := tt.Find("多人"); !ok {
		t.Fatal("missing 多人 segment in start panel")
	}
	tt.Click("多人")
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if a.together.createMode != 1 {
		t.Fatalf("createMode = %d, want 1", a.together.createMode)
	}

	if dir := os.Getenv("NM_MULTI_FRAMES"); dir != "" {
		save := func(name string) {
			f, _ := os.Create(filepath.Join(dir, name+".png"))
			png.Encode(f, tt.Image())
			f.Close()
		}
		save("multi-start-light")
		tt.SetDark(true)
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		save("multi-start-dark")
		tt.SetDark(false)
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
	}

	// Switch to active multi-person room state and test room controls.
	if _, _, _, err := a.together.ms.Restore(); err != nil {
		t.Fatal(err)
	}
	a.together.in = true
	a.together.multi = true
	a.together.mroom = together.MultiRoom{
		ID: "mr1", Creator: "1", OnlineCount: 3,
		Members: []music.User{
			{ID: "1", Name: "我"},
			{ID: "2", Name: "阿梨"},
			{ID: "3", Name: "鲸落"},
		},
		Permission: music.MultiRoomPermission{AddSong: true, SwitchSong: true, TopSong: true},
	}
	a.together.mcur = music.MultiRoomSong{Song: "1", BizID: "b1"}
	a.together.mqueue = []music.MultiRoomSong{{Song: "2", BizID: "b2"}}
	a.together.mtracks = map[string]music.Track{"1": tr1, "2": tr2}
	a.together.since = time.Now().Add(-12 * time.Minute)
	a.together.songs = 4
	a.together.invite = &roomInvite{
		gen:  a.together.gen,
		room: "mr1",
		user: "1",
		link: "https://st.music.163.com/listen-together/multishare/?roomId=mr1&inviterUid=1&isFLT=false",
		done: true,
	}
	a.redraw()
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()

	if dir := os.Getenv("NM_MULTI_FRAMES"); dir != "" {
		save := func(name string) {
			f, _ := os.Create(filepath.Join(dir, name+".png"))
			png.Encode(f, tt.Image())
			f.Close()
		}
		save("multi-room-light")
		tt.SetDark(true)
		tt.Frame()
		save("multi-room-dark")
		tt.SetDark(false)
		tt.Frame()
	}

	// Click 顶歌 and verify MultiOpTop is sent.
	if _, ok := tt.Find("顶歌"); !ok {
		t.Fatal("missing 顶歌 button in multi-person room panel")
	}
	tt.Click("顶歌")
	tt.Frame()
	deadline := time.After(3 * time.Second)
	for {
		api.mu.Lock()
		n := len(api.ops)
		var op music.MultiSongOp
		if n > 0 {
			op = api.ops[0]
		}
		api.mu.Unlock()
		if n > 0 {
			if op.Type != music.MultiOpTop || op.Song != "2" || op.BizID != "b2" {
				t.Fatalf("got op %+v, want TOP song 2 biz b2", op)
			}
			break
		}
		select {
		case <-deadline:
			t.Fatal("timed out waiting for MultiOpTop")
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// In development builds, CLOUDY_DEV_NETEASE_PLUGIN loads the unsigned local
// NetEase plugin ahead of the bundled copy and exposes MultiTogether.
func TestDiscoverDevNetEasePlugin(t *testing.T) {
	devDir, err := filepath.Abs(filepath.Join("..", "..", "dev", "cloudy-netease-multi"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(devDir, "plugin.json")); err != nil {
		t.Skip("dev/cloudy-netease-multi absent")
	}
	t.Setenv("CLOUDY_DEV_NETEASE_PLUGIN", devDir)

	dir := t.TempDir()
	data := t.TempDir()
	if err := bundledNetEase.Settle(dir, true); err != nil {
		t.Fatal(err)
	}
	reg := &music.Sources{}
	installed, err := discoverPlugins(dir, data, plugin.Host{
		Sources: reg,
		Secrets: &memorySecrets{},
	})
	if err != nil {
		t.Fatalf("discoverPlugins: %v", err)
	}
	t.Cleanup(func() {
		for _, p := range installed {
			p.Close()
		}
	})
	p := installed[music.NetEase]
	if p == nil {
		t.Fatal("dev NetEase plugin was not registered")
	}
	if p.Ext().MultiTogether == nil {
		t.Fatal("dev NetEase plugin missing MultiTogether extension (fell back to bundled?)")
	}
	src, err := reg.Of(music.Ref{Source: music.NetEase})
	if err != nil || src != p {
		t.Fatalf("registry source = %v (err %v), want dev plugin %v", src, err, p)
	}
}

// Creating a room used to erase the queue even before the server answered.
func TestTogetherMultiCreateClearsOtherTracks(t *testing.T) {
	api := &stubMultiAPI{}
	a := newTestApp()
	a.profile = &music.Account{ID: "1", Name: "我"}
	tr1 := privateSong("1", "一")
	tr2 := privateSong("2", "二")
	tr3 := privateSong("3", "三")
	a.pl.Cue([]music.Track{tr1, tr2, tr3})
	a.together.ms = together.NewMulti(api, "1", time.Now)

	a.pl.Hold(12 * time.Second)
	a.togetherMultiCreate(&tr2, "")
	checkOriginal := func() {
		t.Helper()
		q := a.pl.Queue()
		if len(q) != 3 || q[0].ID != "1" || q[1].ID != "2" || q[2].ID != "3" || a.pl.Current().ID != "1" || !a.pl.Playing() || a.pl.Position() != 12*time.Second {
			t.Fatalf("original playback lost: queue=%v current=%v position=%v", q, a.pl.Current(), a.pl.Position())
		}
	}
	checkOriginal()
	deadline := time.After(3 * time.Second)
	for {
		api.mu.Lock()
		n, next := api.created, api.createdNext
		api.mu.Unlock()
		if n > 0 {
			if len(next) != 0 {
				t.Fatalf("created nextSongs = %v, want empty", next)
			}
			break
		}
		select {
		case <-deadline:
			t.Fatal("timed out waiting for Create")
		case <-time.After(10 * time.Millisecond):
		}
	}
	// A windowless app drops posts; deliver the result on this test's main thread.
	a.togetherMultiCreated(0, tr2, "", together.MultiRoom{}, nil, context.DeadlineExceeded)
	checkOriginal()
	if a.together.busy != "" || a.inTogether() {
		t.Fatal("failed creation left the room active or busy")
	}
	a.togetherMultiCreated(0, tr2, "friend", together.MultiRoom{ID: "r"}, &together.MultiFollow{Play: music.MultiRoomSong{Song: "2"}}, nil)
	defer a.togetherStop()
	if q := a.pl.Queue(); len(q) != 1 || q[0].ID != "2" || a.pl.Current().ID != "2" {
		t.Fatalf("confirmed room queue = %v", q)
	}
}

// Non-hosts cannot switch, seek, or top songs in a multi-person room, and the
// UI hides host-only controls; hosts can switch via the room but still cannot seek.
func TestTogetherMultiHostVsGuestPermissions(t *testing.T) {
	api := &stubMultiAPI{
		state: music.MultiRoomState{
			Room: &music.MultiRoom{
				ID: "mr1", Creator: "1", OnlineCount: 2,
				Users:      []music.User{{ID: "1", Name: "房主"}, {ID: "2", Name: "听众"}},
				Permission: music.MultiRoomPermission{AddSong: true, SwitchSong: true, TopSong: true},
			},
			Playback: &music.MultiRoomPlayback{
				Play:       &music.MultiRoomSong{Song: "1", BizID: "b1"},
				Next:       []music.MultiRoomSong{{Song: "2", BizID: "b2"}},
				PlayedMS:   30000,
				DurationMS: 180000,
				Version:    1,
			},
		},
		opRes: music.MultiSongOpResult{OK: true},
	}

	// Guest (account 2, room creator 1).
	guest := newTestApp()
	guest.settings = defaultSettings()
	guest.profile = &music.Account{ID: "2", Name: "听众"}
	tr1 := privateSong("1", "一")
	tr2 := privateSong("2", "二")
	guest.pl.Cue([]music.Track{tr1, tr2})
	guest.pl.Hold(30 * time.Second)
	guest.together.ms = together.NewMulti(api, "2", time.Now)
	if _, _, _, err := guest.together.ms.Restore(); err != nil {
		t.Fatal(err)
	}
	guest.together.in = true
	guest.together.multi = true
	guest.together.mroom = together.MultiRoom{
		ID: "mr1", Creator: "1", OnlineCount: 2,
		Members:    []music.User{{ID: "1", Name: "房主"}, {ID: "2", Name: "听众"}},
		Permission: music.MultiRoomPermission{AddSong: true, SwitchSong: true, TopSong: true},
	}
	guest.together.mcur = music.MultiRoomSong{Song: "1", BizID: "b1"}
	guest.together.mqueue = []music.MultiRoomSong{{Song: "2", BizID: "b2"}}
	guest.together.mtracks = map[string]music.Track{"1": tr1, "2": tr2}
	guest.together.open = true

	if guest.togetherMultiIsHost() || guest.togetherMultiCanSwitch() || guest.togetherMultiCanTop() {
		t.Fatal("guest should not have host switch/top permissions")
	}
	// Seek and Next are blocked for guest.
	guest.controlSeek(90 * time.Second)
	guest.seekBy(10 * time.Second)
	if guest.pl.Position() != 30*time.Second {
		t.Fatalf("guest seek moved position to %v, want 30s", guest.pl.Position())
	}
	guest.controlNext()
	if guest.pl.Current().ID != "1" {
		t.Fatalf("guest Next changed track to %s", guest.pl.Current().ID)
	}
	api.mu.Lock()
	if len(api.ops) != 0 {
		api.mu.Unlock()
		t.Fatalf("guest Next sent ops: %+v", api.ops)
	}
	api.mu.Unlock()

	tt := ui.NewTester(guest.view, 1100, 720)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if _, ok := tt.Find("切歌"); ok {
		t.Fatal("guest should not see 切歌 button")
	}
	if _, ok := tt.Find("顶歌"); ok {
		t.Fatal("guest should not see 顶歌 button")
	}
	if _, ok := tt.Find("点赞"); !ok {
		t.Fatal("guest should still see 点赞 button")
	}

	// Clicking a row in the queue drawer as a guest must not panic or switch tracks.
	guest.together.open = false
	guest.more.queue.open = true
	guest.redraw()
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if _, ok := tt.Find("清空待播"); ok {
		t.Fatal("multi room queue should hide 清空待播")
	}
	if _, ok := tt.Find("二"); ok {
		tt.Click("二")
		tt.Frame()
	}
	if guest.pl.Current().ID != "1" {
		t.Fatalf("clicking queue row as guest switched track to %s", guest.pl.Current().ID)
	}

	// Host (account 1, room creator 1): cannot seek, but Next sends MultiOpSwitch.
	host := newTestApp()
	host.profile = &music.Account{ID: "1", Name: "房主"}
	host.pl.Cue([]music.Track{tr1, tr2})
	host.pl.Hold(30 * time.Second)
	host.together.ms = together.NewMulti(api, "1", time.Now)
	if _, _, _, err := host.together.ms.Restore(); err != nil {
		t.Fatal(err)
	}
	host.together.in = true
	host.together.multi = true
	host.together.mroom = guest.together.mroom
	host.together.mcur = guest.together.mcur
	host.together.mqueue = guest.together.mqueue
	host.together.mtracks = guest.together.mtracks

	if !host.togetherMultiIsHost() || !host.togetherMultiCanSwitch() || !host.togetherMultiCanTop() {
		t.Fatal("host should have switch and top permissions")
	}
	host.controlSeek(90 * time.Second)
	host.seekBy(10 * time.Second)
	if host.pl.Position() != 30*time.Second {
		t.Fatalf("host seek moved position to %v in multi room, want 30s", host.pl.Position())
	}
	host.controlNext()
	deadline := time.After(3 * time.Second)
	for {
		api.mu.Lock()
		n := len(api.ops)
		var op music.MultiSongOp
		if n > 0 {
			op = api.ops[0]
		}
		api.mu.Unlock()
		if n > 0 {
			if op.Type != music.MultiOpSwitch || op.Song != "1" || op.BizID != "b1" {
				t.Fatalf("host Next op = %+v, want SWITCH song 1 biz b1", op)
			}
			break
		}
		select {
		case <-deadline:
			t.Fatal("timed out waiting for host MultiOpSwitch")
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// Both host and guest in a multi-person room cannot directly play songs from
// playlists or replace the queue: clicking a track recommends it to the room,
// playing a playlist is blocked, and 选歌 only switches for the host.
func TestTogetherMultiBlocksDirectPlayAndRecommends(t *testing.T) {
	for _, isHost := range []bool{true, false} {
		api := &stubMultiAPI{
			state: music.MultiRoomState{
				Room: &music.MultiRoom{
					ID: "mr1", Creator: "1", OnlineCount: 2,
					Permission: music.MultiRoomPermission{AddSong: true, SwitchSong: true, TopSong: true},
				},
				Playback: &music.MultiRoomPlayback{
					Play: &music.MultiRoomSong{Song: "1", BizID: "b1"},
					Next: []music.MultiRoomSong{{Song: "2", BizID: "b2"}},
				},
			},
			opRes: music.MultiSongOpResult{OK: true},
		}
		me := "2"
		if isHost {
			me = "1"
		}
		a := newTestApp()
		a.profile = &music.Account{ID: me, Name: "Me"}
		tr1 := privateSong("1", "一")
		tr2 := privateSong("2", "二")
		tr9 := privateSong("9", "九")
		a.pl.Cue([]music.Track{tr1, tr2})
		a.together.ms = together.NewMulti(api, me, time.Now)
		if _, _, _, err := a.together.ms.Restore(); err != nil {
			t.Fatal(err)
		}
		a.together.in = true
		a.together.multi = true
		a.together.mroom = together.MultiRoom{
			ID: "mr1", Creator: "1", OnlineCount: 2,
			Permission: music.MultiRoomPermission{AddSong: true, SwitchSong: true, TopSong: true},
		}
		a.together.mcur = music.MultiRoomSong{Song: "1", BizID: "b1"}
		a.together.mqueue = []music.MultiRoomSong{{Song: "2", BizID: "b2"}}

		// Whole-playlist play is blocked for both host and guest.
		a.playList([]music.Track{tr9}, false)
		if a.pl.Current().ID != "1" {
			t.Fatalf("host=%v: playList replaced current track with %s", isHost, a.pl.Current().ID)
		}

		// Picking a track from a playlist recommends (ADD) it instead of playing locally.
		a.playPicked([]music.Track{tr9}, 0)
		if a.pl.Current().ID != "1" {
			t.Fatalf("host=%v: playPicked replaced current track with %s", isHost, a.pl.Current().ID)
		}
		deadline := time.After(3 * time.Second)
		for {
			api.mu.Lock()
			n := len(api.ops)
			var op music.MultiSongOp
			if n > 0 {
				op = api.ops[0]
			}
			api.mu.Unlock()
			if n > 0 {
				if op.Type != music.MultiOpAdd || op.Song != "9" {
					t.Fatalf("host=%v: playPicked op = %+v, want ADD song 9", isHost, op)
				}
				break
			}
			select {
			case <-deadline:
				t.Fatalf("host=%v: timed out waiting for MultiOpAdd", isHost)
			case <-time.After(10 * time.Millisecond):
			}
		}

		// Clear busy so 选歌 check can run cleanly.
		a.together.busy = ""
		// 选歌 (wall/mini queue) jump: blocked for guest, switches via room for host.
		if !a.togetherMultiJumpQueue("2") {
			t.Fatalf("host=%v: togetherMultiJumpQueue returned false", isHost)
		}
		if a.pl.Current().ID != "1" {
			t.Fatalf("host=%v: togetherMultiJumpQueue jumped locally instead of room sync", isHost)
		}
		if !isHost {
			api.mu.Lock()
			gotOps := len(api.ops)
			api.mu.Unlock()
			if gotOps != 1 {
				t.Fatalf("guest wall jump sent extra op: %+v", api.ops)
			}
		} else {
			deadline = time.After(3 * time.Second)
			for {
				api.mu.Lock()
				n := len(api.ops)
				var op music.MultiSongOp
				if n > 1 {
					op = api.ops[1]
				}
				api.mu.Unlock()
				if n > 1 {
					if op.Type != music.MultiOpSwitch || op.Song != "1" {
						t.Fatalf("host wall jump op = %+v, want SWITCH song 1", op)
					}
					break
				}
				select {
				case <-deadline:
					t.Fatal("host: timed out waiting for SWITCH op")
				case <-time.After(10 * time.Millisecond):
				}
			}
		}
	}
}
