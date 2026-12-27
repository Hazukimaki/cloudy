package app

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/together"
)

type chatAPI struct {
	*stubMultiAPI
	asked chan [3]string
}

func (s *chatAPI) MsgHistory(_ context.Context, room, cursor, viewer string) (music.MultiChatPage, error) {
	s.asked <- [3]string{room, cursor, viewer}
	return music.MultiChatPage{}, nil
}

func chatRoom(t *testing.T) (*app, *chatAPI, roomHistoryRequest) {
	t.Helper()
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &music.Account{ID: "1", Name: "我"}
	r := &a.together
	r.in, r.multi, r.open = true, true, true
	r.since = time.Now()
	r.stop = make(chan struct{})
	api := &chatAPI{&stubMultiAPI{state: music.MultiRoomState{Room: &music.MultiRoom{ID: "r", Creator: "1", OnlineCount: 2}}}, make(chan [3]string, 4)}
	r.ms = together.NewMulti(api, "1", time.Now)
	room, _, ok, err := r.ms.Restore()
	if !ok || err != nil {
		t.Fatal(err)
	}
	r.mroom = room
	r.musers = map[string]music.User{"2": {ID: "2", Name: "晚风"}}
	r.invite = &roomInvite{room: "r", user: "1", link: "https://st.music.163.com/listen-together/multishare/", done: true}
	tr := privateSong("300", "夜航")
	a.pl.Cue([]music.Track{tr})
	r.mcur = music.MultiRoomSong{Song: tr.ID, BizID: "x"}
	r.mtracks = map[string]music.Track{tr.ID: tr}
	return a, api, roomHistoryRequest{r.gen, a.accountGen, "r", "1", "", r.stop}
}

// Polls merge only new records and stale room or account answers cannot resurrect the feed.
func TestTogetherChatHistory(t *testing.T) {
	a, _, req := chatRoom(t)
	r := &a.together
	c := &r.chat
	page := music.MultiChatPage{Messages: []music.MultiChatMessage{{UID: "2", Time: 2, Text: "second"}}, More: true, Cursor: "old"}
	if !a.roomHistoryAnswered(req, page, nil) || c.unread != 0 || a.roomHistoryAnswered(req, page, nil) {
		t.Fatal("baseline or duplicate caused an extra redraw")
	}
	// Own messages do not raise the unread badge; messages from others do.
	page.Messages = append(page.Messages, music.MultiChatMessage{UID: "1", Time: 3, Text: "mine"})
	page.Cursor = "moved"
	r.open = false
	c.tab = 1
	if !a.roomHistoryAnswered(req, page, nil) || c.unread != 0 || c.cursor != "old" {
		t.Fatal("own message counted as unread or cursor changed", c)
	}
	page.Messages = append(page.Messages, music.MultiChatMessage{UID: "2", Time: 4, Text: "theirs"})
	if !a.roomHistoryAnswered(req, page, nil) || c.unread != 1 || c.cursor != "old" {
		t.Fatal("unread or older cursor", c)
	}
	older := req
	older.cursor = "old"
	page.Messages = append(page.Messages, music.MultiChatMessage{UID: "2", Time: 1, Text: "first"})
	a.roomHistoryAnswered(older, page, nil)
	if len(c.messages) != 4 || c.messages[0].Time != 1 || c.unread != 1 || c.cursor != "moved" {
		t.Fatal("merge", c)
	}
	a.roomHistoryAnswered(req, page, errors.New("offline"))
	if c.failures != 1 || c.next.IsZero() {
		t.Fatal("no backoff")
	}
	a.accountGen++
	if a.roomHistoryAnswered(req, page, nil) || c.failures != 1 {
		t.Fatal("old account")
	}
	a.accountGen--
	r.mroom.ID = "other"
	if a.roomHistoryAnswered(req, page, nil) || c.failures != 1 {
		t.Fatal("old room")
	}
	r.mroom.ID = "r"
	a.togetherStop()
	if a.roomHistoryAnswered(req, page, nil) || len(c.messages) != 0 || c.unread != 0 || c.tab != 0 {
		t.Fatal("room survived stop")
	}
}

