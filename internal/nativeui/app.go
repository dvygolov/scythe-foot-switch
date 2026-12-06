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
)

type row struct {
	slot       byte
	edit       windows.Handle // read-only field showing the assignment
	captureBtn windows.Handle
	menuBtn    windows.Handle
	binding    scythe.Binding
}

type app struct {
	hwnd      windows.Handle
	font      windows.Handle
	fontBold  windows.Handle
	fontSmall windows.Handle
	fontTitle windows.Handle
	brush     windows.Handle

	rows    []*row
	status  windows.Handle
	saveBtn windows.Handle

	client *scythe.Client
	device string

	dpi int

	captureSlot int // 0 = not capturing
	pending     scythe.Binding

	saveMu sync.Mutex
}

var theApp *app
var wndProcCb uintptr

func (a *app) bgColor() uintptr { return systemColor(5) } // COLOR_WINDOW

func (a *app) px(v int) int     { return v * a.dpi / 96 }
func (a *app) pt(v float64) int { return -int(float64(a.dpi) * v / 72.0) }

func (a *app) statusText(s string) {
	setWindowText(a.status, s)
}

// Run opens the window and blocks until it is closed. It must be called from
// the main goroutine: the window and its message pump live on that thread.
func Run() error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	initCommonControls()

	a := &app{}
	theApp = a
	a.dpi = systemDPI()

	if err := registerAppClass(); err != nil {
		return err
	}

	const style = wsOverlapped | wsCaption | wsSysMenu | wsMinimizeBox
	const exStyle = 0
	r := rect{0, 0, int32(a.px(560)), int32(a.px(334))}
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

	dbgUI("dpi=%d system=%d client=%v", dpiOf(hwnd), systemDPI(), clientRect(hwnd))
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
	a.label("Scythe USB Foot Switch", 20, 14, 460, 26, a.fontTitle, ssLeft)
	a.label("Педаль 0426:3011 · настройка комбинаций клавиш", 20, 42, 460, 18, a.fontSmall, ssLeft)

	for i := 0; i < scythe.Pedals; i++ {
		slot := byte(i + 1)
		y := 72 + i*44
		r := &row{slot: slot}
		a.label(fmt.Sprintf("Педаль %d", slot), 20, y+6, 78, 20, a.font, ssLeft)
		r.edit = a.edit(102, y, 236, 26, idEditBase+i)
		r.captureBtn = a.button("Назначить", 346, y, 108, 26, a.font, idCapBase+i)
		r.menuBtn = a.button("▾", 462, y, 34, 26, a.font, idMenuBase+i)
		a.rows = append(a.rows, r)
	}

	a.label("Нажмите «Назначить» и введите комбинацию: модификаторы + до 5 клавиш. "+
		"Esc — отмена, Enter — готово, Backspace — очистить. «▾» — кнопки мыши.",
		20, 72+3*44+4, 520, 34, a.fontSmall, ssLeft)

	a.saveBtn = a.button("Сохранить в педаль", 20, 72+3*44+44, 168, 32, a.fontBold, idSave)
	a.button("Перезапустить устройство", 196, 72+3*44+44, 196, 32, a.font, idRestart)
	a.button("Прочитать заново", 400, 72+3*44+44, 140, 32, a.font, idRefresh)

	a.status = a.label("", 20, 72+3*44+86, 520, 20, a.fontSmall, ssLeft)
}

// ---------------------------------------------------------------------------
// device access
// ---------------------------------------------------------------------------

func (a *app) reloadDevice() {
	if a.client != nil {
		a.client.Close()
		a.client = nil
	}
	c, err := scythe.Open()
	if err != nil {
		a.device = ""
		for _, r := range a.rows {
			r.binding = scythe.Undefined
			setWindowText(r.edit, "—")
			enableWindow(r.captureBtn, false)
			enableWindow(r.menuBtn, false)
		}
		enableWindow(a.saveBtn, false)
		a.statusText("Педаль не найдена. Подключите её по USB и нажмите «Прочитать заново».")
		return
	}
	a.client = c
	a.device = c.Dev().InstanceID
	for _, r := range a.rows {
		enableWindow(r.captureBtn, true)
		enableWindow(r.menuBtn, true)
	}
	enableWindow(a.saveBtn, true)
	for _, r := range a.rows {
		st, err := c.Read(r.slot)
		if err != nil {
			a.statusText("Ошибка чтения: " + err.Error())
			return
		}
		r.binding = st.Binding
		setWindowText(r.edit, bindingText(r.binding))
	}
	a.statusText("Назначения прочитаны из педали.")
}

