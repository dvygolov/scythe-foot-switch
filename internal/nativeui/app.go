//go:build windows

package nativeui

import (
	"fmt"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/scythe-foot-switch/scythe-foot-switch/internal/scythe"
	"github.com/scythe-foot-switch/scythe-foot-switch/internal/winhid"
	"golang.org/x/sys/windows"
)

const (
	idSave = 200 + iota
	idRestart
	idRefresh
	idTest
)

// per-pedal control ids
const (
	idEditBase = 1000
	idCapBase  = 2000
	idMenuBase = 3000
)

// popup menu commands
const (
	cmdMouseLeft = 400 + iota
	cmdMouseRight
	cmdMouseMiddle
	cmdMouseDouble
	cmdClear
	cmdKeyBase // cmdKeyBase + index of the key in pickList
)

// captureIdleCommit is how long the capture waits after the last key before
// it takes the combination (no Enter needed, so Enter can be assigned).
const captureIdleCommit = 1200 * time.Millisecond

type row struct {
	slot      byte
	edit      windows.Handle // read-only field showing the assignment
	assignBtn windows.Handle
	menuBtn   windows.Handle
	binding   scythe.Binding
	backup    scythe.Binding // what the device reported before editing
	capturing bool
}

type app struct {
	hwnd      windows.Handle
	font      windows.Handle
	fontBold  windows.Handle
	fontSmall windows.Handle
	fontTitle windows.Handle
	brush     windows.Handle
	icon      windows.Handle
	dpi       int

	rows    []*row
	status  windows.Handle
	saveBtn windows.Handle

	client *scythe.Client

	captureRow int // nil row = 0
	pending    scythe.Binding
	captureGen int // invalidates stale idle timers

	testBtn  windows.Handle
	testQuit chan struct{}
	testDown time.Time
	testHeld time.Duration
	testDurs []time.Duration
	testTaps []time.Duration

	saveMu sync.Mutex
}

var theApp *app
var wndProcCb uintptr

func (a *app) bgColor() uintptr { return systemColor(5) } // COLOR_WINDOW

func (a *app) px(v int) int     { return v * a.dpi / 96 }
func (a *app) pt(v float64) int { return -int(float64(a.dpi) * v / 72.0) }

func (a *app) statusText(s string) { setWindowText(a.status, s) }

// Run opens the window and blocks until it is closed. It must be called from
// the main goroutine: the window and its message pump live on that thread.
func Run() error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	initCommonControls()

	iconModule, _, _ = procGetModuleHandleW.Call(0)

	a := &app{}
	theApp = a
	a.dpi = systemDPI()

	if err := registerAppClass(); err != nil {
		return err
	}

	const style = wsOverlapped | wsCaption | wsSysMenu | wsMinimizeBox
	const exStyle = 0
	r := rect{0, 0, int32(a.px(600)), int32(a.px(368))}
	adjustWindowRect(&r, style, exStyle)
	hwnd := createWindow("ScytheFootSwitchUI", "Scythe USB Foot Switch", style, exStyle,
		200, 160, r.width(), r.height(), 0, 0)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowEx failed")
	}
	a.hwnd = hwnd
	a.dpi = dpiOf(hwnd)

	a.font = createFont(a.pt(9), false)
	a.fontBold = createFont(a.pt(9), true)
	a.fontSmall = createFont(a.pt(8), false)
	a.fontTitle = createFont(a.pt(13), true)
	a.brush = createSolidBrush(a.bgColor())

	a.buildControls()

	procShowWindow.Call(uintptr(hwnd), swShow)
	procUpdateWindow.Call(uintptr(hwnd))

	a.reloadDevice()

	var msg msgT
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
	if a.client != nil {
		a.client.Close()
	}
	deleteObject(a.font)
	deleteObject(a.fontBold)
	deleteObject(a.fontSmall)
	deleteObject(a.fontTitle)
	deleteObject(a.brush)
	return nil
}

func registerAppClass() error {
	wndProcCb = windows.NewCallback(wndProc)
	_, err := registerClass("ScytheFootSwitchUI", wndProcCb)
	return err
}

func (a *app) label(text string, x, y, w, h int, font windows.Handle, align uint32) windows.Handle {
	h2 := createWindow("STATIC", text, wsChild|wsVisible|align, 0,
		a.px(x), a.px(y), a.px(w), a.px(h), a.hwnd, 0)
	sendMessage(h2, wmSetFont, uintptr(font), 1)
	return h2
}

