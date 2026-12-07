# Scythe USB Foot Switch configuration tool

Configure the **Scythe USB Foot Switch** (`0426:3011`) on Windows 11 without
the vendor driver and without the 2009 vendor utility. Plain HID feature
reports through the standard OS driver, a single static binary, MIT.

Windows gets a native window; Linux and macOS get the CLI for the same
assignments.

```
$ sfs get
Device: 0426:3011 usage=ff00/0001 feature=8 "MKEYBOARD MKEYBOARD"
slot 0: raw=06 00 00 29 00 00 00 00  esc                       (mods=0x00 keys=29)
slot 1: raw=06 00 00 29 00 00 00 00  esc                       (mods=0x00 keys=29)
slot 2: raw=06 FF 00 29 00 00 00 00  undefined
slot 3: raw=06 FF 00 29 00 00 00 00  undefined

$ sfs set 1=esc 2=ctrl+shift+a 3=mouse-left
writing:
  slot 1: esc
  slot 2: ctrl+shift+a
  slot 3: mouse-left
done. Re-plug the pedal (or run `sfs restart` as administrator) to apply the new binding.
```

## Why

The vendor utility (`pc_keymouse.exe` / `HIDKEYBOARD-2.31 LALA.exe`, 2009–2011,
32-bit MFC) cannot find the pedal on Windows 11: it enumerates HID interfaces
with `SetupDiGetClassDevsA` + `SetupDiEnumDeviceInterfaces`, and on Windows 11
24H2 that returns an empty list. The pedal itself keeps working as a
keyboard/mouse — only configuration is broken.

The firmware is actually driven by a simple protocol: 8-byte HID feature
reports with report ID 6 on the vendor interface `MI_01` (see
[`docs/PROTOCOL.md`](docs/PROTOCOL.md)). No driver, no administrator rights.

## Features

* `sfs get` / `sfs set` — read and program the assignments (Windows, Linux, macOS);
* `sfs gui` (or just run the binary with no arguments) — **native Win32
  window**: press *Assign*, play the combination, press *Save to pedal*; mouse
  buttons and a key list live in the `▾` menu (Windows);
* `sfs hotkey` — tap / double-tap / long-press gestures on a key the pedal
  sends, mapped to key combinations or programs (Windows);
* `sfs watch` — global key monitor, to see what the pedal actually sends;
* `sfs restart` / *Restart device* — re-enumerate the device via
  `CM_Reenumerate_DevNode` (with a UAC prompt) instead of unplugging it
  (Windows). `pnputil /restart-device` and `DIF_PROPERTYCHANGE` both refuse on
  Windows 11 24H2, this one works;
* *Test hold* in the window — measures how long the pedal keeps the key down, so
  you can see whether long-press gestures are possible on your firmware;
* HID diagnostics (Windows): `list`, `info`, `usb` (raw USB/HID descriptors via
  the USB hub driver IOCTLs), `getfeat`, `setfeat`.

## Build

```sh
go build -trimpath -ldflags "-H windowsgui -s -w" -o sfs.exe ./cmd/sfs   # Windows
make linux                                                              # Linux
make macos                                                              # macOS (cgo/Xcode)
```

