//go:build windows && (amd64 || arm64)

package app

import (
	"fmt"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

// Windows precision touchpads go through MyGo's DirectManipulation viewport,
// which activates RAILS_X | RAILS_Y so horizontal or vertical gestures lock
// to that axis. On the cover wall (选歌), two-finger panning should move
// freely in both axes regardless of the initial direction. We attach a
// second DirectManipulation viewport without rails to MyGo's child surface
// window, intercept DM_POINTERHITTEST contacts over the cover wall, and feed
// the resulting 2D deltas directly into the cover wall on the main thread.

type wallDMGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

type wallDMRect struct{ Left, Top, Right, Bottom int32 }

type wallDMPoint struct{ X, Y int32 }

const (
	wmSizeWallDM          = 0x0005
	wmPointerHitTestWall  = 0x0250
	ptTouchpadWallDM      = 5
	wallDMSubclassID      = 0x434C4457 // "CLDW"
	clsctxInprocServerWDM = 1
	sOKWallDM             = 0
	eNoInterfaceWallDM    = 0x80004002

	// IDirectManipulationManager methods.
	wdmMgrActivate         = 3
	wdmMgrDeactivate       = 4
	wdmMgrGetUpdateManager = 7
	wdmMgrCreateViewport   = 8
	// IDirectManipulationUpdateManager::Update.
	wdmUpdate = 5
	// IDirectManipulationViewport methods.
	wdmVPEnable                = 3
	wdmVPSetContact            = 5
	wdmVPSetViewportRect       = 12
	wdmVPZoomToRect            = 13
	wdmVPSetViewportOptions    = 19
	wdmVPActivateConfiguration = 22
	wdmVPAddEventHandler       = 25
	wdmVPRemoveEventHandler    = 26
	wdmVPStop                  = 29
	wdmVPAbandon               = 30
	// IDirectManipulationContent::GetContentTransform.
	wdmContentGetTransform = 9
	// IUnknown::Release.
	wdmUnknownRelease = 2

	// INTERACTION | TRANSLATION_X | TRANSLATION_Y | TRANSLATION_INERTIA
	// Intentionally omits RAILS_X (0x100), RAILS_Y (0x200) and SCALING (0x10)
	// so every two-finger gesture on the cover wall pans freely in 2D.
	wdmConfigFreePan = 0x1 | 0x2 | 0x4 | 0x20
	wdmManualUpdate  = 0x2

	// DIRECTMANIPULATION_STATUS.
	wdmRunning = 3
	wdmInertia = 4
	wdmReady   = 5

	// DIRECTMANIPULATION_INTERACTION_TYPE.
	wdmInteractionBegin = 0
	wdmInteractionEnd   = 100
)

var (
	comctl32WallDM              = syscall.NewLazyDLL("comctl32.dll")
	procSetWindowSubclassWallDM = comctl32WallDM.NewProc("SetWindowSubclass")
	procDefSubclassProcWallDM   = comctl32WallDM.NewProc("DefSubclassProc")
	procRemoveWindowSubclassWDM = comctl32WallDM.NewProc("RemoveWindowSubclass")
	procGetPointerTypeWallDM    = user32.NewProc("GetPointerType")
	procScreenToClientWallDM    = user32.NewProc("ScreenToClient")
	procGetClientRectWallDM     = user32.NewProc("GetClientRect")
	procGetDpiForWindowWallDM   = user32.NewProc("GetDpiForWindow")

	clsidDMManagerWall = wallDMGUID{0x54e211b6, 0x3650, 0x4f75, [8]byte{0x83, 0x34, 0xfa, 0x35, 0x95, 0x98, 0xe1, 0xc5}}
	iidDMManagerWall   = wallDMGUID{0xfbf5d3b4, 0x70c7, 0x4163, [8]byte{0x93, 0x22, 0x5a, 0x6f, 0x66, 0x0d, 0x6f, 0xbc}}
	iidDMUpdateWall    = wallDMGUID{0xb0ae62fd, 0xbe34, 0x46e7, [8]byte{0x9c, 0xaa, 0xd3, 0x61, 0xfa, 0xcb, 0xb9, 0xcc}}
	iidDMViewportWall  = wallDMGUID{0x28b85a3d, 0x60a0, 0x48bd, [8]byte{0x9b, 0xa1, 0x5c, 0xe8, 0xd9, 0xea, 0x3a, 0x6d}}
	iidDMVPHandlerWall = wallDMGUID{0x952121da, 0xd69f, 0x45f9, [8]byte{0xb0, 0xf9, 0xf2, 0x39, 0x44, 0x32, 0x1a, 0x6d}}
	iidDMInteractWall  = wallDMGUID{0xe43f45b8, 0x42b4, 0x403e, [8]byte{0xb1, 0xf2, 0x27, 0x3b, 0x8f, 0x51, 0x08, 0x30}}

	wallDMOnce         sync.Once
	wallDMVtbl         [6]uintptr
	wallDMInteractVtbl [4]uintptr
	wallDMSubclassProc uintptr
	wallDMZoomToRect   func(viewport uintptr, left, top, right, bottom float32, animate int32) uintptr
	wallDMHandlers     = map[uintptr]*wallDMHandler{}
	wallDMSubclasses   = map[uintptr]*wallDMViewport{}
)

type wallDMHandler struct {
	vtbl        *[6]uintptr
	interaction *[4]uintptr
	refs        int32
	d           *wallDMViewport
}

func (h *wallDMHandler) release() uintptr {
	if h.refs--; h.refs == 0 {
		delete(wallDMHandlers, uintptr(unsafe.Pointer(h)))
	}
	return uintptr(h.refs)
}

type wallDMTracker struct {
	x, y float32
}

func (t *wallDMTracker) status(current, previous int32) (reset bool) {
	if current == previous {
		return false
	}
	if current == wdmReady {
		reset = t.x != 0 || t.y != 0
		t.x, t.y = 0, 0
	}
	return reset
}

func (t *wallDMTracker) content(x, y float32) (dx, dy float32, ok bool) {
	if x == t.x && y == t.y {
		return 0, 0, false
	}
	dx, dy = x-t.x, y-t.y
	t.x, t.y = x, y
	return dx, dy, true
}

type wallDMViewport struct {
	hwnd                      uintptr
	manager, update, viewport uintptr
	handler                   *wallDMHandler
	cookie                    uint32
	tracker                   wallDMTracker
	width, height             int32
	interacting, moving       bool
	stop                      chan struct{}
	pending                   atomic.Bool

	want  func(x, y float64) bool
	onPan func(dx, dy float32)
	post  func(func())
}

func wallDMFailed(hr uintptr) bool { return int32(hr) < 0 }

func wallDMNative(p uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&p)) }

