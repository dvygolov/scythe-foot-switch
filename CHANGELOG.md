# Changelog

## 1.0.4

* `sfs hotkey --log <file>` records the sentinel press/release and every
  detected gesture; the quickest way to find out whether a particular firmware
  sends a particular sentinel key.
* README: document that the sentinel must be a key a 101/102 keyboard has
  (ScrollLock, Pause, PrintScreen, F12…) — F13 and above cannot be sent by the
  pedal at all, per the vendor's own documentation.

## 1.0.3

* `sfs hotkey` gained `--hold-down` / `--hold-up` and the actions `down:` and
  `up:` (press and hold a key until the foot is released; a bare modifier is
  allowed). `--hold` still fires once at the threshold.
* Synthetic keys are now injected with a scan code and the extended flag, so
  arrows, navigation keys and right-hand modifiers are recognised by other
  hooks and applications (AutoHotkey in particular).
* `examples/mouse-mode.ahk`: AutoHotkey 1.1 Mouse Mode driven by the pedal —
  held = temporary mode, tap = toggle, with the pointer/key bindings inside.
* Documented why the gate uses two separate keys instead of holding a
  modifier: AutoHotkey cannot see a synthetically held modifier.

## 1.0.2

* Device restart works again: on Windows 11 24H2 both `pnputil /restart-device`
  ("device is pending system reboot … not supported on this OS product") and
  the Device-Manager style `DIF_PROPERTYCHANGE` (ERROR_NOT_DISABLEABLE) refuse,
  so `sfs restart` now uses `CM_Reenumerate_DevNode` on the USB device node and
  waits for the device to come back.
* New **Test hold** button in the window: it hooks the keyboard, measures how
  long the pedal keeps its key down and reports whether the firmware supports
  long-press gestures. Only the keys assigned to the pedals are measured and
  swallowed, so ordinary typing is untouched.
* The failure text of a failed restart now includes the tool's output.

## 1.0.1

* Everything in English: window, CLI output, README.
* The window has a pedal icon (embedded as a resource, also used by Explorer
  and the taskbar).
* Running the tool without arguments opens the window; `sfs help`, `sfs /?`,
  `sfs --help` print every command with its parameters.
* A combination can contain Enter: capture now commits 1.2 s after the last
  key instead of consuming Enter.
* Mouse buttons and a key list are available from the `▾` menu of each pedal
  row (useful for layouts where the physical key differs).
* Plain-text explanation of the pedal slots (1-pedal vs 2-/3-pedal models).
* After saving, the assignments are read back from the device and shown, so it
  is obvious what the firmware accepted; a bare modifier is rejected with an
  explanation.

## 1.0.0

* Read and write pedal assignments over the vendor HID feature reports
  (report ID 6) on the `MI_01` interface — no driver, no administrator rights.
* Key combinations with modifiers (up to 5 keys) and mouse buttons.
* Native Win32 desktop window with live capture of the combination.
* `sfs get` / `sfs set` CLI, `sfs watch` key monitor, `sfs restart`
  (device re-enumeration with a UAC prompt).
* `sfs hotkey`: tap / double-tap / long-press gestures on a key the pedal
  sends, mapped to key combinations or programs.
* Diagnostics: `sfs list`, `sfs info`, `sfs usb`, `sfs getfeat`, `sfs setfeat`.
* Linux (hidraw) and macOS (IOKit) support for reading and writing the pedal.
