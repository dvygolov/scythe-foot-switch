//go:build windows

package winhid

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modUser32           = windows.NewLazySystemDLL("user32.dll")
	modShell32          = windows.NewLazySystemDLL("shell32.dll")
	procShellExecuteExW = modShell32.NewProc("ShellExecuteExW")

	procSetWindowsHookExW   = modUser32.NewProc("SetWindowsHookExW")
	procCallNextHookEx      = modUser32.NewProc("CallNextHookEx")
	procUnhookWindowsHookEx = modUser32.NewProc("UnhookWindowsHookEx")
	procGetMessageW         = modUser32.NewProc("GetMessageW")
	procPostThreadMessageW  = modUser32.NewProc("PostThreadMessageW")
	procGetCurrentThreadId  = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetCurrentThreadId")
	procTranslateMessage    = modUser32.NewProc("TranslateMessage")
	procDispatchMessageW    = modUser32.NewProc("DispatchMessageW")
)

// IsElevated reports whether the current process runs with administrator rights.
func IsElevated() bool {
	var sid *windows.SID
	err := windows.AllocateAndInitializeSid(&windows.SECURITY_NT_AUTHORITY, 2,
		windows.SECURITY_BUILTIN_DOMAIN_RID, windows.DOMAIN_ALIAS_RID_ADMINS,
		0, 0, 0, 0, 0, 0, &sid)
	if err != nil {
		return false
	}
	defer windows.FreeSid(sid)
	tok := windows.Token(0)
	member, err := tok.IsMember(sid)
	return err == nil && member
}

// RunElevated re-launches this executable with the same arguments through the
// UAC prompt and waits for it to finish. It returns the child's exit code.
func RunElevated(args []string) (int, error) {
	exe, err := os.Executable()
	if err != nil {
		return 0, err
	}
	// Quote every argument so paths with spaces survive.
	cmdline := ""
	for i, a := range args {
		if i > 0 {
			cmdline += " "
		}
		cmdline += `"` + a + `"`
	}
	dbg("RunElevated: exe=%q params=%q", exe, cmdline)
	verb, _ := windows.UTF16PtrFromString("runas")
	file, _ := windows.UTF16PtrFromString(exe)
	params, _ := windows.UTF16PtrFromString(cmdline)
	var sei struct {
		CbSize         uint32
		FMask          uint32
		Hwnd           windows.Handle
		LpVerb         *uint16
		LpFile         *uint16
		LpParameters   *uint16
		LpDirectory    *uint16
		NShow          int32
		HInstApp       windows.Handle
		LpIDList       uintptr
		LpClass        *uint16
		HkeyClass      windows.Handle
		DwHotKey       uint32
		HIconOrMonitor windows.Handle
		HProcess       windows.Handle
	}
	sei.CbSize = uint32(unsafe.Sizeof(sei))
	sei.FMask = 0x00000040 // SEE_MASK_NOCLOSEPROCESS
	sei.LpVerb = verb
	sei.LpFile = file
	sei.LpParameters = params
	sei.NShow = 1 // SW_SHOWNORMAL
	// ShellExecuteExW returns TRUE/FALSE (unlike ShellExecuteW, which returns
	// an HINSTANCE-like error code).
	r, _, _ := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&sei)))
	if r == 0 {
		err := syscall.GetLastError()
		if err == windows.ERROR_CANCELLED {
			return 0, errors.New("the UAC prompt was declined")
		}
		return 0, fmt.Errorf("ShellExecuteEx(runas): %w", err)
	}
	if sei.HProcess != 0 {
		windows.WaitForSingleObject(sei.HProcess, windows.INFINITE)
		var code uint32
		if err := windows.GetExitCodeProcess(sei.HProcess, &code); err == nil {
			windows.CloseHandle(sei.HProcess)
			return int(code), nil
		}
		windows.CloseHandle(sei.HProcess)
	}
	return 0, nil
}

// ---------------------------------------------------------------------------
// Low-level keyboard hook
// ---------------------------------------------------------------------------

// msg mirrors the Windows MSG structure (48 bytes on x64).
type msg struct {
	Hwnd    uintptr
	Message uint32
	_       uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      struct{ X, Y int32 }
}

type kbdllHookStruct struct {
	VkCode      uint32
	ScanCode    uint32
	Flags       uint32
	Time        uint32
	DwExtraInfo uintptr
}

// KeyEvent is one key press or release seen by WatchKeys.
type KeyEvent struct {
	VK       uint16
	ScanCode uint16
	Up       bool
	Injected bool
}

var keyHookCb uintptr