// New activity follows the bottom, but must not pull the listener away from earlier messages.
func TestTogetherChatScroll(t *testing.T) {
	a, _, req := chatRoom(t)
	a.together.asked = true
	push := func(i int) {
		a.roomHistoryAnswered(req, music.MultiChatPage{Messages: []music.MultiChatMessage{{UID: "2", Time: int64(i), Text: fmt.Sprintf("消息 %d", i)}}}, nil)
	}
	for i := 1; i <= 30; i++ {
		push(i)
	}
	tt := ui.NewTester(a.view, 1100, 620)
	settle := func() { a.redraw(); tt.Frame(); tt.Advance(time.Second); tt.Frame() }
	settle()
	if err := tt.Click("聊聊 29"); err != nil {
		t.Fatal(err)
	}
	settle()
	visible := func(i int) float32 {
		t.Helper()
		row, ok := tt.Find(fmt.Sprintf("消息 %d", i))
		view, found := tt.Find("房间消息")
		if !ok || !found || row.Y < view.Y || row.Y+row.H > view.Y+view.H+1 {
			t.Fatalf("message %d outside viewport: %+v in %+v", i, row, view)
		}
		return row.Y
	}
	visible(30)
	removeFrames(t, tt, "chat-full")
	push(31)
	settle()
	visible(31)
	point := ui.Point{X: 550, Y: 350}
	tt.Scroll(point, 0, -200)
	settle()
	a.together.open = false
	settle()
	a.openTogether(nil)
	settle()
	visible(31)
	tt.Scroll(point, 0, -200)
	settle()
	before := visible(26)
	push(32)
	settle()
	if after := visible(26); before != after || a.together.chat.unread != 0 {
		t.Fatal("reading position lost", before, after)
	}
	tt.Scroll(point, 0, 5000)
	settle()
	visible(32)
	push(33)
	settle()
	visible(33)
	a.together.chat.cursor = "older"
	settle()
	tt.Scroll(point, 0, -5000)
	settle()
	before = visible(2)
	req.cursor = "older"
	page := music.MultiChatPage{More: true, Cursor: "earliest"}
	for i := range 15 {
		page.Messages = append(page.Messages, music.MultiChatMessage{UID: fmt.Sprint(i + 10), Time: 0, Text: "历史"})
	}
	a.roomHistoryAnswered(req, page, nil)
	settle()
	if after := visible(2); before != after {
		t.Fatal("prepend moved reader", before, after)
	}
}

// Switching tabs reads new activity and the older-page action carries the original cursor and viewer.
func TestTogetherChatTabs(t *testing.T) {
	a, api, req := chatRoom(t)
	c := &a.together.chat
	page := music.MultiChatPage{More: true, Cursor: "before", Messages: []music.MultiChatMessage{
		{UID: "0", Time: 1700000000000, Type: 3, Text: "晚风加入了房间"},
		{UID: "2", Time: 1700000001000, Text: "这首歌好适合晚上听。等下那一段吉他也很好听，戴上耳机试试！"},
		{UID: "1", Time: 1700000002000, Type: 2, Text: "推荐了歌曲 夜航 - 星河"},
		{UID: "99", Name: "已离房好友", Time: 1700000002500, Type: 1, Text: "红心了歌曲 夜航"},
	}}
	a.roomHistoryAnswered(req, page, nil)
	page.Messages = append(page.Messages, music.MultiChatMessage{UID: "2", Time: 1700000003000, Type: 1, Text: "红心了这首歌"})
	a.roomHistoryAnswered(req, page, nil)
	tt := ui.NewTester(a.view, 1100, 720)
	tt.Advance(time.Second)
	tt.Frame()
	removeFrames(t, tt, "chat-queue")
	if err := tt.Click("聊聊 1"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if c.unread != 0 || c.tab != 1 {
		t.Fatal("unread not cleared")
	}
	if _, ok := tt.Find("已离房好友"); !ok {
		t.Fatal("departed sender name from history was not shown")
	}
	removeFrames(t, tt, "chat")
	// Entering chat starts a latest-page read despite the background cooldown.
	select {
	case args := <-api.asked:
		if args != [3]string{"r", "", "1"} {
			t.Fatal(args)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no refresh on entering chat")
	}
	a.roomHistoryAnswered(req, page, nil)
	if err := tt.Click("加载更早消息"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	select {
	case args := <-api.asked:
		if args != [3]string{"r", "before", "1"} {
			t.Fatal(args)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("history not requested")
	}
	req.cursor = "before"
	a.roomHistoryAnswered(req, music.MultiChatPage{}, nil)
	if err := tt.Click("队列"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if c.tab != 0 {
		t.Fatal("queue not restored")
	}
	if err := tt.Click("聊聊"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	a.nowPlaying = true
	a.redraw()
	tt.Frame()
	tt.Advance(time.Second)
	removeFrames(t, tt, "chat-np")
}