func bindingText(b scythe.Binding) string {
	if !b.Defined {
		return "— не назначено"
	}
	return b.String()
}

func (a *app) save() {
	if a.client == nil {
		a.statusText("Педаль не подключена.")
		return
	}
	target := map[byte]scythe.Binding{}
	for _, r := range a.rows {
		target[r.slot] = r.binding
	}
	a.statusText("Запись в педаль (около 2 секунд)…")
	a.saveMu.Lock()
	err := a.client.Write(target)
	a.saveMu.Unlock()
	if err != nil {
		a.statusText("Ошибка записи: " + err.Error())
		return
	}
	a.statusText("Сохранено. Переподключите педаль или нажмите «Перезапустить устройство».")
}

func (a *app) restart() {
	inst := ""
	if a.client != nil {
		inst = a.client.Dev().InstanceID
	}
	if inst == "" {
		a.statusText("Педаль не подключена.")
		return
	}
	a.statusText("Перезапуск устройства (может появиться запрос UAC)…")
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
			err = fmt.Errorf("перезапуск завершился с кодом %d", code)
		}
	}
	if err != nil {
		a.statusText("Не удалось перезапустить: " + err.Error())
		return
	}
	time.Sleep(1500 * time.Millisecond)
	a.reloadDevice()
	a.statusText("Устройство перезапущено, назначения применены.")
}

// ---------------------------------------------------------------------------
// capture
// ---------------------------------------------------------------------------

func (a *app) startCapture(slot byte) {
	r := a.rows[slot-1]
	a.captureSlot = int(slot)
	a.pending = scythe.Undefined
	setWindowText(r.edit, "нажмите клавиши…")
	setWindowText(r.captureBtn, "Отмена")
	setFocus(a.hwnd)
	a.statusText("Введите комбинацию для педали " + fmt.Sprintf("%d", slot) + ". Esc — отмена.")
}

func (a *app) stopCapture() {
	if a.captureSlot == 0 {
		return
	}
	r := a.rows[a.captureSlot-1]
	setWindowText(r.captureBtn, "Назначить")
	setWindowText(r.edit, bindingText(r.binding))
	a.captureSlot = 0
}

func (a *app) commitCapture() {
	if a.captureSlot == 0 {
		return
	}
	a.rows[a.captureSlot-1].binding = a.pending
	a.stopCapture()
	a.statusText("Назначение изменено — не забудьте сохранить в педаль.")
}

func (a *app) updateCapturePreview() {
	if a.captureSlot == 0 {
		return
	}
	r := a.rows[a.captureSlot-1]
	parts := []string{}
	for _, m := range []struct {
		bit scythe.Modifier
		n   string
	}{{scythe.Ctrl, "ctrl"}, {scythe.Shift, "shift"}, {scythe.Alt, "alt"}, {scythe.Win, "win"},
		{scythe.RCtrl, "rctrl"}, {scythe.RShift, "rshift"}, {scythe.RAlt, "ralt"}, {scythe.RWin, "rwin"}} {
		if a.pending.Mods&m.bit != 0 {
			parts = append(parts, m.n)
		}
	}
	for _, k := range a.pending.Keys {
		parts = append(parts, scythe.KeyName(k))
	}
	if len(parts) == 0 {
		setWindowText(r.edit, "нажмите клавиши…")
		return
	}
	setWindowText(r.edit, strings.Join(parts, "+"))
}