func wallDMComCall(obj uintptr, method int, args ...uintptr) uintptr {
	vtbl := *(*uintptr)(wallDMNative(obj))
	fn := *(*uintptr)(unsafe.Add(wallDMNative(vtbl), method*int(unsafe.Sizeof(uintptr(0)))))
	all := make([]uintptr, 0, len(args)+1)
	all = append(all, obj)
	all = append(all, args...)
	r, _, _ := syscall.SyscallN(fn, all...)
	return r
}

func wallDMRelease(obj uintptr) {
	if obj != 0 {
		wallDMComCall(obj, wdmUnknownRelease)
	}
}

func wallDMInitCallbacks() {
	wallDMOnce.Do(func() {
		handler := func(this uintptr) *wallDMHandler { return wallDMHandlers[this] }
		second := func(this uintptr) uintptr { return this - unsafe.Sizeof(uintptr(0)) }
		query := func(h *wallDMHandler, riid, out uintptr) uintptr {
			if h == nil {
				*(*uintptr)(wallDMNative(out)) = 0
				return eNoInterfaceWallDM
			}
			switch *(*wallDMGUID)(wallDMNative(riid)) {
			case iidDMVPHandlerWall:
				*(*uintptr)(wallDMNative(out)) = uintptr(unsafe.Pointer(h))
			case iidDMInteractWall:
				*(*uintptr)(wallDMNative(out)) = uintptr(unsafe.Pointer(&h.interaction))
			default:
				if *(*wallDMGUID)(wallDMNative(riid)) == (wallDMGUID{0, 0, 0, [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}) {
					*(*uintptr)(wallDMNative(out)) = uintptr(unsafe.Pointer(h))
					h.refs++
					return sOKWallDM
				}
				*(*uintptr)(wallDMNative(out)) = 0
				return eNoInterfaceWallDM
			}
			h.refs++
			return sOKWallDM
		}
		addRef := func(h *wallDMHandler) uintptr {
			h.refs++
			return uintptr(h.refs)
		}
		wallDMVtbl = [6]uintptr{
			syscall.NewCallback(func(this, riid, out uintptr) uintptr { return query(handler(this), riid, out) }),
			syscall.NewCallback(func(this uintptr) uintptr { return addRef(handler(this)) }),
			syscall.NewCallback(func(this uintptr) uintptr { return handler(this).release() }),
			// OnViewportStatusChanged(viewport, current, previous)
			syscall.NewCallback(func(this, viewport, current, previous uintptr) uintptr {
				if h := handler(this); h != nil && h.d != nil {
					h.d.statusChanged(int32(uint32(current)), int32(uint32(previous)))
				}
				return sOKWallDM
			}),
			// OnViewportUpdated(viewport)
			syscall.NewCallback(func(this, viewport uintptr) uintptr { return sOKWallDM }),
			// OnContentUpdated(viewport, content)
			syscall.NewCallback(func(this, viewport, content uintptr) uintptr {
				if h := handler(this); h != nil && h.d != nil && content != 0 {
					h.d.contentUpdated(content)
				}
				return sOKWallDM
			}),
		}
		wallDMInteractVtbl = [4]uintptr{
			syscall.NewCallback(func(this, riid, out uintptr) uintptr {
				return query(handler(second(this)), riid, out)
			}),
			syscall.NewCallback(func(this uintptr) uintptr { return addRef(handler(second(this))) }),
			syscall.NewCallback(func(this uintptr) uintptr { return handler(second(this)).release() }),
			// OnInteraction(viewport, interaction)
			syscall.NewCallback(func(this, viewport, interaction uintptr) uintptr {
				if h := handler(second(this)); h != nil && h.d != nil {
					switch int32(uint32(interaction)) {
					case wdmInteractionBegin:
						h.d.interacting = true
					case wdmInteractionEnd:
						h.d.interacting = false
					}
					h.d.tick()
				}
				return sOKWallDM
			}),
		}
		wallDMSubclassProc = syscall.NewCallback(func(hwnd, msg, wp, lp, uid, ref uintptr) uintptr {
			d := wallDMSubclasses[hwnd]
			if d != nil {
				switch msg {
				case wmSizeWallDM:
					d.resize(int32(uint16(lp)), int32(uint16(lp>>16)))
				case wmPointerHitTestWall:
					if d.hitTest(wp) {
						return 0
					}
				case wmNCDestroy:
					d.detach()
				}
			}
			r, _, _ := procDefSubclassProcWallDM.Call(hwnd, msg, wp, lp)
			return r
		})
	})
}

func newWallDMViewport(hwnd uintptr, want func(x, y float64) bool, onPan func(dx, dy float32), post func(func())) (*wallDMViewport, error) {
	if hwnd == 0 {
		return nil, fmt.Errorf("zero hwnd")
	}
	if err := procSetWindowSubclassWallDM.Find(); err != nil {
		return nil, fmt.Errorf("SetWindowSubclass: %w", err)
	}
	if err := procGetPointerTypeWallDM.Find(); err != nil {
		return nil, fmt.Errorf("GetPointerType: %w", err)
	}
	wallDMInitCallbacks()
	var manager uintptr
	if hr, _, _ := coCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidDMManagerWall)), 0, clsctxInprocServerWDM,
		uintptr(unsafe.Pointer(&iidDMManagerWall)), uintptr(unsafe.Pointer(&manager)),
	); wallDMFailed(hr) || manager == 0 {
		return nil, fmt.Errorf("CoCreateInstance: 0x%x", hr)
	}
	d := &wallDMViewport{hwnd: hwnd, manager: manager, want: want, onPan: onPan, post: post}
	ok := false
	defer func() {
		if !ok {
			d.close()
		}
	}()
	if hr := wallDMComCall(manager, wdmMgrGetUpdateManager, uintptr(unsafe.Pointer(&iidDMUpdateWall)), uintptr(unsafe.Pointer(&d.update))); wallDMFailed(hr) || d.update == 0 {
		return nil, fmt.Errorf("GetUpdateManager: 0x%x", hr)
	}
	if hr := wallDMComCall(manager, wdmMgrCreateViewport, 0, hwnd, uintptr(unsafe.Pointer(&iidDMViewportWall)), uintptr(unsafe.Pointer(&d.viewport))); wallDMFailed(hr) || d.viewport == 0 {
		return nil, fmt.Errorf("CreateViewport: 0x%x", hr)
	}
	if hr := wallDMComCall(d.viewport, wdmVPActivateConfiguration, wdmConfigFreePan); wallDMFailed(hr) {
		return nil, fmt.Errorf("ActivateConfiguration: 0x%x", hr)
	}
	if hr := wallDMComCall(d.viewport, wdmVPSetViewportOptions, wdmManualUpdate); wallDMFailed(hr) {
		return nil, fmt.Errorf("SetViewportOptions: 0x%x", hr)
	}
	var cr wallDMRect
	procGetClientRectWallDM.Call(hwnd, uintptr(unsafe.Pointer(&cr)))
	d.width, d.height = cr.Right-cr.Left, cr.Bottom-cr.Top
	if d.width <= 0 || d.height <= 0 {
		d.width, d.height = 1000, 1000
	}
	r := wallDMRect{Right: d.width, Bottom: d.height}
	if hr := wallDMComCall(d.viewport, wdmVPSetViewportRect, uintptr(unsafe.Pointer(&r))); wallDMFailed(hr) {
		return nil, fmt.Errorf("SetViewportRect: 0x%x", hr)
	}
	h := &wallDMHandler{vtbl: &wallDMVtbl, interaction: &wallDMInteractVtbl, refs: 1, d: d}
	wallDMHandlers[uintptr(unsafe.Pointer(h))] = h
	d.handler = h
	if hr := wallDMComCall(d.viewport, wdmVPAddEventHandler, hwnd, uintptr(unsafe.Pointer(h)), uintptr(unsafe.Pointer(&d.cookie))); wallDMFailed(hr) {
		d.cookie = 0
		return nil, fmt.Errorf("AddEventHandler: 0x%x", hr)
	}
	if hr := wallDMComCall(manager, wdmMgrActivate, hwnd); wallDMFailed(hr) {
		return nil, fmt.Errorf("Activate: 0x%x", hr)
	}
	if hr := wallDMComCall(d.viewport, wdmVPEnable); wallDMFailed(hr) {
		wallDMComCall(manager, wdmMgrDeactivate, hwnd)
		return nil, fmt.Errorf("Enable: 0x%x", hr)
	}
	wallDMSubclasses[hwnd] = d
	if ret, _, err := procSetWindowSubclassWallDM.Call(hwnd, wallDMSubclassProc, wallDMSubclassID, 0); ret == 0 {
		delete(wallDMSubclasses, hwnd)
		return nil, fmt.Errorf("SetWindowSubclass call: %w", err)
	}
	ok = true
	return d, nil
}