func (a *app) button(text string, x, y, w, h int, font windows.Handle, id int) windows.Handle {
	h2 := createWindow("BUTTON", text, wsChild|wsVisible|wsTabStop|bsPushButton, 0,
		a.px(x), a.px(y), a.px(w), a.px(h), a.hwnd, id)
	sendMessage(h2, wmSetFont, uintptr(font), 1)
	return h2
}

func (a *app) edit(x, y, w, h int, id int) windows.Handle {
	h2 := createWindow("EDIT", "", wsChild|wsVisible|wsBorder|esReadOnly|esLeft|esAutoHScroll, 0,
		a.px(x), a.px(y), a.px(w), a.px(h), a.hwnd, id)
	sendMessage(h2, wmSetFont, uintptr(a.font), 1)
	return h2
}

func (a *app) buildControls() {
	a.label("Scythe USB Foot Switch", 20, 14, 480, 26, a.fontTitle, ssLeft)
	a.label("Configure the key combinations your pedal sends (0426:3011)", 20, 42, 520, 18, a.fontSmall, ssLeft)

	for i := 0; i < scythe.Pedals; i++ {
		slot := byte(i + 1)
		y := 72 + i*44
		r := &row{slot: slot}
		a.label(fmt.Sprintf("Pedal %d", slot), 20, y+6, 78, 20, a.font, ssLeft)
		r.edit = a.edit(102, y, 236, 26, idEditBase+i)
		r.assignBtn = a.button("Assign", 346, y, 108, 26, a.font, idCapBase+i)
		r.menuBtn = a.button("▾", 462, y, 34, 26, a.font, idMenuBase+i)
		a.rows = append(a.rows, r)
	}

	a.label("Pedal 1 is the single pedal of the 1-pedal model and the left pedal of the 2- and 3-pedal "+
		"models; Pedal 2 and Pedal 3 only exist on those models — leave them empty otherwise. "+
		"Assign: press the keys (modifiers + at least 1 and up to 5 keys); the combination is taken "+
		"1.2 s after the last key, Esc cancels. A modifier alone cannot be sent. Keys can also be "+
		"picked from the ▾ menu.",
		20, 72+3*44+2, 540, 52, a.fontSmall, ssLeft)

	a.saveBtn = a.button("Save to pedal", 20, 72+3*44+62, 150, 32, a.fontBold, idSave)
	a.button("Restart device", 178, 72+3*44+62, 150, 32, a.font, idRestart)
	a.testBtn = a.button("Test hold", 336, 72+3*44+62, 120, 32, a.font, idTest)
	a.button("Read again", 464, 72+3*44+62, 110, 32, a.font, idRefresh)

	a.status = a.label("", 20, 72+3*44+102, 540, 20, a.fontSmall, ssLeft)
}

// ---------------------------------------------------------------------------
// device access
// ---------------------------------------------------------------------------

func (a *app) setControlsEnabled(on bool) {
	for _, r := range a.rows {
		enableWindow(r.assignBtn, on)
		enableWindow(r.menuBtn, on)
	}
	enableWindow(a.saveBtn, on)
}

func (a *app) reloadDevice() {
	if a.client != nil {
		a.client.Close()
		a.client = nil
	}
	c, err := scythe.Open()
	if err != nil {
		for _, r := range a.rows {
			r.binding, r.backup = scythe.Undefined, scythe.Undefined
			setWindowText(r.edit, "— not assigned")
		}
		a.setControlsEnabled(false)
		a.statusText("Pedal not found. Plug it in and press “Read again”.")
		return
	}
	a.client = c
	a.setControlsEnabled(true)
	for _, r := range a.rows {
		st, err := c.Read(r.slot)
		if err != nil {
			a.statusText("Read error: " + err.Error())
			return
		}
		r.binding, r.backup = st.Binding, st.Binding
		setWindowText(r.edit, bindingText(r.binding))
	}
	a.statusText("Assignments read from the pedal.")
}

func bindingText(b scythe.Binding) string {
	if !b.Defined {
		return "— not assigned"
	}
	if b.Mouse != 0 {
		return b.String()
	}
	return b.String()
}

func (a *app) save() {
	if a.client == nil {
		a.statusText("Pedal is not connected.")
		return
	}
	target := map[byte]scythe.Binding{}
	for _, r := range a.rows {
		target[r.slot] = r.binding
	}
	a.statusText("Writing to the pedal (about 2 seconds)…")
	a.saveMu.Lock()
	err := a.client.Write(target)
	a.saveMu.Unlock()
	if err != nil {
		a.statusText("Write failed: " + err.Error())
		return
	}
	// Read back: the firmware is the authority on what it accepted.
	mismatch := ""
	for _, r := range a.rows {
		st, err := a.client.Read(r.slot)
		if err != nil {
			a.statusText("Saved, but reading back failed: " + err.Error())
			return
		}
		if st.Binding.String() != r.binding.String() {
			mismatch = fmt.Sprintf(" The pedal kept %q for %s (a modifier alone may be ignored — add a key).",
				st.Binding.String(), "Pedal "+fmt.Sprint(r.slot))
		}
		r.binding, r.backup = st.Binding, st.Binding
		setWindowText(r.edit, bindingText(r.binding))
	}
	if mismatch != "" {
		a.statusText("Saved with changes:" + mismatch)
		return
	}
	a.statusText("Saved. Re-plug the pedal or press “Restart device” to apply it.")
}

