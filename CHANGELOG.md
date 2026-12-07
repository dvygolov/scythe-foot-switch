# Changelog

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
