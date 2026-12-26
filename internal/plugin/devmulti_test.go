package plugin

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nya-owo/cloudy/internal/music"
)

// devNetEase loads the standalone dev NetEase plugin, as the app does in
// development.
func devNetEase(t *testing.T) *Plugin {
	t.Helper()
	dir := filepath.Join("..", "..", "dev", "cloudy-netease-multi")
	if _, err := os.Stat(filepath.Join(dir, "plugin.json")); err != nil {
		t.Skip("dev/cloudy-netease-multi absent")
	}
	p, err := Load(dir, t.TempDir(), Host{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}

// netAnswers answers what the plugin asks for, offline.
type netAnswers map[string]string

func (n netAnswers) RoundTrip(req *http.Request) (*http.Response, error) {
	body, ok := n[req.URL.Host+req.URL.Path]
	if !ok {
		return nil, fmt.Errorf("no answer for %s", req.URL)
	}
	if req.URL.Host == "163cn.tv" {
		return &http.Response{StatusCode: http.StatusFound, Status: "302 Found", Header: http.Header{"Location": {body}}, Body: http.NoBody, Request: req}, nil
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Status:     "200 OK",
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    req,
	}, nil
}

// answerOffline lets the plugin's fetches reach these answers, and only while
// the test runs.
func answerOffline(t *testing.T, answers http.RoundTripper) {
	t.Helper()
	was := http.DefaultTransport
	http.DefaultTransport = answers
	t.Cleanup(func() { http.DefaultTransport = was })
}

// devNetEaseSignIn makes the plugin believe it has an account, without a network.
func devNetEaseSignIn(t *testing.T, p *Plugin) {
	t.Helper()
	if _, err := p.Ext().Membership.ImportCookie(t.Context(), "MUSIC_U=test-token"); err != nil {
		t.Fatal(err)
	}
}

// A multiplayer link the two-person parser meets is told apart, so the app
// falls back to the multiplayer room instead of failing to join.
func TestDevNetEaseMultiLinkFallsBackToMultiRoom(t *testing.T) {
	answerOffline(t, netAnswers{"163cn.tv/short": "https://st.music.163.com/listen-together/multishare/index.html?roomId=abc-1&inviterUid=2"})
	p := devNetEase(t)
	const short = "https://163cn.tv/short"
	if inv, err := p.Ext().MultiTogether.Parse(t.Context(), short); err != nil || inv.Room != "abc-1" || inv.Inviter != "2" {
		t.Fatalf("redirected multiplayer link: %+v, %v", inv, err)
	}
	for _, link := range []string{
		short,
		"https://st.music.163.com/listen-together/multishare/index.html?roomId=abc-1&inviterUid=2",
		"https://st.music.163.com/listen-together/multishare/?roomId=abc-1&inviterUid=2",
	} {
		if _, err := p.Ext().Together.Parse(t.Context(), link); !errors.Is(err, music.ErrMultiRoom) {
			t.Fatalf("%s: got %v, want ErrMultiRoom", link, err)
		}
	}
}

// HTTP 200 alone is not an invitation acknowledgement; a rejection takes priority.
func TestDevNetEaseMultiInviteAcknowledgement(t *testing.T) {
	const endpoint = "interfacepc.music.163.com/eapi/listen/together/multi/invite"
	answers := netAnswers{"music.163.com/api/nuser/account/get": `{"code":200,"profile":{"userId":12345,"nickname":"Me"}}`}
	answerOffline(t, answers)
	p := devNetEase(t)
	devNetEaseSignIn(t, p)
	for _, tc := range []struct {
		data string
		ok   bool
	}{
		{`null`, false}, {`{}`, false}, {`{"result":true,"success":false}`, false}, {`{"success":true,"failedCode":3}`, false}, {`{"result":true}`, true},
	} {
		answers[endpoint] = `{"code":200,"data":` + tc.data + `}`
		err := p.Ext().MultiTogether.Invite(t.Context(), "room-1", []string{"3"})
		if tc.ok && err != nil || !tc.ok && !errors.Is(err, music.ErrSendRejected) {
			t.Fatalf("invite %s: %v", tc.data, err)
		}
	}
}

// An operation the server answers with nothing has not been done.
func TestDevNetEaseMultiOperateWithoutAnswer(t *testing.T) {
	answerOffline(t, netAnswers{
		"music.163.com/api/nuser/account/get":                                     `{"code":200,"profile":{"userId":12345,"nickname":"Me"}}`,
		"ac.dun.163yun.com/v3/b":                                                  `null([200,"x","token"]);`,
		"interfacepc.music.163.com/eapi/listen/together/multi/match/song/operate": `{"code":200,"data":null}`,
	})
	p := devNetEase(t)
	devNetEaseSignIn(t, p)
	res, err := p.Ext().MultiTogether.Operate(t.Context(), "room-1", music.MultiSongOp{Type: music.MultiOpAdd, Song: "300"})
	if err != nil {
		t.Fatal(err)
	}
	if res.OK {
		t.Fatalf("operate: got %+v, want it not done", res)
	}
}

// An operation the server answers with is done, and the song comes back.
func TestDevNetEaseMultiOperateAnswered(t *testing.T) {
	answerOffline(t, netAnswers{
		"music.163.com/api/nuser/account/get": `{"code":200,"profile":{"userId":12345,"nickname":"Me"}}`,
		"ac.dun.163yun.com/v3/b":              `null([200,"x","token"]);`,
		"interfacepc.music.163.com/eapi/listen/together/multi/match/song/operate": `{"code":200,"data":{"result":true,"failedCode":0,` +
			`"operateSongBizId":"99001","roomSongInfo":{"playSong":{"songId":300,"songBizId":"99001"},"playedTime":1000}}}`,
	})
	p := devNetEase(t)
	devNetEaseSignIn(t, p)
	res, err := p.Ext().MultiTogether.Operate(t.Context(), "room-1", music.MultiSongOp{Type: music.MultiOpAdd, Song: "300"})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || res.BizID != "99001" || res.Playback == nil || res.Playback.Play == nil || res.Playback.Play.Song != "300" {
		t.Fatalf("operate: got %+v, want it done", res)
	}
}

// A room that is already gone is one the listener has left.
func TestDevNetEaseMultiLeaveOfEndedRoom(t *testing.T) {
	answerOffline(t, netAnswers{
		"music.163.com/api/nuser/account/get":                             `{"code":200,"profile":{"userId":12345,"nickname":"Me"}}`,
		"interfacepc.music.163.com/eapi/listen/together/multi/match/exit": `{"code":488,"data":null}`,
	})
	p := devNetEase(t)
	devNetEaseSignIn(t, p)
	if err := p.Ext().MultiTogether.Leave(t.Context(), "room-1"); err != nil {
		t.Fatalf("leave: got %v, want no error", err)
	}
}

// The members of a room come as its own list, and the room keeps its shape.
func TestDevNetEaseMultiRoomUserList(t *testing.T) {
	answerOffline(t, netAnswers{
		"music.163.com/api/nuser/account/get": `{"code":200,"profile":{"userId":12345,"nickname":"Me"}}`,
		"interfacepc.music.163.com/eapi/listen/together/multi/match/status/get": `{"code":200,"data":{"status":"OK",` +
			`"multiRoomPermission":{"addSong":true,"switchSong":0,"topSong":"false"},` +
			`"multiLtRoomSnapshot":{"roomId":"room-1","multiRoomInfoDTO":{"creatorId":12345,"roomStatus":1},` +
			`"roomUserList":[{"uid":12345,"nickname":"Me","owner":true},{"uid":678,"nickname":"Friend"}]}}}`,
	})
	p := devNetEase(t)
	devNetEaseSignIn(t, p)
	st, err := p.Ext().MultiTogether.Status(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if st.Room == nil || st.Room.ID != "room-1" || len(st.Room.Users) != 2 {
		t.Fatalf("status: got %+v, want the room and its two members", st)
	}
	if st.Room.Creator != "12345" {
		t.Fatalf("status: got creator %q, want 12345", st.Room.Creator)
	}
	// Only what the server granted is a permission.
	if !st.Room.Permission.AddSong || st.Room.Permission.SwitchSong || st.Room.Permission.TopSong {
		t.Fatalf("status: got permission %+v, want only addSong", st.Room.Permission)
	}
}

// A room whose permissions the server left out grants none of them.
func TestDevNetEaseMultiRoomWithoutPermissions(t *testing.T) {
	answerOffline(t, netAnswers{
		"music.163.com/api/nuser/account/get": `{"code":200,"profile":{"userId":12345,"nickname":"Me"}}`,
		"interfacepc.music.163.com/eapi/listen/together/multi/match/status/get": `{"code":200,"data":{"status":"OK",` +
			`"multiLtRoomSnapshot":{"roomId":"room-1","multiRoomInfoDTO":{"creatorId":12345,"roomStatus":1}}}}`,
	})
	p := devNetEase(t)
	devNetEaseSignIn(t, p)
	st, err := p.Ext().MultiTogether.Status(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if st.Room == nil || st.Room.Permission.AddSong || st.Room.Permission.SwitchSong || st.Room.Permission.TopSong {
		t.Fatalf("status: got %+v, want no permission", st)
	}
}
