package player

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
)

// A handled system seek must not also seek the local player.
func TestMediaCommandInterception(t *testing.T) {
	p := &Player{post: func(func()) {}}
	p.Hold(time.Second)
	p.HandleMedia = func(cmd mygo.MediaCommand, pos time.Duration) bool {
		return cmd == mygo.MediaSeek && pos == time.Minute
	}
	p.mediaCommand(mygo.MediaSeek, time.Minute)
	if p.Position() != time.Second {
		t.Fatal("handled seek reached player")
	}
	p.mediaCommand(mygo.MediaSeek, 2*time.Minute)
	if p.Position() != 2*time.Minute {
		t.Fatal("unhandled seek did not reach player")
	}
}
