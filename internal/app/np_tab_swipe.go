package app

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// Two fingers swiping horizontally on a trackpad over Now Playing step
// between its tabs, one tab per gesture, leaving the cover's own swipe
// (next/previous song), the wall's 2D panning, vertical scrolling and
// the comment drawer alone.

const (
	// npTabSwipeLock is how far the fingers move on a trackpad before a
	// scroll gesture locks to horizontal tab switching or vertical scrolling.
	npTabSwipeLock = 6
	// npTabSwipeStep is the horizontal trackpad travel, in DIPs, that
	// switches to the neighbouring Now Playing tab.
	npTabSwipeStep = 72
	// npTabSwipeSlope is how much further horizontally than vertically a
	// gesture must start to lock as a tab swipe rather than vertical scroll.
	npTabSwipeSlope = 1.25
	// npTabSwipeRest is how long a trackpad gesture is still before it
	// resets, for platforms or momentum without an end phase.
	npTabSwipeRest = 140 * time.Millisecond
)

type npTabSwipeAxis uint8

const (
	npTabSwipeNone npTabSwipeAxis = iota
	npTabSwipeVertical
	npTabSwipeHorizontal
)

// npTabSwipeState tracks a two-finger horizontal trackpad gesture across
// Now Playing's panes.
type npTabSwipeState struct {
	axis            npTabSwipeAxis
	sumX, sumY      float32
	switched        bool
	swallowMomentum bool
	rest            func()
}

func (s *npTabSwipeState) stopRest() {
	if s.rest != nil {
		s.rest()
		s.rest = nil
	}
}

func (s *npTabSwipeState) reset() {
	s.stopRest()
	*s = npTabSwipeState{}
}

func (s *npTabSwipeState) endGesture(c *ui.Context, swallow bool) {
	s.stopRest()
	s.axis, s.sumX, s.sumY, s.switched = npTabSwipeNone, 0, 0, false
	s.swallowMomentum = swallow
	if swallow {
		s.rest = c.After(npTabSwipeRest, func() { s.reset() })
	}
}

// Only infer a lift when the platform doesn't report one. Fingers can
// rest on the pad between two ScrollMoved events of the same gesture.
func (s *npTabSwipeState) armRest(c *ui.Context, phase ui.ScrollPhase) {
	s.stopRest()
	if phase == ui.ScrollNoPhase {
		s.rest = c.After(npTabSwipeRest, s.reset)
	}
}

// swallowGesture consumes the rest of the current trackpad gesture and its
// momentum, used when its first event already acted (such as waking a calm
// Now Playing view).
func (s *npTabSwipeState) swallowGesture(c *ui.Context, ev ui.ScrollEvent) {
	if !ev.Precise {
		return
	}
	if ev.Momentum || ev.Phase == ui.ScrollEnded {
		s.endGesture(c, true)
		return
	}
	if ev.Phase == ui.ScrollCanceled {
		s.reset()
		return
	}
	s.axis, s.sumX, s.sumY, s.switched, s.swallowMomentum = npTabSwipeHorizontal, 0, 0, true, false
	s.armRest(c, ev.Phase)
}

// stepNpTab moves to the tab dir steps from the current one in Now Playing,
// clamping at either end, and reports whether the tab changed.
func (a *app) stepNpTab(dir int) bool {
	if dir == 0 {
		return false
	}
	tabs := a.npTabs()
	if len(tabs) < 2 {
		return false
	}
	cur := a.npPane
	if tr := a.pl.Current(); tr != nil {
		cur = a.npPaneFor(tr)
	}
	idx := -1
	for i, t := range tabs {
		if t.pane == cur {
			idx = i
			break
		}
	}
	if idx < 0 {
		return false
	}
	next := idx + dir
	if next < 0 || next >= len(tabs) {
		return false
	}
	a.choosePane(tabs[next].pane)
	if a.more.npCalm.wake != nil {
		a.more.npCalm.wake()
	}
	return true
}