func (d *wallDMViewport) detach() {
	if d == nil {
		return
	}
	hwnd := d.hwnd
	delete(wallDMSubclasses, hwnd)
	if hwnd != 0 && procRemoveWindowSubclassWDM.Find() == nil {
		procRemoveWindowSubclassWDM.Call(hwnd, wallDMSubclassProc, wallDMSubclassID)
	}
	d.close()
}

func (d *wallDMViewport) close() {
	if d == nil {
		return
	}
	d.interacting, d.moving = false, false
	d.tick()
	if d.viewport != 0 {
		if d.cookie != 0 {
			wallDMComCall(d.viewport, wdmVPStop)
			wallDMComCall(d.viewport, wdmVPRemoveEventHandler, uintptr(d.cookie))
			d.cookie = 0
		}
		wallDMComCall(d.viewport, wdmVPAbandon)
		if d.manager != 0 {
			wallDMComCall(d.manager, wdmMgrDeactivate, d.hwnd)
		}
	}
	if h := d.handler; h != nil {
		h.d = nil
		h.release()
		d.handler = nil
	}
	wallDMRelease(d.viewport)
	wallDMRelease(d.update)
	wallDMRelease(d.manager)
	d.viewport, d.update, d.manager = 0, 0, 0
}

func (d *wallDMViewport) resize(width, height int32) {
	if d == nil || d.viewport == 0 || width <= 0 || height <= 0 || width == d.width && height == d.height {
		return
	}
	d.width, d.height = width, height
	if wallDMFailed(wallDMComCall(d.viewport, wdmVPStop)) {
		return
	}
	r := wallDMRect{Right: width, Bottom: height}
	wallDMComCall(d.viewport, wdmVPSetViewportRect, uintptr(unsafe.Pointer(&r)))
}