// WatchKeys installs a global WH_KEYBOARD_LL hook and calls fn for every key
// event until quit is closed. Keys are observed system-wide, which also covers
// HID devices Windows protects from direct reads (keyboards).
//
// The function blocks: low-level hooks are only delivered to the thread that
// installed them, so the message pump must run on the calling goroutine.
func WatchKeys(fn func(KeyEvent) bool, quit <-chan struct{}) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	// NOTE: lParam is an address supplied by user32 in the hook callbacks; the
	// uintptr -> *struct conversion is the only way to read it from Go, hence
	// the intentional unsafe conversion (go vet -unsafeptr would flag it).
	keyHookCb = syscall.NewCallback(func(nCode int32, wParam, lParam uintptr) uintptr {
		if nCode >= 0 && fn != nil {
			kb := (*kbdllHookStruct)(unsafe.Pointer(lParam))
			ev := KeyEvent{VK: uint16(kb.VkCode), ScanCode: uint16(kb.ScanCode), Injected: kb.Flags&0x10 != 0}
			switch wParam {
			case 0x0100, 0x0104: // WM_KEYDOWN, WM_SYSKEYDOWN
			case 0x0101, 0x0105: // WM_KEYUP, WM_SYSKEYUP
				ev.Up = true
			default:
				r, _, _ := procCallNextHookEx.Call(0, uintptr(nCode), wParam, lParam)
				return r
			}
			if fn(ev) {
				return 1 // swallow the key
			}
		}
		r, _, _ := procCallNextHookEx.Call(0, uintptr(nCode), wParam, lParam)
		return r
	})
	h, _, err := procSetWindowsHookExW.Call(13 /*WH_KEYBOARD_LL*/, keyHookCb, 0, 0)
	if h == 0 {
		return fmt.Errorf("SetWindowsHookEx(WH_KEYBOARD_LL): %w", err)
	}
	tid, _, _ := procGetCurrentThreadId.Call()

	go func() {
		<-quit
		procUnhookWindowsHookEx.Call(h)
		procPostThreadMessageW.Call(tid, 0x0012 /*WM_QUIT*/, 0, 0)
	}()

	var m msg
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return nil
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

// RawInputAvailable reports whether raw keyboard input can be read; it is a
// placeholder for future use.
var ErrNotElevated = errors.New("administrator rights required")

// ---------------------------------------------------------------------------
// Synthetic key input
// ---------------------------------------------------------------------------

const (
	inputKeyboard     = 1
	keyeventFKeyUp    = 0x0002
	keyeventFExtended = 0x0001
	mapvkVKToVSC      = 0
)

var (
	procSendInput     = modUser32.NewProc("SendInput")
	procMapVirtualKey = modUser32.NewProc("MapVirtualKeyW")
)

// isExtendedKey reports whether a virtual key is an "extended" key (arrows,
// navigation, right-hand modifiers, …). Such keys must be injected with
// KEYEVENTF_EXTENDEDKEY and a scan code, otherwise applications and hooks
// (AutoHotkey in particular) do not recognise them.
func isExtendedKey(vk uint16) bool {
	switch vk {
	case 0x21, 0x22, 0x23, 0x24, 0x25, 0x26, 0x27, 0x28, // pgup pgdn end home left up right down
		0x2C, 0x2D, 0x2E, 0x6F, // printscreen insert delete kp-divide
		0x5B, 0x5C, 0x5D, // lwin rwin apps
		0xA3, 0xA5: // right ctrl, right alt
		return true
	}
	return false
}

type keyboardInput struct {
	Vk        uint16
	Scan      uint16
	Flags     uint32
	Time      uint32
	ExtraInfo uintptr
}

// input mirrors the Windows INPUT structure (40 bytes on x64).
type input struct {
	Type uint32
	_    uint32
	Ki   keyboardInput
	_    [8]byte
}

// KeyStroke describes one synthetic key transition.
type KeyStroke struct {
	VK uint16
	Up bool
}

// SendKeys injects the given key strokes in order.
func SendKeys(strokes []KeyStroke) error {
	if len(strokes) == 0 {
		return nil
	}
	events := make([]input, 0, len(strokes))
	for _, s := range strokes {
		in := input{Type: inputKeyboard}
		in.Ki.Vk = s.VK
		if scan, _, _ := procMapVirtualKey.Call(uintptr(s.VK), mapvkVKToVSC); scan != 0 {
			in.Ki.Scan = uint16(scan)
		}
		if isExtendedKey(s.VK) {
			in.Ki.Flags |= keyeventFExtended
		}
		if s.Up {
			in.Ki.Flags |= keyeventFKeyUp
		}
		events = append(events, in)
	}
	n, _, err := procSendInput.Call(uintptr(len(events)), uintptr(unsafe.Pointer(&events[0])), unsafe.Sizeof(events[0]))
	if int(n) != len(events) {
		return fmt.Errorf("SendInput: injected %d of %d events: %w", int(n), len(events), err)
	}
	return nil
}
