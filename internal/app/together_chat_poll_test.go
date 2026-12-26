package app

import (
	"testing"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
)

// A response taking part of a heartbeat must not push chat onto the next heartbeat.
func TestTogetherChatCadence(t *testing.T) {
	a, _, req := chatRoom(t)
	c := &a.together.chat
	start := time.Unix(100, 0)
	c.last = start
	c.tab = 1
	page := music.MultiChatPage{}
	a.roomHistoryAnswered(req, page, nil)
	if c.next.Sub(start) != 3*time.Second {
		t.Fatal("visible cadence", c.next)
	}
	if a.roomHistoryAnswered(req, page, nil) {
		t.Fatal("empty poll requested a frame")
	}
	a.together.open = false
	if a.roomHistoryAnswered(req, page, nil) || c.next.Sub(start) != 6*time.Second {
		t.Fatal("background cadence", c.next)
	}
	c.failures = 2
	if delay := c.due(start, true).Sub(start); delay != 20*time.Second {
		t.Fatal("backoff", delay)
	}
	c.busy = true
	a.roomActivity(start.Add(time.Second))
	if delay := c.due(start, true).Sub(start); delay != 1500*time.Millisecond {
		t.Fatal("lost activity while reading", delay)
	}
}

// Reopening bypasses a failed poll's long backoff, while rapid clicks share one refresh.
func TestTogetherChatReopenRefresh(t *testing.T) {
	a, api, req := chatRoom(t)
	r := &a.together
	c := &r.chat
	r.asked = true
	r.open = false
	c.tab = 1
	c.last = time.Now().Add(-time.Second)
	c.next = time.Now().Add(time.Minute)
	c.failures = 4
	a.openTogether(nil)
	select {
	case args := <-api.asked:
		if args != [3]string{"r", "", "1"} {
			t.Fatal(args)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("reopen blocked by backoff")
	}
	a.roomHistoryAnswered(req, music.MultiChatPage{}, nil)
	a.refreshRoomHistory(c.last.Add(time.Millisecond))
	if c.busy || c.next.Sub(c.last) != 500*time.Millisecond {
		t.Fatal("click debounce", c.next)
	}
	c.next = c.last.Add(3 * time.Second)
	a.roomActivity(c.last.Add(time.Second))
	if c.next.Sub(c.last) != 1500*time.Millisecond {
		t.Fatal("activity did not accelerate poll", c.next)
	}
}