func (d *wallDMViewport) dpi() int {
	if procGetDpiForWindowWallDM.Find() == nil {
		if v, _, _ := procGetDpiForWindowWallDM.Call(d.hwnd); v > 0 {
			return int(v)
		}
	}
	return 96
}

func (d *wallDMViewport) toDIP(v int32) float64 { return float64(v) * 96 / float64(d.dpi()) }

func (d *wallDMViewport) hitTest(wp uintptr) bool {
	if d == nil || d.viewport == 0 {
		return false
	}
	id := uint32(uint16(wp))
	var kind uint32
	if r, _, _ := procGetPointerTypeWallDM.Call(uintptr(id), uintptr(unsafe.Pointer(&kind))); r == 0 || kind != ptTouchpadWallDM {
		return false
	}
	var pt wallDMPoint
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procScreenToClientWallDM.Call(d.hwnd, uintptr(unsafe.Pointer(&pt)))
	if d.want != nil && !d.want(d.toDIP(pt.X), d.toDIP(pt.Y)) {
		return false
	}
	return !wallDMFailed(wallDMComCall(d.viewport, wdmVPSetContact, uintptr(id)))
}

func (d *wallDMViewport) statusChanged(current, previous int32) {
	d.moving = current == wdmRunning || current == wdmInertia
	if d.tracker.status(current, previous) {
		d.zoomToRect(0, 0, false)
	}
	d.tick()
}

