//go:build windows

// Package nativeui implements the tool's desktop window with plain Win32
// calls — no cgo, no third-party GUI toolkit.
package nativeui

import (
	"fmt"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modUser32   = windows.NewLazySystemDLL("user32.dll")
	modKernel32 = windows.NewLazySystemDLL("kernel32.dll")
	modGdi32    = windows.NewLazySystemDLL("gdi32.dll")
	modComctl32 = windows.NewLazySystemDLL("comctl32.dll")

	procRegisterClassExW       = modUser32.NewProc("RegisterClassExW")
	procCreateWindowExW        = modUser32.NewProc("CreateWindowExW")
	procDefWindowProcW         = modUser32.NewProc("DefWindowProcW")
	procDestroyWindow          = modUser32.NewProc("DestroyWindow")
	procShowWindow             = modUser32.NewProc("ShowWindow")
	procUpdateWindow           = modUser32.NewProc("UpdateWindow")
	procGetMessageW            = modUser32.NewProc("GetMessageW")
	procTranslateMessage       = modUser32.NewProc("TranslateMessage")
	procDispatchMessageW       = modUser32.NewProc("DispatchMessageW")
	procPostQuitMessage        = modUser32.NewProc("PostQuitMessage")
	procSendMessageW           = modUser32.NewProc("SendMessageW")
	procSetWindowTextW         = modUser32.NewProc("SetWindowTextW")
	procGetWindowTextW         = modUser32.NewProc("GetWindowTextW")
	procMoveWindow             = modUser32.NewProc("MoveWindow")
	procGetClientRect          = modUser32.NewProc("GetClientRect")
	procGetDpiForWindow        = modUser32.NewProc("GetDpiForWindow")
	procGetDpiForSystem        = modUser32.NewProc("GetDpiForSystem")
	procSetProcessDpiAwareness = modUser32.NewProc("SetProcessDpiAwarenessContext")
	procSetProcessDPIAware     = modUser32.NewProc("SetProcessDPIAware")
	procEnableWindow           = modUser32.NewProc("EnableWindow")
	procSetFocus               = modUser32.NewProc("SetFocus")
	procMessageBoxW            = modUser32.NewProc("MessageBoxW")
	procLoadCursorW            = modUser32.NewProc("LoadCursorW")
	procLoadIconW              = modUser32.NewProc("LoadIconW")
	procLoadImageW             = modUser32.NewProc("LoadImageW")
	procAdjustWindowRectEx     = modUser32.NewProc("AdjustWindowRectEx")
	procCreatePopupMenu        = modUser32.NewProc("CreatePopupMenu")
	procAppendMenuW            = modUser32.NewProc("AppendMenuW")
	procTrackPopupMenu         = modUser32.NewProc("TrackPopupMenu")
	procDestroyMenu            = modUser32.NewProc("DestroyMenu")
	procGetCursorPos           = modUser32.NewProc("GetCursorPos")
	procSetForegroundWindow    = modUser32.NewProc("SetForegroundWindow")
	procInvalidateRect         = modUser32.NewProc("InvalidateRect")
	procGetSysColor            = modUser32.NewProc("GetSysColor")
	procFillRect               = modUser32.NewProc("FillRect")
	procSetBkMode              = modGdi32.NewProc("SetBkMode")
	procSetTextColor           = modGdi32.NewProc("SetTextColor")
	procCreateSolidBrush       = modGdi32.NewProc("CreateSolidBrush")
	procDeleteObject           = modGdi32.NewProc("DeleteObject")
	procCreateFontW            = modGdi32.NewProc("CreateFontW")
	procGetModuleHandleW       = modKernel32.NewProc("GetModuleHandleW")
	procInitCommonControlsEx   = modComctl32.NewProc("InitCommonControlsEx")
)

// Window messages used by this package.
const (
	wmCreate         = 0x0001
	wmDestroy        = 0x0002
	wmClose          = 0x0010
	wmSetFont        = 0x0030
	wmCommand        = 0x0111
	wmPaint          = 0x000F
	wmKeyDown        = 0x0100
	wmKeyUp          = 0x0101
	wmSysKeyDown     = 0x0104
	wmSysKeyUp       = 0x0105
	wmSysChar        = 0x0106
	wmChar           = 0x0102
	wmCtlColorStatic = 0x0138
	wmCtlColorBtn    = 0x0139
	wmCtlColorEdit   = 0x0133
)

