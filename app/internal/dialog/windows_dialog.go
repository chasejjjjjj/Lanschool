//go:build windows

package dialog

import (
	"syscall"
	"unsafe"
)

var (
	user32             = syscall.NewLazyDLL("user32.dll")
	kernel32           = syscall.NewLazyDLL("kernel32.dll")
	procMessageBoxW    = user32.NewProc("MessageBoxW")
	procEnumThreadWnds = user32.NewProc("EnumThreadWindows")
	procPostMessageW   = user32.NewProc("PostMessageW")
	procGetThreadId    = kernel32.NewProc("GetCurrentThreadId")
)

const (
	mbOK        = 0x00000000
	mbYesNo     = 0x00000004
	mbIconQuest = 0x00000020
	mbTopmost   = 0x00040000
	mbSetFg     = 0x00010000
	idYes       = 6
	wmClose     = 0x0010
)

func toUTF16(s string) uintptr {
	p, _ := syscall.UTF16PtrFromString(s)
	return uintptr(unsafe.Pointer(p))
}

func messageBox(title, text string, flags uintptr) int {
	r, _, _ := procMessageBoxW.Call(0, toUTF16(text), toUTF16(title), flags)
	return int(r)
}

// AskConsent shows a blocking Yes/No dialog on the user's desktop.
func AskConsent(viewer string) bool {
	text := viewer + " wants to view your screen.\n\nAllow?"
	return messageBox("Screen share request", text, mbYesNo|mbIconQuest|mbTopmost|mbSetFg) == idYes
}

// StartIndicator shows an always-on-top "sharing" box; clicking OK stops
// the share. The returned func force-closes the box (used when the
// teacher disconnects on their own).
func StartIndicator(viewer string) (stop func()) {
	done := make(chan struct{})
	tid, _, _ := procGetThreadId.Call()
	go func() {
		messageBox("SCREEN IS BEING SHARED",
			"Your screen is being viewed by: "+viewer+"\n\nClick OK to stop sharing.",
			mbOK|mbTopmost|mbSetFg)
		close(done)
	}()
	stopped := false
	return func() {
		if stopped {
			return
		}
		stopped = true
		// Enumerate this thread's windows and post WM_CLOSE to the box.
		cb := syscall.NewCallback(func(hwnd uintptr, lparam uintptr) uintptr {
			procPostMessageW.Call(hwnd, wmClose, 0, 0)
			return 1
		})
		procEnumThreadWnds.Call(tid, cb, 0)
		<-done
	}
}
