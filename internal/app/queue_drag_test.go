package app

import (
	"slices"
	"testing"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/together"

	"github.com/egoist/mygo/ui"
)

// An open queue must lose its drag handlers in a multi room and regain them when leaving.
func TestTogetherQueueDragModes(t *testing.T) {
	for _, pair := range []bool{false, true} {
		a, tt := queueApp(6)
		a.motion = motionOff
		r := &a.together
		r.in, r.multi = true, true
		r.mroom = together.MultiRoom{ID: "r", Permission: music.MultiRoomPermission{TopSong: true}}
		r.mcur = music.MultiRoomSong{Song: "100", BizID: "current"}
		for _, tr := range a.pl.Queue()[1:] {
			r.mqueue = append(r.mqueue, music.MultiRoomSong{Song: tr.ID, BizID: tr.ID})
		}
		api := &stubMultiAPI{state: music.MultiRoomState{Room: &music.MultiRoom{ID: "r"}}, operated: make(chan music.MultiSongOp, 1)}
		r.ms = together.NewMulti(api, "1", time.Now)
		if _, _, ok, err := r.ms.Restore(); !ok || err != nil {
			t.Fatal(err)
		}
		drag := func(want bool) {
			t.Helper()
			a.redraw()
			tt.Frame()
			tt.Advance(time.Second)
			row, ok := tt.Find("第 3 首")
			over, ok2 := tt.Find("第 5 首")
			if !ok || !ok2 {
				t.Fatal("missing queue rows")
			}
			order, _ := a.pl.PlayOrder()
			before := slices.Clone(order)
			// An active drag dims the original title even before a drop is attempted.
			light := func() (v uint8) {
				img := tt.Image()
				for y := int(row.Y); y < int(row.Y+row.H); y++ {
					for x := int(row.X); x < int(row.X+min(row.W, 60)); x++ {
						v = max(v, img.RGBAAt(x, y).G)
					}
				}
				return
			}
			plain := light()
			from := ui.Point{X: row.X + 120, Y: row.Y + row.H/2}
			to := ui.Point{X: 200, Y: over.Y + over.H - 1}
			tt.MoveTo(from)
			tt.PressButton(from, 0, 1)
			tt.MoveTo(ui.Point{X: from.X, Y: from.Y + 12})
			tt.MoveTo(to)
			tt.Frame()
			tt.Frame()
			if dim := int(light()) < int(plain)*7/10; dim != want {
				t.Errorf("drag state %v, want %v", dim, want)
			}
			tt.ReleaseButton(to, 0)
			tt.Frame()
			tt.Frame()
			after, _ := a.pl.PlayOrder()
			if slices.Equal(before, after) == want {
				t.Errorf("order %v -> %v, want reorder %v", before, after, want)
			}
			if r.busy != "" || len(api.operated) != 0 {
				t.Fatalf("drag initiated room operation: %q", r.busy)
			}
		}
		drag(false)
		r.in, r.multi = pair, false
		drag(true)
	}
}

// Dragged, a song of the queue is faint where it was, as a copy of it moves
// with the pointer, and the row under that does not light up.
func TestQueueRowFaintWhileDragged(t *testing.T) {
	a, tt := queueApp(6)
	a.motion = motionOff
	a.redraw()
	tt.Frame()
	row, ok := tt.Find("第 3 首")
	if !ok {
		t.Fatal("no row of 第 3 首")
	}
	over, _ := tt.Find("第 5 首")
	// The lightest pixel of a row's name, and the color beside it.
	name := func(r ui.Rect) (light uint8) {
		img := tt.Image()
		for y := int(r.Y); y < int(r.Y+r.H); y++ {
			for x := int(r.X); x < int(r.X+min(r.W, 60)); x++ {
				light = max(light, img.RGBAAt(x, y).G)
			}
		}
		return light
	}
	tt.MoveTo(ui.Point{X: 410, Y: 630})
	tt.Frame()
	plain := name(row)
	beside := tt.Image().RGBAAt(260, int(over.Y+over.H/2))

	from := ui.Point{X: row.X + 120, Y: row.Y + row.H/2}
	tt.MoveTo(from)
	tt.PressButton(from, 0, 1)
	tt.MoveTo(ui.Point{X: from.X, Y: from.Y + 12})
	// Between two rows, for the copy to cover neither name.
	tt.MoveTo(ui.Point{X: 200, Y: over.Y + over.H/2})
	tt.Frame()
	tt.Frame()
	if got := name(row); int(got) > int(plain)*7/10 {
		t.Errorf("the name of the song dragged is as light as %d where it was, %d before", got, plain)
	}
	if got := tt.Image().RGBAAt(260, int(over.Y+over.H/2)); got != beside {
		t.Errorf("the row under the pointer is %v, %v before", got, beside)
	}
	to := ui.Point{X: 200, Y: over.Y + over.H - 1}
	tt.MoveTo(to)
	tt.ReleaseButton(to, 0)
	tt.Frame()
	tt.Frame()
	if order, _ := a.pl.PlayOrder(); a.pl.Queue()[order[2]].Name == "第 3 首" {
		t.Error("the song did not move")
	}
	if moved, ok := tt.Find("第 3 首"); !ok || int(name(moved)) < int(plain)*9/10 {
		t.Error("the song is faint still once let go")
	}
}