// Window styles / flags used here.
const (
	wsOverlapped  = 0x00000000
	wsCaption     = 0x00C00000
	wsSysMenu     = 0x00080000
	wsMinimizeBox = 0x00020000
	wsChild       = 0x40000000
	wsVisible     = 0x10000000
	wsTabStop     = 0x00010000
	wsBorder      = 0x00800000
	wsVScroll     = 0x00200000

	bsPushButton    = 0x00000000
	bsDefPushButton = 0x00000001
	ssLeft          = 0x00000000
	ssRight         = 0x00000002
	esReadOnly      = 0x00000800
	esLeft          = 0x00000000
	esAutoHScroll   = 0x00000080

	swShow = 5

	defaultGUIFont = 17 // DEFAULT_GUI_FONT stock object

	csVRedraw = 0x0001
	csHRedraw = 0x0002

	idcArrow       = 32512
	idiApplication = 32512

	swpNoZOrder = 0x0004

	mfString       = 0x00000000
	mfPopup        = 0x00000010
	imageIcon      = 1
	lrLoadFromFile = 0x00000010
	lrShared       = 0x00008000
	lrDefaultSize  = 0x00000040
	mfGrayed       = 0x00000001
	mfSeparator    = 0x00000800
	tpmLeftAlign   = 0x0000
	tpmRightAlign  = 0x0008
	tpmTopAlign    = 0x0000
	tpmReturnCmd   = 0x0100

	// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2
	dpiAwarenessPerMonitorV2 = ^uintptr(3) // (HANDLE)-4

	iccListviewClasses = 0x00000001
)

type wndClassExW struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   windows.Handle
	Icon       windows.Handle
	Cursor     windows.Handle
	Background windows.Handle
	MenuName   *uint16
	ClassName  *uint16
	IconSmall  windows.Handle
}

type msgT struct {
	Hwnd    windows.Handle
	Message uint32
	_       uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      struct{ X, Y int32 }
}

type rect struct{ Left, Top, Right, Bottom int32 }

func (r rect) width() int  { return int(r.Right - r.Left) }
func (r rect) height() int { return int(r.Bottom - r.Top) }

type point struct{ X, Y int32 }

func utf16Ptr(s string) *uint16 {
	p, err := windows.UTF16PtrFromString(s)
	if err != nil {
		return nil
	}
	return p
}

func initCommonControls() {
	var icc struct {
		Size uint32
		ICC  uint32
	}
	icc.Size = uint32(unsafe.Sizeof(icc))
	icc.ICC = 0x000000FF // ICC_WIN95_CLASSES | ...
	procInitCommonControlsEx.Call(uintptr(unsafe.Pointer(&icc)))
}

// setProcessDPIAware makes the process per-monitor DPI aware so that the
// layout scales instead of being bitmap-stretched, and returns the resulting
// DPI of the primary display.
func setProcessDPIAware() {
	r, _, err := procSetProcessDpiAwareness.Call(dpiAwarenessPerMonitorV2)
	if r == 0 {
		// Older systems: fall back to the system-DPI-aware mode.
		if r2, _, err2 := procSetProcessDPIAware.Call(); r2 == 0 {
			dbgUI("SetProcessDpiAwarenessContext: %v; SetProcessDPIAware: %v", err, err2)
		}
	}
}

func moduleHandle() windows.Handle {
	h, _, _ := procGetModuleHandleW.Call(0)
	return windows.Handle(h)
}

func registerClass(name string, proc uintptr) (uint16, error) {
	cls := wndClassExW{
		Style:      csHRedraw | csVRedraw,
		WndProc:    proc,
		Instance:   moduleHandle(),
		Background: windows.Handle(6), // COLOR_WINDOW+1
	}
	cls.Size = uint32(unsafe.Sizeof(cls))
	cur, _, _ := procLoadCursorW.Call(0, idcArrow)
	cls.Cursor = windows.Handle(cur)
	cls.Icon = loadAppIcon(0)
	cls.IconSmall = loadAppIcon(0)
	cls.ClassName = utf16Ptr(name)
	atom, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&cls)))
	if atom == 0 {
		return 0, err
	}
	return uint16(atom), nil
}

func createWindow(class, title string, style, exStyle uint32, x, y, w, h int, parent windows.Handle, id int) windows.Handle {
	var idOrMenu uintptr
	if parent != 0 {
		idOrMenu = uintptr(id)
	}
	hwnd, _, _ := procCreateWindowExW.Call(
		uintptr(exStyle), uintptr(unsafe.Pointer(utf16Ptr(class))), uintptr(unsafe.Pointer(utf16Ptr(title))),
		uintptr(style), uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		uintptr(parent), idOrMenu, uintptr(moduleHandle()), 0)
	return windows.Handle(hwnd)
}

// iconModule is the module whose RT_GROUP_ICON resource is used: the .exe.
var iconModule uintptr

// loadAppIcon loads the pedal icon embedded in the executable (see
// cmd/sfs/app.ico and the rsrc step in the Makefile). It tries the module's
// icon resources, then the .exe file itself, and finally the stock icon.
func loadAppIcon(size int) windows.Handle {
	if iconModule != 0 {
		for id := uintptr(1); id <= 8; id++ {
			h, _, _ := procLoadImageW.Call(iconModule, id, imageIcon,
				uintptr(size), uintptr(size), lrShared)
			if h != 0 {
				return windows.Handle(h)
			}
		}
	}
	if exe, err := os.Executable(); err == nil {
		if p, err := windows.UTF16PtrFromString(exe); err == nil {
			h, _, _ := procLoadImageW.Call(0, uintptr(unsafe.Pointer(p)), imageIcon,
				uintptr(size), uintptr(size), lrLoadFromFile|lrShared)
			if h != 0 {
				return windows.Handle(h)
			}
		}
	}
	h, _, _ := procLoadIconW.Call(0, idiApplication)
	return windows.Handle(h)
}