Prebuilt binaries: [Releases](https://github.com/dvygolov/scythe-foot-switch/releases) —
`sfs-windows-{amd64,arm64}.exe`, `sfs-linux-{amd64,arm64}`, `sfs-macos-{amd64,arm64}`,
built by GitHub Actions ([`.github/workflows/build.yml`](.github/workflows/build.yml)).

## Usage

```
sfs                          open the window (same as `sfs gui`)
sfs get   [--slots N]        read the pedal assignments
sfs set   [--clear] 1=esc 2=ctrl+shift+a 3=mouse-right
sfs gui                      open the window
sfs hotkey --key f15 --tap "keys:esc" --double "keys:ctrl+shift+p" --hold "run:notepad.exe"
sfs watch                    print every key press (vk/scancode)
sfs restart                  re-enumerate the device (UAC)
sfs list | info | usb        HID/USB diagnostics
sfs getfeat --id 6           read a HID feature report
sfs setfeat --bytes "06 AA FF FF 00 00 00 00"
sfs help                     full help with all parameters (also `sfs /?` or `--help`)
```

Binding syntax: `esc`, `enter`, `tab`, `f5`, `ctrl+shift+a`, `alt+tab`, `win+l`,
`kp_enter`, `pageup`, `mouse-left`, `mouse-right`, `mouse-middle`,
`mouse-double`, `undefined` (clear), or a raw usage such as `0x29`.

`--clear` clears slots that are not listed; without it their current value is
kept (read-modify-write).

### Typical flow

1. Plug the pedal in and run `sfs get` to see the current assignments.
2. Change them: `sfs set 1=esc` or with the window.
3. Re-plug the pedal, or press *Restart device* / run `sfs restart` (UAC prompt).
4. Verify: `sfs watch`, press the pedal — the key it sends shows up.

## Pedal slots

The device family has 1-, 2- and 3-pedal models that share the same
`0426:3011` id and the same firmware interface. **Pedal 1** is the single pedal
of the 1-pedal model and the left pedal of the 2- and 3-pedal models;
**Pedal 2** and **Pedal 3** only exist on those models, so on a 1-pedal model
they stay empty (the device answers `FF`, shown as “not assigned”).

## Long press and double press

The firmware has no notion of gestures: an assignment is just a type (keyboard
or mouse), a modifier byte and up to five HID key codes. Gestures are done on
the computer:

```sh
# 1. make the pedal send a key nobody else uses
sfs set 1=f15 && sfs restart

# 2. let the daemon turn it into gestures
sfs hotkey --key f15 \
  --tap    "keys:esc" \
  --double "keys:ctrl+shift+p" \
  --hold   "run:C:\Windows\System32\notepad.exe"
```

`sfs hotkey` swallows that key (applications never see it) and interprets the
press: a short press fires `--tap`, a second press within `--double-ms`
(350 ms) fires `--double`, holding longer than `--hold-ms` (400 ms) fires
`--hold` (once) and, if given, `--hold-down` — `--hold-up` fires on release.

Actions:

| action | meaning |
|---|---|
| `keys:ctrl+shift+p` | press and release the combination |
| `down:rctrl` | press and keep it down (a bare modifier is allowed) |
| `up:rctrl` | release what `down:` pressed |
| `run:C:\path\app.exe` | start a program |

`-v` prints the measured hold time for every press, and `--log <file>` appends
every detected gesture to a file — the quickest way to see whether the pedal
actually sends the sentinel key on your firmware.

Pick a sentinel from the keys a 101/102 keyboard has (ScrollLock, Pause,
PrintScreen, F12, …). The vendor documentation says keys that a 101/102
keyboard does not have — F13 and above included — cannot be sent by the pedal,
so avoid those.

### Mouse Mode in AutoHotkey

[`examples/mouse-mode.ahk`](examples/mouse-mode.ahk) turns the keyboard into a
pointer while the pedal is held, and can also toggle the mode with a tap:

```sh
sfs set 1=f15 && sfs restart
sfs hotkey --key scrolllock --tap "keys:f14" --hold-down "keys:f16" --hold-up "keys:f17"
```

and run `examples/mouse-mode.ahk` with AutoHotkey (1.1). The pedal then:

* **held** → Mouse Mode only while the foot is down (the daemon sends F16 on
  hold and F17 on release),
* **tapped** → toggles Mouse Mode (F14); a second tap leaves it.

Inside Mouse Mode arrows/WASD move the pointer, Enter/Space click, Backspace
and `;` right-click, `m` middle-click, `-`/`=` wheel, `[`/`]` change the step.

Two notes, both verified on real hardware:

* the hold signal is **two different keys**, not "hold a modifier down":
  AutoHotkey does not report a synthetically held modifier through
  `GetKeyState()`, so `#If GetKeyState("RControl","P")` never becomes true;
* the mouse-mode hotkeys must be **wildcards** (`*Right::`) if you do use a
  modifier-based gate, because a plain `Right::` does not fire while another
  modifier is physically down.

For non-AutoHotkey uses, `--hold-down "down:rctrl" --hold-up "up:rctrl"` works
as expected: the modifier is really held for as long as the foot is down.

## Device limits

* up to 5 keys per combination, one modifier byte;
* the firmware knows HID usages 0x00..0x6A only (F1..F15, letters, digits,
  navigation, keypad) — no multimedia keys, no F16+;
* a bare modifier cannot be sent: a combination needs at least one key;
* assignments take effect only after the USB device is re-enumerated.

## Permissions

* **Windows** — nothing required; `sfs restart` (device re-enumeration) asks for
  administrator rights through UAC.
* **Linux** — `/dev/hidraw*` is usually root-only. Install the udev rule:
  `sudo cp udev/99-scythe-foot-switch.rules /etc/udev/rules.d/ && sudo udevadm control --reload-rules && sudo udevadm trigger`.
* **macOS** — the system may ask for the “Input Monitoring” permission for the
  terminal on first use.

## How it works

`internal/hid` — HID feature-report transport with three implementations:
Windows (`hid.dll` + CfgMgr32), Linux (`/dev/hidraw` + `HIDIOCGFEATURE` ioctls),
macOS (IOKit `IOHIDDeviceSetReport`/`GetReport`).

`internal/winhid` (Windows) — CfgMgr32-based interface enumeration (SetupDi
returns no HID interfaces on 24H2), `HidP_GetCaps`, strings, feature and input
reports, raw descriptors through the hub driver, a global keyboard hook,
synthetic input, device restart and UAC elevation.

`internal/scythe` — the pedal protocol: slot read/write, HID usage tables and
the reverse mapping to virtual-key codes.

`internal/hotkey` — tap/double/long-press detection (covered by unit tests).

`internal/nativeui` — the window, built directly on Win32 via syscall (no cgo,
no GUI toolkit), with the pedal icon embedded as a resource.

`tools/proxy` — 32-bit proxy DLLs for `setupapi.dll` / `hid.dll`: with them the
original 2009 vendor tool runs on Windows 11 and logs its HID traffic. Useful
for further reverse engineering.

## License

MIT. The protocol was recovered from public implementations
([rgerganov/footswitch](https://github.com/rgerganov/footswitch),
[LEAF241/scythe-footswitch](https://github.com/LEAF241/scythe-footswitch)) and
verified on real hardware — see [`docs/PROTOCOL.md`](docs/PROTOCOL.md) and
[`docs/REVERSE-ENGINEERING.md`](docs/REVERSE-ENGINEERING.md).
