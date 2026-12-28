package app

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nya-owo/cloudy/internal/music"
)

const (
	roomHistoryLimit = 500
	roomMessageLimit = 100
)

type roomChat struct {
	messages                               []music.MultiChatMessage
	tab, unread, failures                  int
	loaded, unsupported, busy, olderFailed bool
	wantOlder                              bool // a click while the latest page is in flight
	cursor                                 string
	last, next, urgent                     time.Time
	timer                                  *time.Timer
	folded, readOnly                       bool
	draft                                  string
	sending                                context.CancelFunc
	sent                                   int
}

type roomHistoryRequest struct {
	gen, account         int
	room, viewer, cursor string
	stop                 <-chan struct{}
}

func (req roomHistoryRequest) current(a *app) bool {
	t := &a.together
	return t.in && t.multi && req.stop == t.stop && req.gen == t.gen && req.account == a.accountGen &&
		req.room == t.mroom.ID && a.profile != nil && req.viewer == a.profile.ID
}

func (a *app) roomChatInPlayer() bool {
	return a.inMultiTogether() && a.npShown() && a.npPane == paneQueue
}

func (a *app) roomChatVisible() bool {
	t := &a.together
	if t.open {
		return t.chat.tab == 1
	}
	// The queue stays mounted under the drawer, but the messages and
	// the send button are covered.
	return a.roomChatInPlayer() && !t.chat.folded && !a.npComments
}

func (a *app) roomChatWritable() bool {
	t := &a.together
	return t.in && t.multi && t.ms != nil && a.profile != nil && t.mroom.ChatID != "" &&
		!t.chat.unsupported && !t.chat.readOnly
}

func (a *app) roomMessageReady() bool {
	t := &a.together
	n := utf8.RuneCountInString(strings.TrimSpace(t.chat.draft))
	return n > 0 && n <= roomMessageLimit && t.chat.sending == nil && t.busy != "leave" &&
		a.roomChatWritable() && a.roomChatVisible()
}

// Keep the draft until a positive reply. Only history adds rows, so a delayed
// response or an intervening poll cannot create a duplicate message.
func (a *app) sendRoomMessage() {
	if !a.roomMessageReady() {
		return
	}
	t := &a.together
	c := &t.chat
	req := roomHistoryRequest{t.gen, a.accountGen, t.mroom.ID, a.profile.ID, "", t.stop}
	ms, chatID, draft := t.ms, t.mroom.ChatID, c.draft
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	c.sending = cancel
	go func() {
		defer cancel()
		err := ms.MsgSend(ctx, req.room, chatID, strings.TrimSpace(draft))
		a.post(func() {
			if !req.current(a) {
				return
			}
			c.sending = nil
			if t.busy == "leave" || chatID != t.mroom.ChatID {
				return
			}
			switch {
			case err == nil:
				if c.draft == draft {
					c.draft = ""
				}
				c.sent++
				a.roomActivity(time.Now())
			case errors.Is(err, music.ErrUnsupported):
				c.readOnly = true
				a.say("together", "当前音源暂不支持发送房间消息")
			case errors.Is(err, music.ErrRateLimited):
				a.say("together", "发得太快了，稍后再试")
			case errors.Is(err, music.ErrSendRejected):
				a.say("together", "消息未发出，请修改后再试")
			case errors.Is(err, music.ErrSignIn):
				a.say("together", "请重新登录后再发消息")
			case errors.Is(err, music.ErrRoomEnded):
				a.say("together", "房间已结束")
			default:
				a.say("together", "未确认发送结果，请先查看房间消息")
				a.roomActivity(time.Now())
			}
		})
	}()
}

// History has its own clock. A slow heartbeat must not skip a whole chat poll.
func (c *roomChat) due(now time.Time, visible bool) time.Time {
	gap := 6 * time.Second
	if visible {
		gap = 3 * time.Second
	}
	at := c.last.Add(gap)
	if c.failures > 0 {
		at = now.Add((5 * time.Second) << c.failures)
	}
	if !c.urgent.IsZero() && c.urgent.Before(at) {
		at = c.urgent
	}
	return at
}

func (a *app) scheduleRoomHistory(at time.Time) {
	t := &a.together
	c := &t.chat
	c.next = at
	if c.timer != nil {
		c.timer.Stop()
		c.timer = nil
	}
	if a.win == nil || c.unsupported || t.stop == nil || c.busy {
		return
	}
	stop, gen, account := t.stop, t.gen, a.accountGen
	c.timer = time.AfterFunc(time.Until(at), func() {
		a.onMain(func() {
			if t.stop == stop && t.gen == gen && a.accountGen == account && c.next == at {
				a.roomHistory(false)
			}
		})
	})
}

