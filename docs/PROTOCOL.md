# Scythe USB Foot Switch — configuration protocol (generation 1)

Device: `USB\VID_0426&PID_3011` — Scythe USB Foot Switch / Foot Switch II
(1, 2 and 3 pedal versions share the same VID/PID). Every claim below was
verified against a real device on Windows 11 24H2 unless marked otherwise.

## USB layout

```
Configuration 1, bmAttributes 0xA0, MaxPower 400 mA
  Interface 0: HID, subclass 1 (boot), protocol 1 (keyboard), endpoint 0x81 IN, 4 ms
    Report descriptor (119 bytes) declares two top-level collections:
      Report ID 1 — Generic Desktop / Keyboard
                    modifiers 0xE0..0xE7 (8 bits), keys 0x00..0x6A (6KRO),
                    LED output report (5 bits used)
      Report ID 4 — Generic Desktop / Mouse
                    8 buttons, X/Y int16 (-32768..32767), wheel int8
  Interface 1: HID, subclass 0, protocol 0, no endpoints (control only)
    Report descriptor (23 bytes, full file below):
      Usage Page 0xFF00, Usage 0x01 (vendor defined)
      Report ID 6, Feature: 7 × 8-bit fields, logical 0..255
```

Vendor interface report descriptor, byte for byte:

```
06 00 FF 09 01 A1 01 85 06 09 01 15 00 26 FF 00 95 07 75 08 B1 06 C0
```

`HidP_GetCaps` on interface 1 therefore reports
`InputReportByteLength=0, OutputReportByteLength=0, FeatureReportByteLength=8`.
**All configuration goes through 8-byte FEATURE reports with report ID 6**
(`HidD_SetFeature` / `HidD_GetFeature`), i.e. HID SET_REPORT/GET_REPORT
control transfers on the default control endpoint — no custom driver, no
administrator rights, no raw output reports.

String descriptors: `iManufacturer = "MKEYBOARD"`, `iProduct = "FOR_V1"`,
`iInterface(1) = "MKEYBOARD"`.

## Reading a slot

```
SET_FEATURE  06 BB <slot> 00 00 00 00 00      ; request slot contents
GET_FEATURE  06 ...                           ; 8 bytes back
```

`<slot>` is 1-based. Slot 0 returns the same data as slot 1. Unused slots
answer with `FF` in byte 1.

Response layout:

| byte | meaning |
|------|---------|
| 0 | report ID, always `06` |
| 1 | binding type: modifier bitmask (`01` ctrl, `02` shift, `04` alt, `08` win, `10/20/40/80` right-side variants), or `81` left mouse, `82` right mouse, `84` middle mouse, `80` double click, or `FF` = slot not configured |
| 2 | `00` (unused) |
| 3..7 | HID keyboard usage IDs, up to 5, zero-terminated |

Example: `06 00 00 29 00 00 00 00` = "Escape"; `06 03 00 04 ...` = Ctrl+Shift+A.

## Writing a slot

Two 8-byte feature reports per pedal, at least 200 ms apart:

```
report A: 06 <slot> 08 <item0> <item1> <item2> <item3> <item4>
report B: 06 <item5> <item6> <item7> FF 00 00 00
```

The 8-byte *item* is `01 <modifier> 00 <key1> <key2> <key3> <key4> <key5>`
for a key combination, or `04 <mouse code> 00 00 00 00 00 00` for a mouse
button. Clearing a slot uses `06 <slot> 00 FF 00 00 00 00 00`.

A full transaction (as implemented here, matching the reference
implementation that is confirmed on hardware):

```
06 00 00 FF 00 00 00 00            ; start (slot 0, "no operation")
<slot 1 records or clear>
<slot 2 records or clear>
<slot 3 records or clear>
06 04 00 FF 00 00 00 00            ; "no operation"
06 05 00 FF 00 00 00 00            ; "no operation"
06 AA FF FF 00 00 00 00            ; end of transaction
```

Every report is followed by a ~200 ms pause. The new assignment takes effect
only after the device re-enumerates: unplug/re-plug it, or run
`pnputil /restart-device` on its USB node (this part needs administrator
rights — `sfs restart` does it for you through a UAC prompt).

## Key codes

Keys are plain HID keyboard usage IDs (page 0x07), exactly what the built-in
keyboard collection sends. The firmware's keyboard report declares usages
0x00..0x6A, so F13..F17 work while F18 and above are outside the declared
range (the official Windows tool offers F1..F12, letters, digits, arrows and
the usual navigation keys only).

## Notes on the official software and Windows 11

The vendor utility ("Usbhid Keyboard 1.5", `pc_keymouse.exe` /
`HIDKEYBOARD-2.31 LALA.exe`, MFC, 2009-2011) uses the same protocol but
enumerates HID interfaces with `SetupDiGetClassDevsA` +
`SetupDiEnumDeviceInterfaces`. On Windows 11 24H2 that enumeration returns
`ERROR_NO_MORE_ITEMS` immediately (verified experimentally on this machine;
`CM_Get_Device_Interface_ListW` from CfgMgr32 still works), so the tool cannot
find the pedal — which is why this implementation enumerates through
CfgMgr32.

## Sources

* [rgerganov/footswitch](https://github.com/rgerganov/footswitch) — `src/scythe.c` (MIT), the reference implementation for this device.
* [LEAF241/scythe-footswitch](https://github.com/LEAF241/scythe-footswitch) — .NET 8 Windows utility with `docs/protocol.md` (MIT).
* Static analysis of the archived official utilities (`pc_keymouse.exe`, `HIDKEYBOARD-2.31 LALA.exe`) reproduced the same record format and confirmed that the key table maps names to HID usage IDs.
