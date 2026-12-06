# Changelog

## 1.0.0

* Read and write pedal assignments over the vendor HID feature reports
  (report ID 6) on the `MI_01` interface — no driver, no administrator rights.
* Key combinations with modifiers (up to 5 keys) and mouse buttons.
* Native Win32 desktop window (`sfs gui`) with live capture of the combination.
* `sfs get` / `sfs set` CLI, `sfs watch` key monitor, `sfs restart`
  (device re-enumeration with a UAC prompt).
* `sfs hotkey`: tap / double-tap / long-press gestures on a key the pedal
  sends, mapped to key combinations or programs.
* Diagnostics: `sfs list`, `sfs info`, `sfs usb`, `sfs getfeat`, `sfs setfeat`.
* Linux (hidraw) and macOS (IOKit) support for reading and writing the pedal.