// npTabSwipeHorizontal lets the lyrics decide whether to show their
// scrollbar before passing the same event up to npTabSwipe.
func (a *app) npTabSwipeHorizontal(ev ui.ScrollEvent) bool {
	if !ev.Precise || ev.Mods != 0 || !a.npShown() {
		return false
	}
	st := &a.more.npTabSwipe
	if ev.Phase != ui.ScrollBegan {
		if st.axis == npTabSwipeHorizontal || st.switched || st.swallowMomentum && ev.Momentum {
			return true
		}
		if st.axis == npTabSwipeVertical {
			return false
		}
	}
	return abs32(ev.DX) > abs32(ev.DY)*npTabSwipeSlope
}

// npTabSwipeConsuming reports whether ev is the tail or momentum of a
// Now Playing tab-switch gesture that already switched panes, so newly
// mounted covers or the wall under the pointer do not act on the same swipe.
func (a *app) npTabSwipeConsuming(ev ui.ScrollEvent) bool {
	if !ev.Precise {
		return false
	}
	st := &a.more.npTabSwipe
	c := ui.Current()
	if ev.Momentum {
		if st.switched || st.swallowMomentum {
			st.endGesture(c, true)
			return true
		}
		return false
	}
	switch ev.Phase {
	case ui.ScrollBegan:
		st.reset()
		return false
	case ui.ScrollEnded, ui.ScrollCanceled:
		if st.switched {
			st.endGesture(c, ev.Phase == ui.ScrollEnded)
			return true
		}
		return false
	}
	if st.switched {
		st.armRest(c, ev.Phase)
		return true
	}
	if st.swallowMomentum {
		st.reset()
	}
	return false
}

// npTabSwipe switches Now Playing's tabs on a horizontal two-finger
// trackpad gesture, leaving vertical scrolling, cover flings and the
// wall's own panning alone. Controls that consume vertical scrolls call
// it first and take the event either way, so it sees each delta once.
func (a *app) npTabSwipe(ev ui.ScrollEvent) bool {
	if !ev.Precise || ev.Mods != 0 {
		return false
	}
	st := &a.more.npTabSwipe
	if !a.npShown() || a.menu.open || a.npScrub.held || a.more.queue.open || a.npCoverState.swipe != 0 || a.npCoverState.flung != 0 || len(a.npTabs()) < 2 {
		st.reset()
		return false
	}
	c := ui.Current()
	if ev.Momentum {
		if st.axis == npTabSwipeHorizontal || st.switched || st.swallowMomentum {
			st.endGesture(c, true)
			return true
		}
		return false
	}
	switch ev.Phase {
	case ui.ScrollBegan:
		st.reset()
	case ui.ScrollEnded, ui.ScrollCanceled:
		wasHoriz := st.axis == npTabSwipeHorizontal || st.switched
		st.endGesture(c, wasHoriz && ev.Phase == ui.ScrollEnded)
		return wasHoriz
	default:
		if st.swallowMomentum {
			st.reset()
		}
	}
	st.armRest(c, ev.Phase)
	if st.axis == npTabSwipeVertical {
		return false
	}
	dx, dy := ev.Distance()
	if dx == 0 && dy == 0 {
		return st.axis == npTabSwipeHorizontal
	}
	if st.axis == npTabSwipeNone {
		st.sumX += dx
		st.sumY += dy
		ax, ay := abs32(st.sumX), abs32(st.sumY)
		if ax+ay < npTabSwipeLock {
			return ax > ay*npTabSwipeSlope
		}
		if ax <= ay*npTabSwipeSlope {
			st.axis = npTabSwipeVertical
			return false
		}
		st.axis = npTabSwipeHorizontal
	} else {
		st.sumX += dx
	}
	if st.switched {
		return true
	}
	switch {
	case st.sumX >= npTabSwipeStep:
		if a.stepNpTab(1) {
			st.switched = true
		} else {
			st.sumX = 0
		}
	case st.sumX <= -npTabSwipeStep:
		if a.stepNpTab(-1) {
			st.switched = true
		} else {
			st.sumX = 0
		}
	}
	return true
}