func (a *app) restart() {
	inst := ""
	if a.client != nil {
		inst = a.client.Dev().InstanceID
	}
	if inst == "" {
		a.statusText("Pedal is not connected.")
		return
	}
	a.statusText("Restarting the device (a UAC prompt may appear)…")
	if a.client != nil {
		a.client.Close()
		a.client = nil
	}
	var err error
	if winhid.IsElevated() {
		_, err = winhid.RestartDevice(inst)
	} else {
		var code int
		code, err = winhid.RunElevated([]string{"restart-owned", inst})
		if err == nil && code != 0 {
			err = fmt.Errorf("the elevated restart exited with code %d", code)
		}
	}
	if err != nil {
		a.statusText("Restart failed: " + err.Error())
		return
	}
	time.Sleep(1500 * time.Millisecond)
	a.reloadDevice()
	a.statusText("Device restarted; the new assignment is active.")
}

// ---------------------------------------------------------------------------
// capture
// ---------------------------------------------------------------------------

func (a *app) startCapture(r *row) {
	a.cancelCapture()
	a.captureRow = int(r.slot)
	a.pending = scythe.Undefined
	r.capturing = true
	setWindowText(r.edit, "press the keys…")
	setWindowText(r.assignBtn, "Done")
	setFocus(a.hwnd)
	a.statusText("Capturing for Pedal " + fmt.Sprint(r.slot) + ": press a combination, Esc cancels.")
}

func (a *app) cancelCapture() {
	if a.captureRow == 0 {
		return
	}
	r := a.rows[a.captureRow-1]
	r.capturing = false
	setWindowText(r.assignBtn, "Assign")
	setWindowText(r.edit, bindingText(r.binding))
	a.captureRow = 0
	a.captureGen++
}

func (a *app) commitCapture() {
	if a.captureRow == 0 {
		return
	}
	r := a.rows[a.captureRow-1]
	dbgUI("commit pending=%s", a.pending.String())
	a.captureGen++
	pending := a.pending
	a.cancelCapture()
	if !pending.Defined {
		return
	}
	if pending.Mouse == 0 && len(pending.Keys) == 0 {
		// The firmware has nothing to send for a bare modifier.
		a.statusText("A combination needs at least one key (a modifier alone cannot be sent).")
		return
	}
	r.binding = pending
	setWindowText(r.edit, bindingText(pending))
	a.statusText("Changed — press “Save to pedal” to write it.")
}

func (a *app) scheduleIdleCommit() {
	gen := a.captureGen
	time.AfterFunc(captureIdleCommit, func() {
		if theApp != nil && theApp.captureRow != 0 && theApp.captureGen == gen {
			dbgUI("idle commit (gen %d)", gen)
			theApp.commitCapture()
		}
	})
}

func (a *app) updateCapturePreview() {
	if a.captureRow == 0 {
		return
	}
	r := a.rows[a.captureRow-1]
	setWindowText(r.edit, bindingText(a.pending))
}

// handleKey processes a key press during capture; it reports whether the key
// was consumed.
func (a *app) handleKey(vk uint16) bool {
	if a.captureRow == 0 {
		return false
	}
	if vk == 0x1B { // Esc cancels
		a.cancelCapture()
		a.statusText("Capture cancelled.")
		return true
	}
	if mod := scythe.ModifierFromVK(vk); mod != 0 {
		a.pending.Defined = true
		a.pending.Mouse = 0
		a.pending.Mods |= mod
		a.updateCapturePreview()
		a.scheduleIdleCommit()
		return true
	}
	if u, ok := scythe.UsageFromVK(vk); ok {
		if len(a.pending.Keys) < scythe.MaxKeys {
			a.pending.Defined = true
			a.pending.Mouse = 0
			a.pending.Keys = append(a.pending.Keys, u)
		}
		a.updateCapturePreview()
		a.scheduleIdleCommit()
		return true
	}
	return true // swallow keys the pedal cannot send
}