// Opening the panel bypasses background cooldown and error backoff, but not
// a request already in flight or another click within half a second.
func (a *app) refreshRoomHistory(now time.Time) {
	c := &a.together.chat
	if c.busy || c.unsupported {
		return
	}
	if at := c.last.Add(500 * time.Millisecond); now.Before(at) {
		a.scheduleRoomHistory(at)
		return
	}
	a.roomHistory(false)
}

// Allow the server to publish an action before reading it. Coalesce bursts,
// including an action completed during an older, still pending history read.
func (a *app) roomActivity(now time.Time) {
	c := &a.together.chat
	if c.unsupported || !c.urgent.IsZero() {
		return
	}
	c.urgent = now.Add(500 * time.Millisecond)
	if !c.busy && (c.next.IsZero() || c.urgent.Before(c.next)) {
		a.scheduleRoomHistory(c.urgent)
	}
}

// Reads never wait on the playback loop.
func (a *app) roomHistory(older bool) {
	t := &a.together
	c := &t.chat
	if !t.in || !t.multi || t.busy == "leave" || t.ms == nil || a.profile == nil || c.unsupported {
		return
	}
	if c.busy {
		c.wantOlder = c.wantOlder || older
		return
	}
	req := roomHistoryRequest{t.gen, a.accountGen, t.mroom.ID, a.profile.ID, "", t.stop}
	if older {
		if c.cursor == "" || len(c.messages) >= roomHistoryLimit {
			return
		}
		req.cursor = c.cursor
	} else {
		c.last = time.Now()
		c.urgent = time.Time{}
	}
	if c.timer != nil {
		c.timer.Stop()
		c.timer = nil
	}
	c.next = time.Time{}
	c.busy = true
	ms := t.ms
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		page, err := ms.MsgHistory(ctx, req.room, req.cursor)
		a.onMain(func() {
			if a.roomHistoryAnswered(req, page, err) && (t.open || a.roomChatInPlayer()) {
				a.redraw()
			}
		})
	}()
}

// Return whether anything shown changed. An unchanged poll needs no frame.
func (a *app) roomHistoryAnswered(req roomHistoryRequest, page music.MultiChatPage, err error) bool {
	t := &a.together
	if !req.current(a) {
		return false
	}
	c := &t.chat
	c.busy = false
	older := req.cursor != ""
	if c.wantOlder {
		c.wantOlder = false
		if !older {
			defer a.roomHistory(true)
		}
	}
	if errors.Is(err, music.ErrUnsupported) {
		c.unsupported = true
		c.tab = 0
		return true
	}
	if older {
		c.olderFailed = err != nil
	} else {
		if err != nil {
			c.failures = min(c.failures+1, 4)
		} else {
			c.failures = 0
		}
	}
	visible := a.roomChatVisible()
	a.scheduleRoomHistory(c.due(time.Now(), visible))
	if err != nil {
		return older || (!c.loaded && c.failures == 1)
	}
	return c.merge(page, older, visible, req.viewer) || older
}

type roomMessageKey struct {
	uid  string
	time int64
}

func messageKey(m music.MultiChatMessage) roomMessageKey { return roomMessageKey{m.UID, m.Time} }

func (c *roomChat) merge(page music.MultiChatPage, older, visible bool, viewer string) bool {
	seen := make(map[roomMessageKey]bool, len(c.messages))
	var newest int64
	for _, m := range c.messages {
		seen[messageKey(m)] = true
		newest = m.Time
	}
	first := !c.loaded
	c.loaded = true
	prev := c.cursor
	if first || older || (c.cursor == "" && len(c.messages) == 0) {
		c.cursor = ""
		if page.More && page.Cursor != prev {
			c.cursor = page.Cursor
		}
	}
	before := len(c.messages)
	for _, m := range page.Messages {
		if m.UID == "" || m.Time < 0 || m.Text == "" || seen[messageKey(m)] {
			continue
		}
		seen[messageKey(m)] = true
		if !first && !older && !visible && m.UID != viewer && m.Time >= newest {
			c.unread++
		}
		c.messages = append(c.messages, m)
	}
	if before == len(c.messages) {
		return first || prev != c.cursor
	}
	slices.SortFunc(c.messages, func(a, b music.MultiChatMessage) int {
		return cmp.Or(cmp.Compare(a.Time, b.Time), cmp.Compare(a.UID, b.UID))
	})
	if len(c.messages) >= roomHistoryLimit {
		c.messages = slices.Clone(c.messages[len(c.messages)-roomHistoryLimit:])
		c.cursor = ""
	}
	return true
}
