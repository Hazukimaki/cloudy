package app

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/together"
)

type restoreStubMultiAPI struct {
	mu          sync.Mutex
	states      []music.MultiRoomState
	errs        []error
	state       music.MultiRoomState
	inv         music.MultiInvitation
	joinErr     error
	statusCalls int
	statusCh    chan int
	gate        <-chan struct{}
}

func (s *restoreStubMultiAPI) Status(context.Context) (music.MultiRoomState, error) {
	s.mu.Lock()
	s.statusCalls++
	n := s.statusCalls
	ch, g := s.statusCh, s.gate
	s.mu.Unlock()
	if ch != nil {
		select {
		case ch <- n:
		default:
		}
	}
	if g != nil {
		<-g
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var st music.MultiRoomState = s.state
	if len(s.states) > 0 {
		st = s.states[0]
		s.states = s.states[1:]
	}
	var err error
	if len(s.errs) > 0 {
		err = s.errs[0]
		s.errs = s.errs[1:]
	}
	return st, err
}

func (s *restoreStubMultiAPI) Create(context.Context, string, []string, int64, []string) (music.MultiRoomState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state, nil
}

func (s *restoreStubMultiAPI) Parse(context.Context, string) (music.MultiInvitation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.inv, nil
}

func (s *restoreStubMultiAPI) Link(_ context.Context, room, inviter string) (string, error) {
	return "https://st.music.163.com/listen-together/multishare/?roomId=" + room + "&inviterUid=" + inviter + "&isFLT=false", nil
}

func (s *restoreStubMultiAPI) Join(context.Context, string, string) (music.MultiRoomState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.joinErr != nil {
		return music.MultiRoomState{}, s.joinErr
	}
	return s.state, nil
}

func (s *restoreStubMultiAPI) Invite(context.Context, string, []string) error { return nil }
func (s *restoreStubMultiAPI) Heartbeat(context.Context, string) (music.MultiRoomBeat, error) {
	return music.MultiRoomBeat{}, nil
}
func (s *restoreStubMultiAPI) Operate(context.Context, string, music.MultiSongOp) (music.MultiSongOpResult, error) {
	return music.MultiSongOpResult{OK: true}, nil
}
func (s *restoreStubMultiAPI) Leave(context.Context, string) error { return nil }

func drainNextMain(t *testing.T, ran <-chan func()) {
	t.Helper()
	select {
	case fn := <-ran:
		fn()
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for main-thread callback")
	}
}

// Startup multi-room restore retries transient errors without mis-restoring as a
// two-person room, stops after bounded retries, and falls back only when multi
// status confirms no active room.
func TestTogetherSignedInRetriesMultiRestoreWithoutTwoPersonFallback(t *testing.T) {
	prevBackoff := togetherRestoreBackoff
	togetherRestoreBackoff = []time.Duration{5 * time.Millisecond, 10 * time.Millisecond}
	defer func() { togetherRestoreBackoff = prevBackoff }()

	activeState := music.MultiRoomState{
		Room: &music.MultiRoom{
			ID: "mr-retry", Creator: "1", OnlineCount: 2,
			Permission: music.MultiRoomPermission{AddSong: true, SwitchSong: true, TopSong: true},
		},
		Playback: &music.MultiRoomPlayback{
			Play: &music.MultiRoomSong{Song: "1", BizID: "b1"},
		},
	}

	// 1. Transient failure on first attempt, recovers on retry without touching two-person Status.
	multiAPI := &restoreStubMultiAPI{
		errs:  []error{errors.New("transient timeout"), nil},
		state: activeState,
	}
	twoAPI := &stubTwoPersonStatus{calls: make(chan struct{}, 4)}
	origSources := sources
	reg := &music.Sources{}
	reg.Set(&stubMultiOnlySource{ext: music.Ext{Together: twoAPI, MultiTogether: multiAPI}})
	sources = reg
	defer func() { sources = origSources }()

	a := newTestApp()
	ran := make(chan func(), 32)
	a.testMain = func(fn func()) { ran <- fn }
	a.profile = &music.Account{ID: "1", Name: "房主"}
	defer a.togetherStop()

	a.togetherSignedIn(a.profile)
	// Attempt 0 fails -> schedules retry timer.
	drainNextMain(t, ran)
	if a.together.in {
		t.Fatal("should not be in room after failed first attempt")
	}
	// Timer fires -> launches attempt 1.
	drainNextMain(t, ran)
	// Attempt 1 succeeds -> enters multi room.
	drainNextMain(t, ran)
	if !a.together.in || !a.together.multi || a.together.mroom.ID != "mr-retry" {
		t.Fatalf("after retry: in=%v multi=%v room=%q, want multi mr-retry", a.together.in, a.together.multi, a.together.mroom.ID)
	}
	select {
	case <-twoAPI.calls:
		t.Fatal("transient multi error fell through to two-person Restore")
	default:
	}

	// 2. All bounded attempts fail -> stops after 3 calls and still never falls back to two-person.
	a.togetherStop()
	failAPI := &restoreStubMultiAPI{
		errs: []error{errors.New("err1"), errors.New("err2"), errors.New("err3"), errors.New("err4")},
	}
	reg2 := &music.Sources{}
	reg2.Set(&stubMultiOnlySource{ext: music.Ext{Together: twoAPI, MultiTogether: failAPI}})
	sources = reg2

	a2 := newTestApp()
	ran2 := make(chan func(), 32)
	a2.testMain = func(fn func()) { ran2 <- fn }
	a2.profile = &music.Account{ID: "1", Name: "房主"}
	defer a2.togetherStop()

	a2.togetherSignedIn(a2.profile)
	drainNextMain(t, ran2) // attempt 0 result -> schedule retry 1
	drainNextMain(t, ran2) // retry 1 timer -> start attempt 1
	drainNextMain(t, ran2) // attempt 1 result -> schedule retry 2
	drainNextMain(t, ran2) // retry 2 timer -> start attempt 2
	drainNextMain(t, ran2) // attempt 2 result -> exhausted, no more timers
	if a2.together.restoreTimer != nil || a2.together.in {
		t.Fatalf("expected retries to stop cleanly, timer=%v in=%v", a2.together.restoreTimer, a2.together.in)
	}
	failAPI.mu.Lock()
	calls := failAPI.statusCalls
	failAPI.mu.Unlock()
	if calls != 3 {
		t.Fatalf("statusCalls = %d, want exactly 3 bounded attempts", calls)
	}
	select {
	case <-twoAPI.calls:
		t.Fatal("exhausted multi error fell through to two-person Restore")
	default:
	}

	// 3. Confirmed empty multi status (err == nil && !ok) cleanly falls back to two-person Restore.
	emptyMulti := &restoreStubMultiAPI{}
	reg3 := &music.Sources{}
	reg3.Set(&stubMultiOnlySource{ext: music.Ext{Together: twoAPI, MultiTogether: emptyMulti}})
	sources = reg3

	a3 := newTestApp()
	ran3 := make(chan func(), 32)
	a3.testMain = func(fn func()) { ran3 <- fn }
	a3.profile = &music.Account{ID: "1", Name: "房主"}
	defer a3.togetherStop()

	a3.togetherSignedIn(a3.profile)
	drainNextMain(t, ran3)
	if !a3.together.in || a3.together.multi || a3.together.room.ID != "mr-restore" {
		t.Fatalf("expected two-person fallback when multi is confirmed empty, got in=%v multi=%v room=%q", a3.together.in, a3.together.multi, a3.together.room.ID)
	}
}

// Opening the 一起听 panel while out of a room silently probes multi status once
// per cooldown window, redraws nothing if empty, and adopts an active room.
func TestOpenTogetherProbesAndEntersActiveMultiRoom(t *testing.T) {
	prevClip := readClipboardText
	readClipboardText = func() (string, error) { return "", nil }
	defer func() { readClipboardText = prevClip }()

	api := &restoreStubMultiAPI{}
	a := newTestApp()
	a.live = newLive()
	ran := make(chan func(), 32)
	a.testMain = func(fn func()) { ran <- fn }
	a.profile = &music.Account{ID: "1", Name: "我"}
	a.together.asked = true
	a.together.ms = together.NewMulti(api, "1", time.Now)
	defer a.togetherStop()

	a.openTogether(nil)
	// Debounced: clicking again immediately does not fire a second Status RPC.
	a.openTogether(nil)
	revBefore := a.live.rev.Peek()
	drainNextMain(t, ran)
	if got := a.live.rev.Peek(); got != revBefore {
		t.Fatalf("empty background restore caused extra redraw: rev %d -> %d", revBefore, got)
	}
	api.mu.Lock()
	calls := api.statusCalls
	api.mu.Unlock()
	if calls != 1 {
		t.Fatalf("statusCalls = %d, want 1 (debounced)", calls)
	}

	// Now the account joins a multi-person room on another device; reopening past cooldown adopts it.
	api.mu.Lock()
	api.state = music.MultiRoomState{
		Room:     &music.MultiRoom{ID: "mr-phone", Creator: "2", OnlineCount: 3},
		Playback: &music.MultiRoomPlayback{Play: &music.MultiRoomSong{Song: "1", BizID: "b1"}},
	}
	api.mu.Unlock()
	a.together.open = false
	a.together.mrestoreAt = time.Now().Add(-togetherRestoreCooldown - time.Second)

	a.openTogether(nil)
	drainNextMain(t, ran)
	if !a.together.in || !a.together.multi || a.together.mroom.ID != "mr-phone" {
		t.Fatalf("openTogether did not adopt active room: in=%v multi=%v room=%q", a.together.in, a.together.multi, a.together.mroom.ID)
	}
}

// When joining by link fails because the account is already in a room, the
// client queries status and enters the active room instead of stranding the user.
func TestTogetherMultiJoinRefusedRecoversActiveRoom(t *testing.T) {
	active := music.MultiRoomState{
		Room:     &music.MultiRoom{ID: "mr-current", Creator: "1", OnlineCount: 2},
		Playback: &music.MultiRoomPlayback{Play: &music.MultiRoomSong{Song: "1", BizID: "b1"}},
	}
	link := "https://st.music.163.com/listen-together/multishare/?roomId=mr-other&inviterUid=2&isFLT=false"

	// Case 1: Status pre-check saw empty, Join returned ErrRefused, fallback Restore finds mr-current.
	api1 := &restoreStubMultiAPI{
		states:  []music.MultiRoomState{{}, active},
		inv:     music.MultiInvitation{Room: "mr-other", Inviter: "2"},
		joinErr: fmt.Errorf("%w: 当前已在房间中", music.ErrRefused),
	}
	a1 := newTestApp()
	ran1 := make(chan func(), 16)
	a1.testMain = func(fn func()) { ran1 <- fn }
	a1.profile = &music.Account{ID: "1", Name: "我"}
	a1.together.ms = together.NewMulti(api1, "1", time.Now)
	defer a1.togetherStop()

	a1.togetherMultiJoin(link)
	drainNextMain(t, ran1)
	if !a1.together.in || !a1.together.multi || a1.together.mroom.ID != "mr-current" {
		t.Fatalf("refused join did not recover active room: in=%v multi=%v room=%q", a1.together.in, a1.together.multi, a1.together.mroom.ID)
	}

	// Case 2: Status pre-check already sees another active room (MultiSession.Join returns ErrInRoom).
	api2 := &restoreStubMultiAPI{
		state: active,
		inv:   music.MultiInvitation{Room: "mr-other", Inviter: "2"},
	}
	a2 := newTestApp()
	ran2 := make(chan func(), 16)
	a2.testMain = func(fn func()) { ran2 <- fn }
	a2.profile = &music.Account{ID: "1", Name: "我"}
	a2.together.ms = together.NewMulti(api2, "1", time.Now)
	defer a2.togetherStop()

	a2.togetherMultiJoin(link)
	drainNextMain(t, ran2)
	if !a2.together.in || !a2.together.multi || a2.together.mroom.ID != "mr-current" {
		t.Fatalf("ErrInRoom join did not recover active room: in=%v multi=%v room=%q", a2.together.in, a2.together.multi, a2.together.mroom.ID)
	}

	// Case 3: Follow-room link must still be rejected without adopting anything.
	api3 := &restoreStubMultiAPI{
		state: active,
		inv:   music.MultiInvitation{Room: "mr-follow", Inviter: "2", Follow: true},
	}
	a3 := newTestApp()
	ran3 := make(chan func(), 16)
	a3.testMain = func(fn func()) { ran3 <- fn }
	a3.profile = &music.Account{ID: "1", Name: "我"}
	a3.together.ms = together.NewMulti(api3, "1", time.Now)
	defer a3.togetherStop()

	a3.togetherMultiJoin(link)
	drainNextMain(t, ran3)
	if a3.together.in {
		t.Fatal("follow-room link should not enter a room")
	}
}

// Switching accounts or changing room generation drops late restore replies.
func TestTogetherMultiRestoreDropsStaleGenerations(t *testing.T) {
	prevClip := readClipboardText
	readClipboardText = func() (string, error) { return "", nil }
	defer func() { readClipboardText = prevClip }()

	gate := make(chan struct{})
	started := make(chan int, 4)
	api := &restoreStubMultiAPI{
		state: music.MultiRoomState{
			Room:     &music.MultiRoom{ID: "mr-stale", Creator: "1", OnlineCount: 2},
			Playback: &music.MultiRoomPlayback{Play: &music.MultiRoomSong{Song: "1", BizID: "b1"}},
		},
		statusCh: started,
		gate:     gate,
	}
	a := newTestApp()
	ran := make(chan func(), 32)
	a.testMain = func(fn func()) { ran <- fn }
	a.profile = &music.Account{ID: "1", Name: "账号一"}
	a.together.asked = true
	a.together.ms = together.NewMulti(api, "1", time.Now)
	defer a.togetherStop()

	a.openTogether(nil)
	<-started
	// Switch accounts while the restore RPC is still blocked on gate.
	a.accountGen++
	a.profile = &music.Account{ID: "2", Name: "账号二"}
	a.togetherSignedIn(nil)
	close(gate)

	drainNextMain(t, ran)
	if a.together.in || a.together.mroom.ID != "" {
		t.Fatalf("stale account restore entered room %q", a.together.mroom.ID)
	}

	// Also verify gen bump (entering another room) drops an in-flight join recovery.
	gate2 := make(chan struct{})
	started2 := make(chan int, 4)
	api2 := &restoreStubMultiAPI{
		state: music.MultiRoomState{
			Room:     &music.MultiRoom{ID: "mr-old", Creator: "2", OnlineCount: 2},
			Playback: &music.MultiRoomPlayback{Play: &music.MultiRoomSong{Song: "1", BizID: "b1"}},
		},
		inv:      music.MultiInvitation{Room: "mr-other", Inviter: "3"},
		statusCh: started2,
		gate:     gate2,
	}
	a.together.ms = together.NewMulti(api2, "2", time.Now)
	a.togetherMultiJoin("https://st.music.163.com/listen-together/multishare/?roomId=mr-other&inviterUid=3&isFLT=false")
	<-started2
	// Simulate leaving/resetting generation before the join finishes.
	a.together.gen++
	a.together.busy = ""
	close(gate2)

	drainNextMain(t, ran)
	if a.together.in || a.together.mroom.ID != "" {
		t.Fatalf("stale gen join recovery entered room %q", a.together.mroom.ID)
	}
}

// Recovering an already-active room on ErrInRoom during creation must not mark
// an unsent invite as sent or report that a new room was created.
func TestTogetherMultiCreateErrInRoomRestoresWithoutFalseInvite(t *testing.T) {
	active := music.MultiRoomState{
		Room:     &music.MultiRoom{ID: "mr-existing", Creator: "1", OnlineCount: 2},
		Playback: &music.MultiRoomPlayback{Play: &music.MultiRoomSong{Song: "1", BizID: "b1"}},
	}
	api := &restoreStubMultiAPI{state: active}
	a := newTestApp()
	ran := make(chan func(), 16)
	a.testMain = func(fn func()) { ran <- fn }
	a.profile = &music.Account{ID: "1", Name: "我"}
	a.together.ms = together.NewMulti(api, "1", time.Now)
	defer a.togetherStop()

	// Pre-populate ms so ms.Create returns ErrInRoom and falls back to ms.Restore.
	if _, _, ok, err := a.together.ms.Restore(); !ok || err != nil {
		t.Fatalf("seed restore: ok=%v err=%v", ok, err)
	}
	tr := privateSong("2", "新歌")
	a.togetherMultiCreate(&tr, "friend-9")
	drainNextMain(t, ran)

	if !a.together.in || !a.together.multi || a.together.mroom.ID != "mr-existing" {
		t.Fatalf("expected existing room recovery, got in=%v multi=%v room=%q", a.together.in, a.together.multi, a.together.mroom.ID)
	}
	if a.together.invited["friend-9"] {
		t.Fatal("restored room falsely marked friend-9 as invited")
	}
	if a.toast != "已恢复当前进行中的多人一起听" {
		t.Fatalf("toast = %q, want recovery notice", a.toast)
	}
}