// handleKey processes a key press during capture; it reports whether the key
// was consumed.
func (a *app) handleKey(vk uint16) bool {
	if a.captureSlot == 0 {
		return false
	}
	switch vk {
	case 0x1B: // Esc
		a.stopCapture()
		a.statusText("Захват отменён.")
		return true
	case 0x0D: // Enter — commit unless nothing has been pressed yet
		if len(a.pending.Keys) > 0 || a.pending.Mods != 0 {
			a.commitCapture()
			return true
		}
	}
	if mod := scythe.ModifierFromVK(vk); mod != 0 {
		a.pending.Defined = true
		a.pending.Mods |= mod
		a.updateCapturePreview()
		return true
	}
	if vk == 0x08 { // Backspace clears
		a.pending = scythe.Undefined
		a.updateCapturePreview()
		return true
	}
	u, ok := scythe.UsageFromVK(vk)
	if !ok {
		return true // swallow unsupported keys, keep capturing
	}
	if len(a.pending.Keys) < scythe.MaxKeys {
		a.pending.Defined = true
		a.pending.Mouse = 0
		a.pending.Keys = append(a.pending.Keys, u)
	}
	a.updateCapturePreview()
	return true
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
		procDestroyWindow.Call(uintptr(hwnd))
		return 0
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	case wmKeyDown, wmSysKeyDown:
		if a.handleKey(uint16(wParam)) {
			return 0
		}
		return defWindowProc(hwnd, msg, wParam, lParam)
	case wmKeyUp, wmSysKeyUp:
		if a.captureSlot != 0 {
			if scythe.ModifierFromVK(uint16(wParam)) != 0 {
				return 0
			}
		}
		return defWindowProc(hwnd, msg, wParam, lParam)
	case wmChar, wmSysChar:
		if a.captureSlot != 0 {
			return 0
		}
		return defWindowProc(hwnd, msg, wParam, lParam)
	case wmCtlColorStatic:
		// Paint the static labels on the window background.
		procSetBkMode.Call(wParam, 1 /*TRANSPARENT*/)
		return uintptr(a.brush)
	case wmCtlColorBtn, wmCtlColorEdit:
		return defWindowProc(hwnd, msg, wParam, lParam)
	case wmCommand:
		id := int(wParam & 0xFFFF)
		code := int(wParam >> 16)
		switch {
		case id >= idCapBase && id < idCapBase+len(a.rows):
			if code == 0 { // BN_CLICKED
				slot := byte(id - idCapBase + 1)
				if a.captureSlot == int(slot) {
					a.stopCapture()
				} else if a.captureSlot != 0 {
					a.stopCapture()
				} else {
					a.startCapture(slot)
				}
			}
			return 0
		case id >= idMenuBase && id < idMenuBase+len(a.rows):
			if code == 0 {
				a.showMouseMenu(byte(id - idMenuBase + 1))
			}
			return 0
		case id == idSave:
			if code == 0 {
				go a.save()
			}
			return 0
		case id == idRestart:
			if code == 0 {
				enableWindow(a.saveBtn, false)
				go func() {
					a.restart()
					enableWindow(a.saveBtn, true)
				}()
			}
			return 0
		case id == idRefresh:
			if code == 0 {
				a.reloadDevice()
			}
			return 0
		}
		return defWindowProc(hwnd, msg, wParam, lParam)
	}
	return defWindowProc(hwnd, msg, wParam, lParam)
}

func (a *app) showMouseMenu(slot byte) {
	if a.captureSlot != 0 {
		a.stopCapture()
	}
	m := newPopupMenu()
	defer m.destroy()
	m.add(cmdMouseLeft, "Кнопка мыши: левая")
	m.add(cmdMouseRight, "Кнопка мыши: правая")
	m.add(cmdMouseMiddle, "Кнопка мыши: средняя")
	m.add(cmdMouseDouble, "Мышь: двойной клик")
	m.addSeparator()
	m.add(cmdClear, "Очистить назначение")
	switch m.track(a.hwnd) {
	case cmdMouseLeft:
		a.setBinding(slot, scythe.MouseButton(scythe.MouseLeft))
	case cmdMouseRight:
		a.setBinding(slot, scythe.MouseButton(scythe.MouseRight))
	case cmdMouseMiddle:
		a.setBinding(slot, scythe.MouseButton(scythe.MouseMiddle))
	case cmdMouseDouble:
		a.setBinding(slot, scythe.MouseButton(scythe.MouseDouble))
	case cmdClear:
		a.setBinding(slot, scythe.Undefined)
	}
}

func (a *app) setBinding(slot byte, b scythe.Binding) {
	r := a.rows[slot-1]
	r.binding = b
	setWindowText(r.edit, bindingText(b))
	a.statusText("Назначение изменено — не забудьте сохранить в педаль.")
}