func defWindowProc(hwnd windows.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	r, _, _ := procDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}

func sendMessage(hwnd windows.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	r, _, _ := procSendMessageW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}

func setWindowText(hwnd windows.Handle, s string) {
	procSetWindowTextW.Call(uintptr(hwnd), uintptr(unsafe.Pointer(utf16Ptr(s))))
}

func getWindowText(hwnd windows.Handle) string {
	buf := make([]uint16, 512)
	procGetWindowTextW.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return windows.UTF16ToString(buf)
}

func moveWindow(hwnd windows.Handle, x, y, w, h int, repaint bool) {
	r := uintptr(0)
	if repaint {
		r = 1
	}
	procMoveWindow.Call(uintptr(hwnd), uintptr(x), uintptr(y), uintptr(w), uintptr(h), r)
}

func clientRect(hwnd windows.Handle) rect {
	var r rect
	procGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&r)))
	return r
}

func systemDPI() int {
	dpi, _, _ := procGetDpiForSystem.Call()
	if dpi == 0 {
		return 96
	}
	return int(dpi)
}

func dpiOf(hwnd windows.Handle) int {
	dpi, _, _ := procGetDpiForWindow.Call(uintptr(hwnd))
	if dpi == 0 {
		return 96
	}
	return int(dpi)
}

func enableWindow(hwnd windows.Handle, enable bool) {
	e := uintptr(0)
	if enable {
		e = 1
	}
	procEnableWindow.Call(uintptr(hwnd), e)
}

func setFocus(hwnd windows.Handle) { procSetFocus.Call(uintptr(hwnd)) }

func createFont(px int, bold bool) windows.Handle {
	weight := 400
	if bold {
		weight = 600
	}
	h, _, _ := procCreateFontW.Call(
		uintptr(-px), 0, 0, 0, uintptr(weight),
		0, 0, 0, 1 /*DEFAULT_CHARSET*/, 0, 0, 5 /*CLEARTYPE_QUALITY*/, 0,
		uintptr(unsafe.Pointer(utf16Ptr("Segoe UI"))))
	return windows.Handle(h)
}

func deleteObject(h windows.Handle) { procDeleteObject.Call(uintptr(h)) }

func messageBox(hwnd windows.Handle, text, title string, flags uint32) int {
	r, _, _ := procMessageBoxW.Call(uintptr(hwnd),
		uintptr(unsafe.Pointer(utf16Ptr(text))), uintptr(unsafe.Pointer(utf16Ptr(title))), uintptr(flags))
	return int(r)
}

func systemColor(index int) uintptr {
	c, _, _ := procGetSysColor.Call(uintptr(index))
	return c
}

func createSolidBrush(color uintptr) windows.Handle {
	h, _, _ := procCreateSolidBrush.Call(color)
	return windows.Handle(h)
}

func fillRect(hdc windows.Handle, r *rect, brush windows.Handle) {
	procFillRect.Call(uintptr(hdc), uintptr(unsafe.Pointer(r)), uintptr(brush))
}

func setBkMode(hdc windows.Handle, mode int32)   { procSetBkMode.Call(uintptr(hdc), uintptr(mode)) }
func setTextColor(hdc windows.Handle, c uintptr) { procSetTextColor.Call(uintptr(hdc), c) }

func adjustWindowRect(r *rect, style, exStyle uint32) {
	procAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(r)), uintptr(style), 0, uintptr(exStyle))
}

func dbgUI(format string, a ...any) {
	if os.Getenv("SFS_DEBUG") == "" {
		return
	}
	f, err := os.OpenFile(filepath.Join(os.TempDir(), "sfs-ui.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, format+"\n", a...)
}

// popupMenu is a small helper around CreatePopupMenu/TrackPopupMenu.
type popupMenu struct{ h windows.Handle }

func newPopupMenu() *popupMenu {
	h, _, _ := procCreatePopupMenu.Call()
	return &popupMenu{h: windows.Handle(h)}
}

func (m *popupMenu) add(id int, text string) {
	procAppendMenuW.Call(uintptr(m.h), mfString, uintptr(id), uintptr(unsafe.Pointer(utf16Ptr(text))))
}

func (m *popupMenu) addSeparator() {
	procAppendMenuW.Call(uintptr(m.h), mfSeparator, 0, 0)
}

// track shows the menu at the cursor and returns the chosen command id.
func (m *popupMenu) track(owner windows.Handle) int {
	var p point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	procSetForegroundWindow.Call(uintptr(owner))
	r, _, _ := procTrackPopupMenu.Call(uintptr(m.h), tpmLeftAlign|tpmReturnCmd,
		uintptr(p.X), uintptr(p.Y), 0, uintptr(owner), 0)
	return int(r)
}

func (m *popupMenu) destroy() { procDestroyMenu.Call(uintptr(m.h)) }
