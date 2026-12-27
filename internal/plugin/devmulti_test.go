package plugin

import (
	"crypto/aes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nya-owo/cloudy/internal/music"
)

// devNetEaseDir locates a built local NetEase multi-together plugin from the
// environment, the sibling cloudy-netease checkout, or the legacy dev folder.
func devNetEaseDir(t *testing.T) string {
	t.Helper()
	candidates := []string{
		os.Getenv("CLOUDY_DEV_NETEASE_PLUGIN"),
		filepath.Join("..", "..", "..", "cloudy-netease", "dist", "plugin"),
		filepath.Join("..", "..", "dev", "cloudy-netease-multi"),
	}
	for _, dir := range candidates {
		if dir == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, "plugin.json")); err == nil {
			return dir
		}
	}
	t.Skip("local multi-together NetEase plugin absent (build ../cloudy-netease or set CLOUDY_DEV_NETEASE_PLUGIN)")
	return ""
}

// devNetEase loads the standalone dev NetEase plugin, as the app does in
// development.
func devNetEase(t *testing.T) *Plugin {
	t.Helper()
	p, err := Load(devNetEaseDir(t), t.TempDir(), Host{})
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

// Only room history visible to the signed-in viewer crosses the plugin boundary.
func TestDevNetEaseMultiChat(t *testing.T) {
	answerOffline(t, netAnswers{
		"music.163.com/api/nuser/account/get": `{"code":200,"profile":{"userId":12345,"nickname":"Me"}}`,
		"interfacepc.music.163.com/eapi/listen/together/multi/match/msg/history": `{"code":200,"data":{"records":[
		{"sendUid":"7","sendTime":5,"msgType":2,"nickname":"Lin","avatarUrl":"http://p1.music.126.net/a.jpg","resourceInfo":{"title":"Rain","artistName":["Lin"]}},
		{"sendUid":8,"sendTime":3,"msgType":1,"interactType":5,"onlyCanSeeUserIds":[12345],"resourceInfo":{"title":"Rain"},"imChatRoomMsgBody":{"mainStateText":"红心了你推荐的歌曲","mainStateUids":[99999]}},
		{"sendUid":8,"sendTime":3,"msgType":1},
		{"sendTime":6,"msgType":3,"imChatRoomMsgBody":{"text":"欢迎来到房间"}},
		{"sendUid":8,"sendTime":1,"onlyCanSeeUserIds":[12346]},
		{"sendUid":8,"sendTime":2,"roomId":"other"}],"page":{"more":true,"cursor":"older"}}}`,
	})
	p := devNetEase(t)
	devNetEaseSignIn(t, p)
	page, err := p.Ext().MultiTogether.(music.MultiChat).MsgHistory(t.Context(), "room-1", "", "12345")
	if err != nil || !page.More || page.Cursor != "older" || len(page.Messages) != 3 ||
		page.Messages[0].UID != "8" || page.Messages[0].Text != "红心了歌曲 Rain" ||
		page.Messages[1].Type != 2 || page.Messages[1].Name != "Lin" || page.Messages[1].ImageURL != "https://p1.music.126.net/a.jpg" || !strings.Contains(page.Messages[1].Text, "Rain") ||
		page.Messages[2].UID != "0" || page.Messages[2].Type != 3 || page.Messages[2].Text != "欢迎来到房间" {
		t.Fatalf("history: %+v, %v", page, err)
	}
}

// Sending to a multi-person room uses its IM address and surfaces service rejections to the composer.
func TestDevNetEaseMultiChatSend(t *testing.T) {
	const endpoint = "interfacepc.music.163.com/eapi/middle/im/chatroom/send"
	answers := netAnswers{
		"music.163.com/api/nuser/account/get":                                   `{"code":200,"profile":{"userId":12345,"nickname":"Me"}}`,
		"interfacepc.music.163.com/eapi/listen/together/multi/match/status/get": `{"code":200,"data":{"multiLtRoomSnapshot":{"roomId":"r","multiRoomInfoDTO":{"chatRoomId":9007199254740993}}}}`,
		endpoint: `{"code":200}`,
	}
	answerOffline(t, answers)
	p := devNetEase(t)
	devNetEaseSignIn(t, p)
	multi := p.Ext().MultiTogether
	state, err := multi.Status(t.Context())
	if err != nil || state.Room == nil {
		t.Fatalf("missing room: %+v %v", state.Room, err)
	}
	// A sibling checkout may still provide only msgHistory. It must not
	// advertise a writable address or accept a send.
	if state.Room.ChatID == "" {
		err := multi.(music.MultiChatSender).MsgSend(t.Context(), state.Room.ID, "88", "test", "12345")
		if !errors.Is(err, music.ErrUnsupported) {
			t.Fatalf("source implements sending but lost the chat address: %v", err)
		}
		return
	}
	if state.Room.ChatID != "9007199254740993" {
		t.Fatalf("chat address lost precision: %q", state.Room.ChatID)
	}
	send := func() error {
		return multi.(music.MultiChatSender).MsgSend(t.Context(), state.Room.ID, state.Room.ChatID, "好听 🎵", "12345")
	}
	if err := send(); err != nil {
		t.Fatal(err)
	}
	answers[endpoint] = `{"code":250}`
	if err := send(); !errors.Is(err, music.ErrSendRejected) {
		t.Fatalf("rejection: %v", err)
	}
}

// REMOVE requires a request ID and accepts bare success replies, never an explicit rejection.
func TestDevNetEaseMultiRemove(t *testing.T) {
	checkMultiAcknowledgement(t, music.MultiOpRemove, true)
}

// A personal heart needs a zero code even when the server says result:true.
func TestDevNetEaseMultiRedHeart(t *testing.T) {
	checkMultiAcknowledgement(t, music.MultiOpRedHeart, false)
}

func checkMultiAcknowledgement(t *testing.T, kind string, resultAlone bool) {
	t.Helper()
	const endpoint = "interfacepc.music.163.com/eapi/listen/together/multi/match/song/operate"
	answers := netAnswers{
		"music.163.com/api/nuser/account/get": `{"code":200,"profile":{"userId":12345,"nickname":"Me"}}`,
		"ac.dun.163yun.com/v3/b":              `null([200,"x","token"]);`,
	}
	answerOffline(t, answers)
	p := devNetEase(t)
	devNetEaseSignIn(t, p)
	op := music.MultiSongOp{Type: kind, Song: "300", BizID: "99001"}
	for _, tc := range []struct {
		data string
		ok   bool
	}{
		{`{"failedCode":0}`, true}, {`{"result":true}`, resultAlone},
		{`{"failedCode":0,"result":true}`, true}, {`{"failedCode":400}`, false}, {`null`, false},
		{`{"failedCode":0,"result":false}`, false}, {`{"result":false}`, false}, {`{}`, false},
	} {
		answers[endpoint] = `{"code":200,"data":` + tc.data + `}`
		res, err := p.Ext().MultiTogether.Operate(t.Context(), "room-1", op)
		if err != nil || res.OK != tc.ok || res.Playback != nil {
			t.Fatalf("%s %s: %+v, %v", kind, tc.data, res, err)
		}
	}
	for _, invalid := range []string{"", "  "} {
		op.BizID = invalid
		if _, err := p.Ext().MultiTogether.Operate(t.Context(), "room-1", op); !errors.Is(err, music.ErrUnavailable) {
			t.Fatalf("%s with bizId %q: %v", kind, invalid, err)
		}
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// A withdrawal names a pending request with operation 7.
func TestDevNetEaseMultiRemoveRequest(t *testing.T) {
	checkMultiRequest(t, music.MultiOpRemove, 7)
}

// A personal save names the current request with operation 5, not a room vote.
func TestDevNetEaseMultiRedHeartRequest(t *testing.T) {
	checkMultiRequest(t, music.MultiOpRedHeart, 5)
}

func checkMultiRequest(t *testing.T, kind string, code int) {
	t.Helper()
	const operatePath = "/eapi/listen/together/multi/match/song/operate"
	var gotPayload string
	base := netAnswers{
		"music.163.com/api/nuser/account/get": `{"code":200,"profile":{"userId":12345,"nickname":"Me"}}`,
		"ac.dun.163yun.com/v3/b":              `null([200,"x","token"]);`,
	}
	answerOffline(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path != operatePath {
			return base.RoundTrip(req)
		}
		body, err := io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
		vals, err := url.ParseQuery(string(body))
		if err != nil {
			return nil, err
		}
		enc, err := hex.DecodeString(vals.Get("params"))
		if err != nil || len(enc) == 0 || len(enc)%aes.BlockSize != 0 {
			return nil, fmt.Errorf("invalid eapi params len=%d err=%v", len(enc), err)
		}
		block, err := aes.NewCipher([]byte("e82ckenh8dichen8"))
		if err != nil {
			return nil, err
		}
		plain := make([]byte, len(enc))
		for i := 0; i < len(enc); i += aes.BlockSize {
			block.Decrypt(plain[i:i+aes.BlockSize], enc[i:i+aes.BlockSize])
		}
		pad := int(plain[len(plain)-1])
		if pad <= 0 || pad > aes.BlockSize || pad > len(plain) {
			return nil, fmt.Errorf("invalid pkcs7 pad=%d", pad)
		}
		parts := strings.Split(string(plain[:len(plain)-pad]), "-36cd479b6b5-")
		if len(parts) < 2 {
			return nil, fmt.Errorf("unexpected eapi payload: %q", string(plain[:len(plain)-pad]))
		}
		gotPayload = parts[1]
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"code":200,"data":{"failedCode":0}}`)),
			Request:    req,
		}, nil
	}))
	p := devNetEase(t)
	devNetEaseSignIn(t, p)
	res, err := p.Ext().MultiTogether.Operate(t.Context(), "room-1", music.MultiSongOp{Type: kind, Song: "300", BizID: "99001"})
	if err != nil || !res.OK {
		t.Fatalf("wrong %s result: %+v, %v", kind, res, err)
	}
	var op struct {
		Operate    int    `json:"operate"`
		SongID     int64  `json:"songId"`
		RoomID     string `json:"roomId"`
		BizID      string `json:"bizId"`
		CheckToken string `json:"checkToken"`
	}
	if err := json.Unmarshal([]byte(gotPayload), &op); err != nil {
		t.Fatalf("unmarshal decrypted eapi payload %q: %v", gotPayload, err)
	}
	if op.Operate != code || op.SongID != 300 || op.RoomID != "room-1" || op.BizID != "99001" || op.CheckToken != "token" {
		t.Fatalf("%s request = %+v", kind, op)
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

// Each song in a multi-person room carries either its requester (including one
// supplied via nextSongRcmd/playingSongRcmd after leaving) or the system-recommendation flag.
func TestDevNetEaseMultiSongRequesterAndSystem(t *testing.T) {
	answerOffline(t, netAnswers{
		"music.163.com/api/nuser/account/get": `{"code":200,"profile":{"userId":100,"nickname":"房主"}}`,
		"interfacepc.music.163.com/eapi/listen/together/multi/match/status/get": `{"code":200,"data":{"status":"OK",` +
			`"multiLtRoomSnapshot":{"roomId":"room-rcmd",` +
			`"multiRoomInfoDTO":{"creatorId":100,"roomStatus":1},` +
			`"multiLtRoomUserAgg":{"onlineNums":1,"onlineUserInfos":[{"uid":100,"nickname":"房主"}],` +
			`"currentSongBizId":11,"playingSongRcmd":{"uid":100,"nickname":"房主"},` +
			`"nextSongBizId":22,"nextSongRcmd":{"uid":200,"nickname":"离开的好友"}},` +
			`"roomPlaySongInfo":{` +
			`"playSong":{"songId":1,"songBizId":11,"rcmdType":1,"songRcmdUid":100,"alg":""},` +
			`"nextSongs":[` +
			`{"songId":2,"songBizId":22,"rcmdType":2,"songRcmdUid":200,"alg":""},` +
			`{"songId":3,"songBizId":33,"rcmdType":3,"songRcmdUid":100,"alg":"alg-music-rec-SMU-common_red_sim"},` +
			`{"songId":4,"songBizId":44,"rcmdType":0,"songRcmdUid":0,"alg":""}` +
			`],"playedTime":1000,"songDuration":180000,"version":1}}}}`,
	})
	p := devNetEase(t)
	devNetEaseSignIn(t, p)
	st, err := p.Ext().MultiTogether.Status(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if st.Room == nil || st.Playback == nil || st.Playback.Play == nil {
		t.Fatalf("status missing room or playback: %+v", st)
	}
	if len(st.Room.Users) != 1 || len(st.Room.Requesters) != 1 || st.Room.Requesters[0].Name != "离开的好友" {
		t.Fatalf("users=%+v requesters=%+v, want 1 online user and 1 departed requester", st.Room.Users, st.Room.Requesters)
	}
	play := st.Playback.Play
	if play.System || play.RcmdUID != "100" || play.RcmdName != "房主" {
		t.Fatalf("play song = %+v, want requester 100/房主", play)
	}
	if len(st.Playback.Next) != 3 {
		t.Fatalf("next len = %d, want 3", len(st.Playback.Next))
	}
	if n0 := st.Playback.Next[0]; n0.System || n0.RcmdUID != "200" || n0.RcmdName != "离开的好友" {
		t.Fatalf("next[0] = %+v, want departed requester 200/离开的好友", n0)
	}
	if n1 := st.Playback.Next[1]; !n1.System || n1.RcmdUID != "" || n1.RcmdName != "" {
		t.Fatalf("next[1] = %+v, want system recommendation (rcmdType=3)", n1)
	}
	if n2 := st.Playback.Next[2]; n2.RcmdUID != "" || n2.RcmdName != "" {
		t.Fatalf("next[2] = %+v, want empty requester for songRcmdUid=0", n2)
	}
}

// NetEase's two-person status endpoint also reports active multi-person and
// follow-listen rooms; two-person Status must ignore them so startup restore
// enters multi-person mode instead of misclassifying the room as two-person.
func TestDevNetEaseTwoPersonStatusIgnoresMultiRoom(t *testing.T) {
	const endpoint = "interfacepc.music.163.com/eapi/listen/together/status/get"
	answers := netAnswers{
		"music.163.com/api/nuser/account/get": `{"code":200,"profile":{"userId":100,"nickname":"Me"}}`,
	}
	answerOffline(t, answers)
	p := devNetEase(t)
	devNetEaseSignIn(t, p)

	for _, rt := range []string{"MULTI_MATCH_SONG", "MULTI_PEOPLE", "FOLLOW_LISTEN"} {
		answers[endpoint] = `{"code":200,"data":{"inRoom":true,"status":"CONNECTED","roomInfo":{"roomId":"mr-1","roomType":"` + rt + `","roomUsers":[{"userId":100,"nickname":"Me"}]}}}`
		st, err := p.Ext().Together.Status(t.Context())
		if err != nil {
			t.Fatalf("%s: %v", rt, err)
		}
		if st.Room != nil {
			t.Fatalf("%s: two-person Status returned room %+v, want nil", rt, st.Room)
		}
	}

	answers[endpoint] = `{"code":200,"data":{"inRoom":true,"status":"CONNECTED","roomInfo":{"roomId":"r-friend","roomType":"FRIEND","roomUsers":[{"userId":100,"nickname":"Me"}]}}}`
	st, err := p.Ext().Together.Status(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if st.Room == nil || st.Room.ID != "r-friend" {
		t.Fatalf("FRIEND: two-person Status = %+v, want room r-friend", st)
	}
}