func (d *wallDMViewport) zoomToRect(x, y float32, animate bool) {
	if d.viewport == 0 {
		return
	}
	if wallDMZoomToRect == nil {
		vtbl := *(*uintptr)(wallDMNative(d.viewport))
		fn := *(*uintptr)(unsafe.Add(wallDMNative(vtbl), wdmVPZoomToRect*int(unsafe.Sizeof(uintptr(0)))))
		purego.RegisterFunc(&wallDMZoomToRect, fn)
	}
	var anim int32
	if animate {
		anim = 1
	}
	wallDMZoomToRect(d.viewport, x, y, x+float32(d.width), y+float32(d.height), anim)
}

func (d *wallDMViewport) contentUpdated(content uintptr) {
	var m [6]float32
	if wallDMFailed(wallDMComCall(content, wdmContentGetTransform, uintptr(unsafe.Pointer(&m[0])), 6)) {
		return
	}
	dx, dy, ok := d.tracker.content(m[4], m[5])
	if !ok || d.onPan == nil {
		return
	}
	scale := 96 / float32(d.dpi())
	d.onPan(-dx*scale, -dy*scale)
}

func (d *wallDMViewport) tick() {
	on := (d.interacting || d.moving) && d.update != 0
	if on == (d.stop != nil) {
		return
	}
	if !on {
		close(d.stop)
		d.stop = nil
		return
	}
	stop := make(chan struct{})
	d.stop = stop
	go func() {
		// 120 Hz polling keeps high-refresh displays smooth while remaining
		// active only during an ongoing cover-wall touch/inertia gesture.
		t := time.NewTicker(time.Second / 120)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				if d.pending.CompareAndSwap(false, true) && d.post != nil {
					d.post(d.updateNow)
				}
			}
		}
	}()
}

func (d *wallDMViewport) updateNow() {
	d.pending.Store(false)
	if d.stop != nil && d.update != 0 {
		wallDMComCall(d.update, wdmUpdate, 0)
	}
}

// initWallFreePan attaches an unrailed DirectManipulation viewport to the
// window's MyGoSurface child so two-finger trackpad gestures over the cover
// wall pan freely in both axes without Windows rail locking.
func (a *app) initWallFreePan() {
	if a.win == nil {
		return
	}
	parent := a.win.NativeHandle()
	if parent == 0 {
		return
	}
	cls, _ := syscall.UTF16PtrFromString("MyGoSurface")
	surfaceHWND, _, _ := procFindWindowExW.Call(parent, 0, uintptr(unsafe.Pointer(cls)), 0)
	if surfaceHWND == 0 {
		return
	}
	_, _ = newWallDMViewport(
		surfaceHWND,
		a.wallFreePanAt,
		func(dx, dy float32) {
			if pan := a.wallState.freePan; pan != nil {
				pan(dx, dy)
			}
		},
		a.win.Update,
	)
}
