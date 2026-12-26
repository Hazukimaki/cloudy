package together

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
)

type slowMultiAPI struct {
	fakeMultiAPI
	block            string
	started, release chan struct{}
}

func (api *slowMultiAPI) wait(method string) {
	if api.block == method {
		close(api.started)
		<-api.release
	}
}
func (api *slowMultiAPI) Status(ctx context.Context) (music.MultiRoomState, error) {
	api.wait("status")
	if api.block == "create" || api.block == "join" {
		return music.MultiRoomState{}, nil
	}
	return api.fakeMultiAPI.Status(ctx)
}
func (api *slowMultiAPI) Create(context.Context, string, []string, int64, []string) (music.MultiRoomState, error) {
	api.wait("create")
	return api.state, nil
}
func (api *slowMultiAPI) Join(context.Context, string, string) (music.MultiRoomState, error) {
	api.wait("join")
	return api.state, nil
}
func (api *slowMultiAPI) Heartbeat(context.Context, string) (music.MultiRoomBeat, error) {
	api.wait("beat")
	return music.MultiRoomBeat{Playback: api.state.Playback}, nil
}
func (api *slowMultiAPI) Operate(context.Context, string, music.MultiSongOp) (music.MultiSongOpResult, error) {
	api.wait("operate")
	return music.MultiSongOpResult{OK: true, Playback: api.state.Playback}, nil
}
func (api *slowMultiAPI) Leave(context.Context, string) error { api.wait("leave"); return nil }

// Slow room calls used to block the player's reads and could reattach a room after Forget or Leave.
func TestMultiSessionReadsDuringIO(t *testing.T) {
	for _, method := range []string{"status", "create", "join", "beat", "operate", "leave"} {
		t.Run(method, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				api := &slowMultiAPI{started: make(chan struct{}), release: make(chan struct{})}
				api.state = music.MultiRoomState{Room: &music.MultiRoom{ID: "room"}, Playback: &music.MultiRoomPlayback{Play: &music.MultiRoomSong{Song: "song"}, PlayedMS: 1000}}
				api.inv = music.MultiInvitation{Room: "room", Inviter: "friend"}
				s := NewMulti(api, "me", time.Now)
				active := method == "beat" || method == "operate" || method == "leave"
				if active {
					if _, _, ok, err := s.Restore(); err != nil || !ok {
						t.Fatal("restore", err)
					}
				}
				api.block = method
				done := make(chan error, 1)
				go func() {
					var err error
					switch method {
					case "status":
						_, _, _, err = s.Restore()
					case "create":
						_, _, err = s.Create("song", nil, 0, nil)
					case "join":
						_, _, err = s.Join("link")
					case "beat":
						_, err = s.Poll()
					case "operate":
						_, _, err = s.Operate(context.Background(), music.MultiSongOp{Type: music.MultiOpSwitch})
					case "leave":
						_, err = s.Leave(context.Background())
					}
					done <- err
				}()
				<-api.started
				// The virtual timer only runs if these reads are blocked.
				read := make(chan bool, 1)
				go func() {
					song, pos, _ := s.Position()
					_, ok := s.Room()
					delay := s.Delay()
					read <- delay > 0 && ok == (active && method != "leave") && (!ok || song == "song" && pos == time.Second)
				}()
				select {
				case ok := <-read:
					if !ok {
						t.Error("incorrect state during network request")
					}
				case <-time.After(time.Second):
					close(api.release)
					<-done
					t.Fatal("read waited for I/O")
				}
				if method == "beat" {
					s.Leave(context.Background())
				} else {
					s.Forget()
				}
				close(api.release)
				if err := <-done; method != "leave" && !errors.Is(err, ErrEnded) {
					t.Fatalf("late reply: %v", err)
				}
				if _, ok := s.Room(); ok {
					t.Fatal("late reply reattached the room")
				}
			})
		})
	}
}

// Heartbeat scheduling respects bounded server hints, backs off on failure and resets after recovery.
func TestMultiSessionHeartbeatDelay(t *testing.T) {
	now := time.Unix(1700000000, 0)
	api := &fakeMultiAPI{state: music.MultiRoomState{Room: &music.MultiRoom{ID: "room"}}}
	s := NewMulti(api, "me", func() time.Time { return now })
	if _, _, _, err := s.Restore(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		ms   int64
		want time.Duration
	}{{0, multiPollEvery}, {1, multiBeatMin}, {1 << 62, multiBeatMax}, {5500, 5500 * time.Millisecond}} {
		api.beat.NextMS = tc.ms
		if _, err := s.Poll(); err != nil || s.Delay() != tc.want {
			t.Fatalf("hint %d: delay=%v err=%v", tc.ms, s.Delay(), err)
		}
	}
	api.beatErr = errors.New("offline")
	if _, err := s.Poll(); err == nil || s.Delay() != 11*time.Second {
		t.Fatalf("backoff: %v %v", s.Delay(), err)
	}
	api.beatErr = nil
	api.beat.NextMS = 0
	if _, err := s.Poll(); err != nil || s.Delay() != multiPollEvery {
		t.Fatalf("recovery: %v %v", s.Delay(), err)
	}
}
