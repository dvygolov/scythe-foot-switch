# Reverse-engineering notes — Scythe USB Foot Switch (0426:3011)

Working notes gathered while building this tool on Windows 11 24H2
(26100). Everything below is reproducible with the CLI in `cmd/sfs`.

## 1. What Windows sees

```
USB\VID_0426&PID_3011\5&15C311E1&0&9         USB Composite Device, bcdUSB 1.10, class 00
├─ MI_00  HID boot keyboard (class 03/01/01)  report IDs 1 (keyboard) and 4 (mouse)
└─ MI_01  HID vendor defined (03/00/00)       report ID 6, FEATURE only, 8 bytes
```

`BusReportedDeviceDesc` = `MKEYBOARD`, interface string 1 = `MKEYBOARD`,
interface string 2 = `FOR_V1`, no serial number.

`MI_01` has **no interrupt endpoints** (`in=0 out=0 feature=8`), so the only
channel to the firmware is `SET_REPORT`/`GET_REPORT` on the control endpoint.

Full report descriptors can be dumped with `sfs usb` (they are read through
`IOCTL_GET_DESCRIPTOR_FROM_NODE` on the parent USB hub, i.e. without the HID
class driver rewriting them):

```
interface 0 (119 bytes):  keyboard collection (report ID 1, usages 0x00..0x6A,
                          modifier mask 0xE0..0xE7, 5 LED bits) and mouse
                          collection (report ID 4, 8 buttons, int16 X/Y, int8 wheel)
interface 1 (23 bytes):   06 00 FF 09 01 A1 01 85 06 09 01 15 00 26 FF 00
                          95 07 75 08 B1 06 C0
```

The last descriptor is the whole configuration protocol surface: one feature
report (ID 6) with seven 8-bit fields, logical range 0..255.

## 2. Windows 11 24H2 and the official utility

The vendor tool (MFC, 32-bit, 2009–2011) imports
`SETUPAPI!SetupDiGetClassDevsA`, `SetupDiEnumDeviceInterfaces`,
`SetupDiGetDeviceInterfaceDetailA`, `SetupDiDestroyDeviceInfoList`, plus
`HID.DLL!HidD_GetAttributes`, `HidD_GetPreparsedData`, `HidP_GetCaps`,
`HidD_SetFeature`, `HidD_GetFeature`, and it opens the path with `CreateFileA`.

On this machine `SetupDiEnumDeviceInterfaces` for `GUID_DEVINTERFACE_HID`
returns `FALSE` with `ERROR_NO_MORE_ITEMS` for the very first index, even
though `pnputil /enum-interfaces /class {4d1e55b2-...}` lists 270 HID
interfaces. The same happens in a 20-line C# probe, and regardless of
elevation. `CM_Get_Device_Interface_ListW` (CfgMgr32) returns the list
correctly, which is why recent hidapi versions switched to it.

This is exactly why the official tool shows "Usb HIDKB Not Connected!" on
Windows 11 while the pedal itself keeps working.

### Proving it with a proxy DLL

`tools/proxy` contains two 32-bit proxy DLLs:

* `setupapi.dll` — implements the four `SetupDi*` functions the tool imports on
  top of CfgMgr32 (same data the old API would have returned), forwards the
  remaining 678 exports to `setupapi_real.dll`;
* `hid.dll` — logs every `HidD_SetFeature` / `HidD_GetFeature` /
  `HidD_GetAttributes` / `HidP_GetCaps` call with its bytes, forwards the rest
  to `hid_real.dll`.

Build (`tools/proxy/build.sh`, needs `g++-mingw-w64-i686`), drop the DLLs next
to the vendor `.exe`, run it: the UI starts, lists the pedal and logs look like

```
[hid] HidP_GetCaps -> usage=FF00/0001 in=0 out=0 feat=8
[hid] HidD_GetAttributes(h=...) -> 0426:3011 ver=0100
[hid] HidD_SetFeature(h=..., len=8) 06 BB 01 00 00 00 00 00 -> 1
[hid] HidD_GetFeature(h=..., len=8 id=6) 06 00 00 29 ...   -> 1
```

so the same feature-report protocol can be watched live. (The proxy is a
debugging tool only; this program talks to the device directly.)

## 3. Key table of the official tool

The vendor `.exe` stores its key table as `{uint32 usage; char *name}` pairs in
`.data`. Extracting them shows plain HID usage IDs, e.g.

| name | value |
|------|-------|
| `Esc` | 0x29 |
| `CapsLock` | 0x39 |
| `Enter` | 0x28 (main) / 0x58 (keypad) |
| `a` | 0x04 |
| `F1` | 0x3A … `F12` 0x45 |
| `Space` | 0x2C |
| `Ctrl` | 0xE1 (used as a modifier *bit*, not as a key) |
| `Window` | 0xE3 |
| `PrintScreen` | 0x46 |
| `NumLock` | 0x53 |

which matches the HID Usage Tables page 0x07 and the reference
implementations, so no vendor-specific key encoding is involved.

## 4. Slot semantics observed on hardware

* reads: slot `n` for `n = 1..3`; slot `0` mirrors slot `1`; unused slots
  return `FF` in byte 1;
* a write transaction must include every slot you want to keep — the device
  rewrites the whole assignment block, hence read-modify-write before writing;
* after a successful write the values are already readable via GET_FEATURE, but
  the keyboard collection keeps sending the *old* keys until the device
  re-enumerates (unplug/re-plug, or disable+enable the USB device node, which
  requires administrator rights);
* 8-byte payloads only: report ID must be the first byte, padding with zeros.

## 5. Alternative vendors / other generations

* `055a:0998` (Scythe "USB Foot Switch 2" with newer firmware) uses a completely
  different protocol with 0x48-byte feature reports and a checksum; it is out of
  scope here.
* PCsensor/iKKEA/Kinesis pedals use other VID/PIDs and other protocols.

## 6. Tools used

* `sfs list|info|get|set|getfeat|setfeat` — this repository.
* `sfs usb` — raw USB descriptors through the hub driver (the USBView trick).
* `tools/proxy` — see above.
* `pefile` + hand disassembly for the official binaries.
