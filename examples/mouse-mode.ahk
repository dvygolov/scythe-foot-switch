; ---------------------------------------------------------------------------
; Mouse Mode for the Scythe USB Foot Switch, driven by `sfs hotkey`.
;
; Start the daemon next to this script:
;
;   sfs hotkey --key f15 --tap "keys:f14" --hold-down "keys:f16" --hold-up "keys:f17"
;
; (set the pedal to F15 first:  sfs set 1=f15 && sfs restart)
;
; Behaviour:
;   * pedal held   -> Mouse Mode only while the foot is down (F16 = enter, F17 = leave)
;   * pedal tapped -> Mouse Mode is toggled (a second tap leaves it) (F14)
;
; The signals are separate keys on purpose: AutoHotkey does not report a
; synthetically held modifier through GetKeyState(), so "hold a key down"
; cannot be used to gate its hotkeys.
;
; Mouse Mode maps the keyboard to the pointer; edit the block below to taste.
; Written for AutoHotkey 1.1 (Unicode 64-bit).
; ---------------------------------------------------------------------------
#SingleInstance force
#Persistent
#NoEnv
SendMode Input

sticky := false     ; toggled by a tap on the pedal
held := false       ; true while the pedal is down
step := 12          ; pointer step in pixels per key press

; Signals from `sfs hotkey`.
*F14::          ; tap: toggle the mode
    sticky := !sticky
    ShowMode()
return

*F16::          ; pedal pressed and held long enough
    held := true
    ShowMode()
return

*F17::          ; pedal released
    held := false
    ShowMode()
return

; Active while the pedal is held down or while the mode was toggled on.
#If (sticky || held)

    ; --- pointer movement: arrows, WASD or diagonal keys ---
    *Up::    Move(0, -1)
    *Down::  Move(0, 1)
    *Left::  Move(-1, 0)
    *Right:: Move(1, 0)
    *w::     Move(0, -1)
    *s::     Move(0, 1)
    *a::     Move(-1, 0)
    *d::     Move(1, 0)
    *q::     Move(-1, -1)
    *e::     Move(1, -1)
    *z::     Move(-1, 1)
    *c::     Move(1, 1)

    ; --- buttons ---
    *Enter::         Click
    *Space::         Click
    *Backspace::     Click right
    *m::             Click middle
    *`;::            Click right

    ; --- wheel and pointer speed ---
    *-::     Send {WheelDown}
    *=::     Send {WheelUp}
    *[::     ChangeSpeed(-4)
    *]::     ChangeSpeed(4)

#If

Move(dx, dy) {
    global step
    MouseMove, dx * step, dy * step, 0, R
}

ChangeSpeed(delta) {
    global step
    step := step + delta
    if (step < 4)
        step := 4
    if (step > 60)
        step := 60
    ShowMode()
}

ShowMode() {
    global step, sticky, held
    if (sticky)
        ToolTip, MOUSE MODE (toggled)  step %step% px
    else if (held)
        ToolTip, MOUSE MODE (pedal held)  step %step% px
    else
        ToolTip, MOUSE MODE off
    SetTimer, HideTip, -1200
}

HideTip:
    ToolTip
return
