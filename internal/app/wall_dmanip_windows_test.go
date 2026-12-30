//go:build windows && (amd64 || arm64)

package app

import (
	"runtime"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// The unrailed DirectManipulation viewport attaches cleanly alongside an
// existing railed manager on the same HWND, delivers free 2D pan deltas on
// both axes through OnContentUpdated, and detaches cleanly on WM_NCDESTROY.
func TestWallDirectManipulationAttachesAndDetaches(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	coInitializeEx.Call(0, 2) // COINIT_APARTMENTTHREADED
	defer coUninitialize.Call()

	cls, _ := syscall.UTF16PtrFromString("STATIC")
	hwnd, _, err := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(cls)), 0, 0, 0, 0, 400, 300, 0, 0, 0, 0)
	if hwnd == 0 {
		t.Fatalf("CreateWindowExW failed: %v", err)
	}

	// Simulate MyGo's own railed DirectManipulation manager on the same HWND.
	var railedMgr, railedVP uintptr
	if hr, _, _ := coCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidDMManagerWall)), 0, clsctxInprocServerWDM,
		uintptr(unsafe.Pointer(&iidDMManagerWall)), uintptr(unsafe.Pointer(&railedMgr)),
	); wallDMFailed(hr) || railedMgr == 0 {
		t.Skipf("DirectManipulation unavailable: 0x%x", hr)
	}
	defer func() {
		if railedVP != 0 {
			wallDMComCall(railedVP, wdmVPAbandon)
			wallDMComCall(railedMgr, wdmMgrDeactivate, hwnd)
			wallDMRelease(railedVP)
		}
		wallDMRelease(railedMgr)
	}()
	if hr := wallDMComCall(railedMgr, wdmMgrCreateViewport, 0, hwnd, uintptr(unsafe.Pointer(&iidDMViewportWall)), uintptr(unsafe.Pointer(&railedVP))); wallDMFailed(hr) {
		t.Fatalf("railed CreateViewport failed: 0x%x", hr)
	}
	wallDMComCall(railedVP, wdmVPActivateConfiguration, wdmConfigFreePan|0x100|0x200|0x10)
	wallDMComCall(railedMgr, wdmMgrActivate, hwnd)
	wallDMComCall(railedVP, wdmVPEnable)

	var sumX, sumY float32
	var events int
	d, err := newWallDMViewport(hwnd, func(x, y float64) bool { return true }, func(dx, dy float32) {
		sumX += dx
		sumY += dy
		events++
	}, func(fn func()) {})
	if err != nil {
		t.Fatalf("newWallDMViewport failed alongside an active railed manager: %v", err)
	}

	// Animate both axes simultaneously and pump Windows messages + Update so
	// DirectManipulation delivers OnContentUpdated callbacks on this thread.
	type winMsg struct {
		hwnd   uintptr
		msg    uint32
		wp, lp uintptr
		time   uint32
		pt     wallDMPoint
	}
	peek := user32.NewProc("PeekMessageW")
	translate := user32.NewProc("TranslateMessage")
	dispatch := user32.NewProc("DispatchMessageW")
	d.zoomToRect(60, 40, true)
	for range 20 {
		var m winMsg
		for {
			r, _, _ := peek.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 1)
			if r == 0 {
				break
			}
			translate.Call(uintptr(unsafe.Pointer(&m)))
			dispatch.Call(uintptr(unsafe.Pointer(&m)))
		}
		wallDMComCall(d.update, wdmUpdate, 0)
		if events > 0 && sumX != 0 && sumY != 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if events == 0 || sumX == 0 || sumY == 0 {
		t.Fatalf("unrailed DirectManipulation did not emit 2D deltas: events=%d sumX=%v sumY=%v", events, sumX, sumY)
	}

	if _, ok := wallDMSubclasses[hwnd]; !ok {
		t.Fatal("wallDM subclass not registered")
	}
	user32.NewProc("DestroyWindow").Call(hwnd)
	if _, ok := wallDMSubclasses[hwnd]; ok {
		t.Fatal("wallDM subclass leaked after DestroyWindow")
	}
	if d.viewport != 0 || d.manager != 0 {
		t.Fatal("wallDM COM objects not released on WM_NCDESTROY")
	}
}
