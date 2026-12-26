package app

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
)

const roomHistoryLimit = 500

type roomChat struct {
	messages                               []music.MultiChatMessage
	tab, unread, failures                  int
	loaded, unsupported, busy, olderFailed bool
	wantOlder                              bool // a click while the latest page is in flight
	cursor                                 string
	next                                   time.Time
}

type roomHistoryRequest struct {
	gen, account         int
	room, viewer, cursor string
	stop                 <-chan struct{}
}

// A heartbeat starts a separate read, never a wait on the playback loop.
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
	} else if time.Now().Before(c.next) {
		return
	}
	c.busy = true
	ms := t.ms
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		page, err := ms.MsgHistory(ctx, req.room, req.cursor)
		a.onMain(func() {
			if a.roomHistoryAnswered(req, page, err) && t.open {
				a.redraw()
			}
		})
	}()
}

// Return whether anything shown changed. An unchanged poll needs no frame.
func (a *app) roomHistoryAnswered(req roomHistoryRequest, page music.MultiChatPage, err error) bool {
	t := &a.together
	if !t.in || !t.multi || req.stop != t.stop || req.gen != t.gen || req.account != a.accountGen || req.room != t.mroom.ID || a.profile == nil || req.viewer != a.profile.ID {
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
		c.next = time.Now().Add((5 * time.Second) << c.failures)
	}
	if err != nil {
		return older || (!c.loaded && c.failures == 1)
	}
	return c.merge(page, older, t.open && c.tab == 1) || older
}

type roomMessageKey struct {
	uid  string
	time int64
}

func messageKey(m music.MultiChatMessage) roomMessageKey { return roomMessageKey{m.UID, m.Time} }

func (c *roomChat) merge(page music.MultiChatPage, older, visible bool) bool {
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
		if !first && !older && !visible && m.Time >= newest {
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