// ---------------------------------------------------------------------------
// hold test
// ---------------------------------------------------------------------------

// startHoldTest installs a global keyboard hook and reports how long the
// pedal keeps the key down: that tells whether long-press gestures are
// possible at all (the firmware may send press and release at once).
func (a *app) startHoldTest() {
	if a.testQuit != nil {
		close(a.testQuit)
		a.testQuit = nil
		setWindowText(a.testBtn, "Test hold")
		a.statusText("Hold test stopped.")
		return
	}
	a.cancelCapture()
	a.testDurs = nil
	a.testDown = time.Time{}
	a.testQuit = make(chan struct{})
	quit := a.testQuit
	setWindowText(a.testBtn, "Stop test")

	// Measure only the keys the pedals are actually assigned to, so ordinary
	// typing is neither measured nor swallowed.
	watched := map[uint16]bool{}
	mouseOnly := false
	for _, r := range a.rows {
		if !r.binding.Defined {
			continue
		}
		if r.binding.Mouse != 0 {
			mouseOnly = true
			continue
		}
		for _, vk := range r.binding.ModifierVKs() {
			watched[vk] = true
		}
		for _, vk := range r.binding.KeyVKs() {
			watched[vk] = true
		}
	}
	if len(watched) == 0 {
		if mouseOnly {
			a.statusText("Hold test: the pedal is assigned to a mouse button — only key assignments can be measured.")
			close(a.testQuit)
			a.testQuit = nil
			setWindowText(a.testBtn, "Test hold")
			return
		}
		a.statusText("Hold test: press and hold the pedal, then release it.")
	} else {
		a.statusText("Hold test: press and hold the pedal (only its keys are measured).")
	}

	go func() {
		err := winhid.WatchKeys(func(ev winhid.KeyEvent) bool {
			if len(watched) > 0 && !watched[ev.VK] {
				return false // not a pedal key: leave it alone
			}
			if a.testDown.IsZero() {
				a.testDown = time.Now()
				a.testHeld = 0
				a.statusText("Hold test: key down… (release the pedal)")
				// live counter so a long hold is visible while it happens
				go a.tickHold(quit)
				return true
			}
			if ev.Up {
				d := time.Since(a.testDown)
				a.testDown = time.Time{}
				a.testDurs = append(a.testDurs, d)
				if len(a.testDurs) > 4 {
					a.testDurs = a.testDurs[len(a.testDurs)-4:]
				}
				a.showHoldResult()
			}
			return true
		}, quit)
		if err != nil {
			setWindowText(a.status, "Hold test failed: "+err.Error())
			setWindowText(a.testBtn, "Test hold")
		}
	}()
}

func (a *app) tickHold(quit chan struct{}) {
	t := time.NewTicker(200 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-quit:
			return
		case <-t.C:
			if a.testDown.IsZero() {
				return
			}
			d := time.Since(a.testDown)
			a.testHeld = d
			a.statusText(fmt.Sprintf("Hold test: holding %d ms…", d.Milliseconds()))
		}
	}
}

func (a *app) showHoldResult() {
	var list []string
	max := time.Duration(0)
	for _, d := range a.testDurs {
		list = append(list, fmt.Sprintf("%d ms", d.Milliseconds()))
		if d > max {
			max = d
		}
	}
	verdict := ""
	switch {
	case max >= 250*time.Millisecond:
		verdict = "the firmware reports the release when you lift the foot — long-press gestures work (sfs hotkey --hold)"
	case len(a.testDurs) > 1:
		verdict = "press and release arrive together — the firmware does not report holding; only tap / double-tap gestures work"
	default:
		verdict = "press again to compare"
	}
	a.statusText(fmt.Sprintf("Hold test: %s → %s", strings.Join(list, ", "), verdict))
}

// ---------------------------------------------------------------------------
// window procedure
// ---------------------------------------------------------------------------

