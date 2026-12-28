package app

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/together"
)

type chatSendAPI struct {
	*chatAPI
	writes chan [4]string
	reply  chan error
}

func (s *chatSendAPI) MsgSend(ctx context.Context, room, chatID, text, viewer string) error {
	s.writes <- [4]string{room, chatID, text, viewer}
	select {
	case err := <-s.reply:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *chatSendAPI) sent(t *testing.T, text string) {
	t.Helper()
	select {
	case got := <-s.writes:
		if got != [4]string{"r", "88", text, "1"} {
			t.Fatalf("sent %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no room message sent")
	}
}

func writableRoom(t *testing.T) (*app, *chatSendAPI, <-chan func()) {
	t.Helper()
	a, base, req := chatRoom(t)
	api := &chatSendAPI{base, make(chan [4]string, 4), make(chan error, 4)}
	api.state.Room.ChatID = "88"
	r := &a.together
	r.asked = true
	r.ms = together.NewMulti(api, "1", time.Now)
	room, _, ok, err := r.ms.Restore()
	if !ok || err != nil {
		t.Fatal("restore", err)
	}
	r.mroom = room
	t.Cleanup(a.togetherStop)
	a.roomHistoryAnswered(req, music.MultiChatPage{Messages: []music.MultiChatMessage{
		{UID: "0", Time: 1700000000000, Type: 3, Text: "晚风加入了房间"},
		{UID: "2", Time: 1700000001000, Text: "好喜欢这首的前奏。"},
		{UID: "1", Time: 1700000002000, Text: "我也是！"},
		{UID: "2", Time: 1700000003000, Text: "下一首放你上次推荐的那首吧，想再听一遍。"},
	}}, nil)
	// Keep one history read outstanding throughout the send.
	r.chat.busy = true
	main := make(chan func(), 8)
	a.testMain = func(fn func()) { main <- fn }
	return a, api, main
}

// A live view may post other work before the network reply.
func finishRoomSend(t *testing.T, c *roomChat, main <-chan func()) {
	t.Helper()
	for c.sending != nil {
		drainNextMain(t, main)
	}
}

// Enter sends once even when pressed twice. A reply must not erase a newer draft or invent a history row.
func TestTogetherChatSend(t *testing.T) {
	a, api, main := writableRoom(t)
	c := &a.together.chat
	c.tab = 1
	tt := ui.NewTester(a.view, 1100, 720)
	tt.Advance(time.Second)
	if err := tt.Click("输入房间消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type("  这首好听 🎵  ")
	tt.Frame()
	removeFrames(t, tt, "chat-compose")
	field, ok := tt.Find("输入房间消息")
	if !ok {
		t.Fatal("missing composer")
	}
	tt.Key(0, ui.KeyEnter)
	tt.Key(0, ui.KeyEnter)
	api.sent(t, "这首好听 🎵")
	if c.sending == nil {
		t.Fatal("send did not stay pending")
	}
	// The progress label used to shrink the editor and shift the draft.
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	if pending, ok := tt.Find("输入房间消息"); !ok || pending != field {
		t.Fatalf("draft moved while sending: %v to %v", field, pending)
	}
	if send, ok := tt.AccessNamed("发送"); !ok || !send.Busy || !send.Disabled {
		t.Fatal("the pending send was not marked busy and disabled")
	}
	tt.Type("再来一首")
	tt.Frame()
	api.reply <- nil
	finishRoomSend(t, c, main)
	tt.Frame()
	if c.sending != nil || c.urgent.IsZero() || !strings.Contains(c.draft, "再来一首") || len(c.messages) != 4 || len(api.writes) != 0 {
		t.Fatalf("after send: draft %q, pending %v, history %d, writes %d", c.draft, c.sending != nil, len(c.messages), len(api.writes))
	}
}

// Reopening a moving panel must leave one usable composer and follow the
// messages that arrived while it was closing.
func TestTogetherChatReverseFold(t *testing.T) {
	a, api, main := writableRoom(t)
	r := &a.together
	r.open, a.nowPlaying, a.npPane = false, true, paneQueue
	a.settings.Motion, a.settings.NpCalm = "full", false
	c := &r.chat
	c.draft = "还没说完"
	tt := ui.NewTester(a.view, 1100, 720)
	tt.Advance(time.Second)
	tt.Frame()
	start, ok := tt.Find("收起房间聊天")
	if !ok {
		t.Fatal("missing open chat")
	}
	tt.ClickAt(start.Center())
	tt.Advance(50 * time.Millisecond)
	tt.Frame()
	mid, ok := tt.Find("展开房间聊天")
	if _, moving := tt.Find("房间消息"); !ok || !moving || mid.Y <= start.Y || a.roomChatVisible() {
		t.Fatalf("closing at %v from %v, still visible %v", mid, start, a.roomChatVisible())
	}
	c.merge(music.MultiChatPage{Messages: []music.MultiChatMessage{{UID: "2", Time: 1700000010000, Text: "收到"}}}, false, a.roomChatVisible(), "1")
	if c.unread != 1 {
		t.Fatal("closing chat consumed a new message")
	}
	tt.ClickAt(mid.Center())
	tt.Advance(time.Second)
	tt.Frame()
	if c.unread != 0 || !a.roomChatVisible() || c.draft != "还没说完" {
		t.Fatalf("reopened: unread %d, folded %v, draft %q", c.unread, c.folded, c.draft)
	}
	if err := tt.Click("发送"); err != nil {
		t.Fatal(err)
	}
	api.sent(t, "还没说完")
	api.reply <- nil
	finishRoomSend(t, c, main)
	if c.sent != 1 || len(api.writes) != 0 {
		t.Fatal("reopening duplicated the send")
	}
}

// Folding the player chat releases the queue, keeps a draft, and stops consuming unread messages.
func TestTogetherChatInPlayer(t *testing.T) {
	a, api, main := writableRoom(t)
	r := &a.together
	c := &r.chat
	r.open = false
	a.nowPlaying, a.npPane = true, paneQueue
	var pointer mygo.Point
	old := npCursor
	npCursor = func() mygo.Point { return pointer }
	t.Cleanup(func() { npCursor = old })
	r.mqueue = []music.MultiRoomSong{{Song: "301", BizID: "b", RcmdUID: "2"}, {Song: "302", BizID: "c", System: true}}
	a.pl.Cue([]music.Track{privateSong("300", "夜航"), privateSong("301", "暮色"), privateSong("302", "下个路口")})
	tt := ui.NewTester(a.view, 1100, 720)
	settle := func() { a.redraw(); tt.Frame(); tt.Advance(time.Second); tt.Frame() }
	click := func(label string) {
		t.Helper()
		pointer.X++
		if err := tt.Hover(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		settle()
	}
	settle()
	click("输入房间消息")
	tt.Type("给你点了一首")
	tt.Advance(npCalmStill + time.Second)
	settle()
	if a.more.npCalm.calm {
		t.Fatal("idle cover intercepted the composer while typing")
	}
	removeFrames(t, tt, "player-chat")
	click("收起房间聊天")
	c.merge(music.MultiChatPage{Messages: []music.MultiChatMessage{{UID: "2", Time: 1700000010000, Text: "谢谢"}}}, false, a.roomChatVisible(), "1")
	settle()
	removeFrames(t, tt, "player-folded")
	if !c.folded || c.unread != 1 || c.draft != "给你点了一首" {
		t.Fatalf("folded %v, unread %d, draft %q", c.folded, c.unread, c.draft)
	}
	click("展开房间聊天")
	if c.unread != 0 || !a.roomChatVisible() {
		t.Fatal("unfold did not read activity")
	}
	click("发送")
	api.sent(t, "给你点了一首")
	api.reply <- music.ErrRateLimited
	finishRoomSend(t, c, main)
	settle()
	if c.draft != "给你点了一首" || c.sending != nil {
		t.Fatal("rejection lost draft")
	}
	r.open, c.tab = true, 1
	settle()
	click("发送")
	api.sent(t, "给你点了一首")
	api.reply <- nil
	finishRoomSend(t, c, main)
	settle()
	if c.draft != "" || c.sent != 1 || !c.loaded {
		t.Fatal("dialog did not share the player's composer")
	}
}

// A late history echo and the next vote must enter the player's viewport even if the send has already completed.
func TestTogetherChatPlayerFollowsEcho(t *testing.T) {
	a, api, main := writableRoom(t)
	r := &a.together
	c := &r.chat
	r.open = false
	a.nowPlaying, a.npPane = true, paneQueue
	for i := range 12 {
		c.messages = append(c.messages, music.MultiChatMessage{UID: "2", Time: 1700000010000 + int64(i), Text: "前面的消息"})
	}
	tt := ui.NewTester(a.view, 1165, 772)
	tt.SetScale(1.5)
	settle := func() { a.redraw(); tt.Frame(); tt.Advance(time.Second); tt.Frame() }
	settle()
	c.draft = "我发的新消息"
	a.sendRoomMessage()
	api.sent(t, c.draft)
	api.reply <- nil
	finishRoomSend(t, c, main)
	settle()
	for i, text := range []string{"我发的新消息", "赞了这首歌", "下一首很适合晚上听"} {
		c.merge(music.MultiChatPage{Messages: []music.MultiChatMessage{{UID: []string{"1", "1", "2"}[i], Time: 1700000020000 + int64(i), Text: text}}}, false, true, "1")
		settle()
		row, ok := tt.Find(text)
		list, found := tt.Find("房间消息")
		if !ok || !found || row.Y < list.Y || row.Y+row.H > list.Y+list.H+1 {
			t.Fatalf("echo %q at %+v outside %+v", text, row, list)
		}
	}
}

// A stopped room cancels an in-flight send, and late replies cannot clear a new room's draft.
func TestTogetherChatSendStop(t *testing.T) {
	a, api, main := writableRoom(t)
	c := &a.together.chat
	c.tab = 1
	for _, draft := range []string{" ", strings.Repeat("🎵", roomMessageLimit+1)} {
		c.draft = draft
		a.sendRoomMessage()
		if c.sending != nil {
			t.Fatalf("sent invalid draft %q", draft)
		}
	}
	c.draft = strings.Repeat("🎵", roomMessageLimit)
	a.sendRoomMessage()
	api.sent(t, c.draft)
	a.togetherStop()
	c.draft = "下一间房"
	drainNextMain(t, main)
	if c.draft != "下一间房" || c.sent != 0 || !c.urgent.IsZero() {
		t.Fatal("stale acknowledgement reached the next room")
	}
}