func wndProc(hwnd windows.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	a := theApp
	if a == nil {
		return defWindowProc(hwnd, msg, wParam, lParam)
	}
	switch msg {
	case wmCreate:
		return 0
	case wmClose:
		if a.testQuit != nil {
			close(a.testQuit)
			a.testQuit = nil
		}
		procDestroyWindow.Call(uintptr(hwnd))
		return 0
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	case wmKeyDown, wmSysKeyDown:
		dbgUI("keydown vk=%#02x capturing=%v pending=%s", uint16(wParam), a.captureRow != 0, a.pending.String())
		if a.handleKey(uint16(wParam)) {
			return 0
		}
		return defWindowProc(hwnd, msg, wParam, lParam)
	case wmKeyUp, wmSysKeyUp:
		if a.captureRow != 0 {
			return 0
		}
		return defWindowProc(hwnd, msg, wParam, lParam)
	case wmChar, wmSysChar:
		if a.captureRow != 0 {
			return 0
		}
		return defWindowProc(hwnd, msg, wParam, lParam)
	case wmCtlColorStatic:
		procSetBkMode.Call(wParam, 1 /*TRANSPARENT*/)
		return uintptr(a.brush)
	case wmCommand:
		id := int(wParam & 0xFFFF)
		code := int(wParam >> 16)
		if code != 0 { // BN_CLICKED == 0
			return defWindowProc(hwnd, msg, wParam, lParam)
		}
		switch {
		case id >= idCapBase && id < idCapBase+len(a.rows):
			r := a.rows[id-idCapBase]
			if r.capturing {
				a.commitCapture()
			} else {
				a.startCapture(r)
			}
			return 0
		case id >= idMenuBase && id < idMenuBase+len(a.rows):
			a.showMenu(a.rows[id-idMenuBase])
			return 0
		case id == idSave:
			enableWindow(a.saveBtn, false)
			go func() {
				a.save()
				enableWindow(a.saveBtn, true)
			}()
			return 0
		case id == idRestart:
			enableWindow(a.saveBtn, false)
			go func() {
				a.restart()
				enableWindow(a.saveBtn, true)
			}()
			return 0
		case id == idTest:
			a.startHoldTest()
			return 0
		case id == idRefresh:
			a.cancelCapture()
			a.reloadDevice()
			return 0
		}
		return defWindowProc(hwnd, msg, wParam, lParam)
	}
	return defWindowProc(hwnd, msg, wParam, lParam)
}

// pickList is the key list offered in the ▾ menu (keys the firmware supports).
var pickList = []string{
	"esc", "enter", "tab", "space", "backspace", "delete", "insert",
	"home", "end", "pageup", "pagedown", "up", "down", "left", "right",
	"f1", "f2", "f3", "f4", "f5", "f6", "f7", "f8", "f9", "f10", "f11", "f12", "f13", "f14", "f15",
	"capslock", "numlock", "scrolllock", "pause", "printscreen",
	"kp_0", "kp_1", "kp_2", "kp_3", "kp_4", "kp_5", "kp_6", "kp_7", "kp_8", "kp_9",
	"kp_enter", "kp_plus", "kp_minus", "kp_mul", "kp_slash", "kp_dot",
	"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l", "m",
	"n", "o", "p", "q", "r", "s", "t", "u", "v", "w", "x", "y", "z",
}

func (a *app) showMenu(r *row) {
	a.cancelCapture()
	menu := newPopupMenu()
	defer menu.destroy()
	keys := newPopupMenu()
	defer keys.destroy()

	menu.add(cmdMouseLeft, "Mouse: left click")
	menu.add(cmdMouseRight, "Mouse: right click")
	menu.add(cmdMouseMiddle, "Mouse: middle click")
	menu.add(cmdMouseDouble, "Mouse: double click")
	menu.addSeparator()
	for i, k := range pickList {
		keys.add(cmdKeyBase+i, k)
	}
	procAppendMenuW.Call(uintptr(menu.h), mfPopup, uintptr(keys.h), uintptr(unsafe.Pointer(utf16Ptr("Pick a key"))))
	menu.addSeparator()
	menu.add(cmdClear, "Clear assignment")

	cmd := menu.track(a.hwnd)
	switch {
	case cmd == cmdMouseLeft:
		a.setBinding(r, scythe.MouseButton(scythe.MouseLeft))
	case cmd == cmdMouseRight:
		a.setBinding(r, scythe.MouseButton(scythe.MouseRight))
	case cmd == cmdMouseMiddle:
		a.setBinding(r, scythe.MouseButton(scythe.MouseMiddle))
	case cmd == cmdMouseDouble:
		a.setBinding(r, scythe.MouseButton(scythe.MouseDouble))
	case cmd == cmdClear:
		a.setBinding(r, scythe.Undefined)
	case cmd >= cmdKeyBase && cmd < cmdKeyBase+len(pickList):
		usage, err := scythe.UsageByName(pickList[cmd-cmdKeyBase])
		if err != nil {
			a.statusText(err.Error())
			return
		}
		b, err := scythe.Keys(0, usage)
		if err != nil {
			a.statusText(err.Error())
			return
		}
		a.setBinding(r, b)
	}
}

func (a *app) setBinding(r *row, b scythe.Binding) {
	r.binding = b
	setWindowText(r.edit, bindingText(b))
	a.statusText("Changed — press “Save to pedal” to write it.")
}

var _ = strings.TrimSpace
