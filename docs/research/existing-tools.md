# Existing tools & protocol — Scythe USB Foot Switch (USB VID 0426 / PID 3011)

Desk research, 2026-12-06. Everything marked **[V]** was read in source code, a fetched page, or my own static
disassembly of the archived official binaries (no device was touched). **[U]** = unverified / inferred / not fetched.
Local copies of all quoted sources and the disassembly listings are in `research/tools/evidence/`.

## Summary

- The configuration protocol for `0426:3011` is **public and already implemented twice in open source**:
  `rgerganov/footswitch` (C/hidapi, MIT, program `scythe`, 2018, ~500 stars, still maintained) and
  `LEAF241/scythe-footswitch` (C#/.NET 8, **Windows 11**, MIT, July 2026, GUI+CLI, targets exactly `0426:3011` / `MI_01`).
- It is **not** an output-report protocol: all three implementations (incl. the official Scythe software) use
  **HID Feature reports, Report ID `0x06`, 8-byte buffer (Report ID + 7 payload bytes)** on the vendor interface `MI_01`
  (usage page `0xFF00`). On Windows this is plain `HidD_SetFeature` / `HidD_GetFeature` — no custom driver, no admin rights.
- Read = `SET_FEATURE 06 BB <slot>` then `GET_FEATURE` (8 bytes). Write = a sequence of 8-byte SET_FEATURE records
  `<slot>,08,<8-byte item>,FF` (split in two reports) or `<slot>,00,FF` (nop), 200 ms apart, terminated by `06 AA FF`;
  the device must be unplugged/replugged afterwards.
- The 8-byte item is `01 <mod> k1 k2 k3 k4 k5 00` (keyboard; mod bits CTRL=1 SHIFT=2 ALT=4 WIN=8; HID usage IDs) or
  `04 <btn> 00…` (mouse; `81` left, `82` right, `84` middle*, `80` double click). Max 5 keys; no consumer/multimedia keys.
- The official Scythe utilities (archived: `pc_keymouse.exe` 2009 for single/triple, `pc_keymouse_2.exe` 2010 for double,
  `HIDKEYBOARD-2.31 LALA.exe` 2011 = "LALA V 2.32") are a generic Chinese OEM app; my disassembly confirms the same
  report format **but 0-based slot indices 0..6**, whereas rgerganov (confirmed by users on real hardware) uses **1-based 1..3**.
  This is the only real open question → resolve by reading slots 0..6 on the real device (see §4).
- **Most promising path:** port the already-known feature-report protocol to Go (Windows `hid.dll` x/sys or `golang.org/x/sys/windows` + `setupapi`), modelled on `LEAF241` (Windows 11, exact same device) and `rgerganov` (reference byte layout); verify the slot index base on hardware before writing.
- "MKEYBOARD" / "FOR_V1": neither string appears in any public tool or page I could reach [V for the tools/pages listed]; `MKEYBOARD` is only the USB interface string seen on `0426:3011` (also on linux-hardware.org).

## 1. Table of found tools / projects

| Name | URL | Lang / platform | VID:PID targeted | Status | What it does |
|---|---|---|---|---|---|
| rgerganov/footswitch — `scythe` | https://github.com/rgerganov/footswitch (src/scythe.c) | C, hidapi; Linux/macOS | **0426:3011** (`scythe`); 055a:0998 (`scythe2`); PCsensor family (`footswitch`, `footswitch1p`) | Maintained (created 2012, last push 2026-06-24, 498★, MIT, in AUR/Homebrew/debian) | CLI: read pedals, program key / modifier / mouse-button per pedal (1–3) |
| LEAF241/scythe-footswitch | https://github.com/LEAF241/scythe-footswitch | C# / .NET 8, WPF GUI + CLI, **Windows 11** | **0426:3011** only (README explicitly excludes 055a:0998) | "Initial release" 2026-07-17, 0★, MIT, CI | Reads/backs up/writes left+right pedal assignments over `HidD_SetFeature/GetFeature` on `MI_01`; selects the HID interface by `FeatureReportByteLength == 8` |
| Official Scythe software (OEM "pc_keymouse" / "Usbhid Keyboard 1.5" by "losir", `hidUsb.EXE`) | Wayback copies of http://scythe.co.jp/driver/{usb1footswitch,usb2footswitch,usb3footswitch,foot-switch2-2.31}.zip | Win32 MFC (x86), SetupAPI + hid.dll | VID **0x0426 with no PID check** (also 046f:3324, 03f9:3201, 0403:6014, 041e:3121, 040c:3112), requires `FeatureReportByteLength == 8` | 2009–2011, Japanese Scythe site; crashes on Win7 with `0xc00000005` unless DEP is disabled (Scythe FAQ) | The reference configuration utility; feature-report protocol (§3.3) |
| xemexys/usb_footswitch_driver | https://bitbucket.org/xemexys/usb_footswitch_driver | C, Linux kernel module | **0426:3011** | 2013, GPL, unmaintained | Input driver for interface 0 only (maps default keys `1/2/3`); **no config protocol** |
| ericfitz/footswitch | https://github.com/ericfitz/footswitch | Swift, macOS menu-bar app | lists 0426:3011 → `scythe` protocol family (same constants as rgerganov) | 2026, 3★ | Detect/program PCsensor-family pedals incl. Scythe gen-1; not inspected further [U] |
| larajeftic/Footswitch | https://github.com/larajeftic/Footswitch | C | same as rgerganov | 2025, 0★ | Copy of rgerganov (identical file sizes) [U] |
| Mte90/pydal | https://github.com/Mte90/pydal | Python, evdev | any keyboard | 2018 | evdev listener for the pedal's *keys*; no config protocol |
| clintpurser/footswitch, oxzi/pedal, BrNi05/StepKeys | GitHub | Go | PCsensor family (`footswitch` family) / serial / generic | — | Go foot-switch tools, **none** support 0426:3011 [V READMEs] |
| Scythe "Alternative_Programming_Software.zip" (Linux, with source) | ftp://ftp.scythe-eu.com/Software/USB-Foot-Switch-II/ (dead; not in Wayback) | ? | 0426:3011 [U] | unreachable | Mentioned in rgerganov issue #5 (2016) — could not be obtained |

## 2. Device identity facts

- `usb.ids`: `0426  Integrated Device Technology, Inc.` — no entry for PID `3011` [V, linux-usb.org/usb.ids].
  The chip vendor's VID is used; the product is sold as **Scythe USB Foot Switch 2** (JP: USBフットスイッチ２), models
  `USB 1FS-2 / 2FS-2 / 3FS-2` (single/double/triple) — all three share `0426:3011` [V: rgerganov README lists one ID for all; xemexys `FS_PEDALS` is a compile-time choice; the official exes for single/triple are byte-identical in `.text`].
- linux-hardware.org: "Device 'Integrated Device Technology Keyboard' ID USB 0426:3011 Class 03-01-01 … Name Keyboard … Subsystem MKEYBOARD" [V].
- Official product page (Scythe EU, archived 2019): "Compatible OS: Windows XP/VISTA/7/8/10 (with software LALA V 2.32) Once set up on a Windows OS using the supplied software, USB Foot Switch II can be used on Mac and Linux operating systems." and "Functions Unable to Perform by this Product: Mouse scroll, 4th or later button of mouse, Multimedia key functions, Keys not used by 101/102 English keyboard. … (Example: F1 key alone cannot be appointed)." [V]
- Other brands on the same VID/PID: **none found** [V for GitHub repo search "0426 3011", "MKEYBOARD", "scythe foot switch"]. The OEM tool's other accepted IDs belong to unrelated keyboard controllers (KeyTronic, FTDI, Creative, Crystal Semiconductor per `usb.ids`) — not pedals. PCsensor/iKKEA/Kinesis pedals use different VIDs (0c45, 413d, 1a86, 3553, 5131) [V: rgerganov + ericfitz device tables].

## 3. Protocol facts (verbatim)

### 3.1 rgerganov/footswitch `src/scythe.c` [V] — https://github.com/rgerganov/footswitch/blob/master/src/scythe.c

Device open: `dev = hid_open(0x0426, 0x3011, NULL);`

Templates and key positions:
```c
const unsigned char KEY_DATA[13]   = {0x06, 0x00, 0x08, 0x01, 0x00, 0x00, 0x00, 0x00,
                                      0x06, 0x00, 0x00, 0x00, 0xff};
const unsigned char MOUSE_DATA[12] = {0x06, 0x00, 0x08, 0x04, 0x00, 0x00, 0x00, 0x00,
                                      0x06, 0x00, 0x00, 0xff};
...
int indarr[5] = {6, 7, 9, 10, 11};   /* where up to 5 HID usage IDs go */
pedals[curr_pedal].data[4] |= mod;   /* modifier byte */
```
Read:
```c
unsigned char query[8] = {0x06, 0xbb, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00};
for (i = 0 ; i < 3 ; i++) {
    query[0] = 6; query[1] = 0xbb; query[2] = i + 1;
    r = hid_send_feature_report(dev, query, 8);
    r = hid_get_feature_report(dev, response, 8);
    if ((response[1] >= 0x80 && response[1] <= 0x82) || response[1] == 0x84) print_mouse(response);
    else if (response[1] == 0xff) printf("undefined");
    else print_key(response);          /* modifiers from response[1], keys from response[3..7] until 0 */
```
Mouse codes: `0x81 mouse_left, 0x82 mouse_right, 0x84 mouse_middle, 0x80 mouse_double` (`0x84` added 2019 by a patch of Miod Vallat).
Write:
```c
unsigned char nop[8] = {0x06, 0x00, 0x00, 0xff, 0x00, 0x00, 0x00, 0x00};
unsigned char end[8] = {0x06, 0xaa, 0xff, 0xff, 0x00, 0x00, 0x00, 0x00};
send_report(nop, 8);                         /* slot 0 */
for (i = 0 ; i < 3 ; i++) {
    if (pedals[i].data_len > 0) { send_report(&pedals[i].data[0], 8); send_report(&pedals[i].data[8], 8); }
    else { nop[1] = i + 1; send_report(nop, 8); }
}
nop[1] = 4; send_report(nop, 8);  nop[1] = 5; send_report(nop, 8);
send_report(end, 8);
printf("Done. Unplug the footswitch and then plug it back again.\n");
...
r = hid_send_feature_report(dev, ptr, len);  ... usleep(200 * 1000);
```
`src/common.h`: `CTRL = 1, SHIFT = 2, ALT = 4, WIN = 8`; `src/common.c` keymap = HID usage IDs (`"a" 0x04 … "f24" 0x73`, `"Control_L" 0xe0` …).
PR #106 (2026) explains the interface choice: "interface 0 — keyboard/mouse, which macOS refuses to let an unprivileged process open … interface 1 — the vendor interface that carries the config protocol".

### 3.2 LEAF241/scythe-footswitch (Windows 11) [V] — https://github.com/LEAF241/scythe-footswitch

`docs/protocol.md`:
> Vendor ID: `0426` · Product ID: `3011` · USB speed: Full-Speed · Configuration interface: `MI_01` · HID usage page: `FF00` · HID usage: `0001` · Feature report length: 8 bytes · Feature report ID: `06`
> "The composite input interface (`MI_00`) exposes keyboard and mouse top-level collections. The configuration utility deliberately opens only the vendor-defined `MI_01` collection."
> "Both left and right assignments must be present in every write transaction. … F13–F24 and arbitrary raw usage IDs are not exposed because the original first-generation firmware is limited to a 101/102-key range. … The device must be unplugged and reconnected after a successful write."

`src/Footswitch.Core/Protocol/ScytheProtocol.cs`:
```csharp
internal const byte ReportId = 0x06;  internal const int ReportLength = 8;
private static readonly int[] KeyPositions = [6, 7, 9, 10, 11];
private static readonly byte[] KeyTemplate   = [0x06, 0x00, 0x08, 0x01, 0x00, 0x00, 0x00, 0x00, 0x06, 0x00, 0x00, 0x00, 0xFF];
private static readonly byte[] MouseTemplate = [0x06, 0x00, 0x08, 0x04, 0x00, 0x00, 0x00, 0x00, 0x06, 0x00, 0x00, 0xFF];
private static readonly byte[] EndReport     = [0x06, 0xAA, 0xFF, 0xFF, 0x00, 0x00, 0x00, 0x00];
// read:  query = [06, BB, pedal, 0,0,0,0,0]; SetFeature; GetFeature(0x06, 8)
// write: NoOperationReport(0); pedals 1..3 (data or [06,slot,00,FF,…]); NoOperationReport(4); NoOperationReport(5); EndReport   (200 ms delay)
```
Windows transport (`Hid/HidFeatureConnection.cs`): opens the interface path with `GENERIC_READ|GENERIC_WRITE`, then
`HidD_SetFeature(handle, report, 8)` / `HidD_GetFeature(handle, report[0]=0x06, 8)`; enumeration via `SetupDiGetClassDevsW` + `HidD_GetAttributes` + `HidP_GetCaps` (`Hid/HidNative.cs`). README (JA): "Windows標準HIDドライバを使うため、専用ドライバ、管理者権限、常駐サービスは必要ありません" (no custom driver / admin / service needed).

### 3.3 Official Scythe utility — my static disassembly [V] (`research/tools/evidence/official-exe-disasm/`)

Binaries (Wayback, `http://scythe.co.jp/driver/…`): `usb1footswitch/pc_keymouse.exe` (2009-12-14, md5 ef2971d0…, **identical `.text`** to `usb3footswitch/pc_keymouse.exe`), `usb2footswitch/pc_keymouse_2.exe` (2010-03-03, md5 cd459245…), `foot-switch2-2.31/HIDKEYBOARD-2.31 LALA.exe` (2011-12-19, md5 4edbd348…, same logic relocated). Version resource: `CompanyName "", FileDescription "hidUsb Microsoft", InternalName "hidUsb", OriginalFilename "hidUsb.EXE", (C) 2009`; about-box "Usbhid Keyboard 1.5 Designed by losir". Strings: "Usb HIDKB Not Connected!", "No Defined Data!", "Save Key Successful!", "Save Key Error!", "Mouse Left   Click", "Mouse Right  Click", "Mouse Double Click", `msmap.dat`.

Imports: `SETUPAPI!SetupDiGetClassDevsA/EnumDeviceInterfaces/GetDeviceInterfaceDetailA/DestroyDeviceInfoList`, `HID.DLL!HidD_GetHidGuid/GetAttributes/GetPreparsedData/HidP_GetCaps/HidD_SetFeature/HidD_GetFeature`, `KERNEL32!CreateFileA` (no `WriteFile`/`ReadFile` on the HID handle).

Device match (0x405e60…0x406034): after `HidP_GetCaps == 0x110000`:
```
cmp ax,0x426            ; VID 0426 → accepted with NO PID check
je  accepted
cmp ax,0x46f / 0x3f9 / 0x403 / 0x41e / 0x40c  (+ PIDs 0x3324 / 0x3201 / 0x6014 / 0x3121 / 0x3112)
accepted: cmp BYTE PTR [caps+8],0x8   ; FeatureReportByteLength must be 8
```
`SendFeatureReport(data,len)` (0x406040): `buf[0]=0x06; copy ≤7 bytes → HidD_SetFeature(h,buf,8); if more: Sleep(200) and repeat`.
`ReadFeatureReport(slot,buf,size)` (0x406190): `buf={06,BB,slot}; HidD_SetFeature; buf[0]=06; HidD_GetFeature(h,buf,8)`.
Read-all (0x4033c0): `for slot = 0; slot < 7; slot++ → ReadFeatureReport(slot,…)`; response byte 1: `FF`→"No Defined Data!", `81`→"Mouse Left Click", `82`→"Mouse Right Click", `80`→"Mouse Double Click", else keyboard (bytes 1..7 copied as `{mod,…,keys}`).
Write (0x402360): builds per group an 11-byte entry `{slot, 08, <8 bytes of the first key-list item>, FF}` (entry builder 0x404410 copies exactly 8 bytes, count forced to 8) or `{slot, 00, FF}`, sends it via `SendFeatureReport(entry, 8+3)` → two feature reports `06 slot 08 b0..b4` + `06 b5 b6 b7 FF 00 00 00`; **loops `slot = 0..6`**; finally `SendFeatureReport({AA,FF},2)` → `06 AA FF …`; then "Save Key Successful!".

So the official 8-byte item layout agrees with rgerganov's templates: `01 <mod> k1 k2 k3 k4 k5 00` (keyboard) / `04 <btn> 00 00 00 00 00 00` (mouse), framed as `<slot> 08 <item> FF`.

### 3.4 Scythe gen-2 (`055a:0998`, "USB Foot Switch 2" with newer firmware) — NOT applicable [V]
`src/scythe2.c`: 0x48-byte feature reports `05 96 A5 … checksum`, offsets from `BXKBSettingLib.dll` (`+0x10B0`, `+0x10E0`, `+0x1540`); 6 pedals; mod `0xF0` = keyboard, `0xC0` = mouse. rgerganov issue #79 confirms the ID change ("Just got a couple of Scythe USB Single foot switch 2 … it is now 055a:0998 … tried just swapping the IDs and rebuilding, didn't work").

## 4. Open questions / discrepancies (need a hardware check)

1. **Slot index base.** Official tools: slots `0..6` (read and write). rgerganov/LEAF241: read `1..3`, write `0(nop),1,2,3,4(nop),5(nop)`. rgerganov's 1-based mapping is confirmed by users on `0426:3011` hardware (issue #5 alexandercurtis 2018 "I can confirm that this works"; middle-button patch 2019; PR #77 2022), so it is not simply wrong. Plausible reconciliation (unverified): the device may assign write records sequentially and/or accept both bases on read. **Test:** send `06 BB n` for n = 0..6 and record which return non-`FF` and which pedal each corresponds to; then write distinct keys to the two candidate slots.
2. **Read-response byte 2.** rgerganov decodes keys from bytes 3..7 (skipping byte 2); the official tool copies bytes 1..7 into `{mod, b2, k…}`. Which byte holds the first key on read is not documented — verify with a known configuration (e.g. factory default `1`/`2`/`3` = usage `1E`/`1F`/`20`, per xemexys driver default scancodes 30/31/32).
3. Middle mouse button `0x84` exists only in rgerganov's code (patch by Miod Vallat); the official UI offers left/right/double only. Scythe's page says "4th or later button" is unsupported.
4. Pedal press/release behaviour: rgerganov (issue #78): "the switches that I have don't support this. They always send `press` and `release` events to the OS." (no hold-modifier mode on gen-1).
5. Pedal count detection: no tool probes it; read slots and treat `FF` as "no pedal" (LEAF241 hard-codes 2, rgerganov 3).

## 5. Sources

- rgerganov/footswitch — README, `src/scythe.c`, `src/scythe2.c`, `src/common.[ch]`, `src/footswitch.c`, PR #106 — https://github.com/rgerganov/footswitch
- rgerganov issues: #5 (Scythe support history, link to `Alternative_Programming_Software.zip` and the Bitbucket driver), #33 (PR), #36, #40, #60, #78, #79 (055a:0998), #99 (play/pause on gen-2 via `mod=0xD0 code=3`) — https://github.com/rgerganov/footswitch/issues/
- LEAF241/scythe-footswitch — README.md, docs/protocol.md, src/Footswitch.Core/{Protocol,Hid,Services,Models} — https://github.com/LEAF241/scythe-footswitch
- xemexys/usb_footswitch_driver (Bitbucket API) — https://bitbucket.org/xemexys/usb_footswitch_driver/src/master/src/footswitch.c
- ericfitz/footswitch docs/supported-devices.md — https://github.com/ericfitz/footswitch
- Official Scythe software (Wayback): http://scythe.co.jp/driver/usb1footswitch.zip (20101223060548), usb2footswitch.zip (20101223041926), usb3footswitch.zip (20101223034203), foot-switch2-2.31.zip (20160325191706)
- Scythe Japan FAQ "FootSwitch付属のソフトウェアを起動できないエラーの解消方法" (Win7 / XP): http://scythe.co.jp/faq/foot-switch-7.html, foot-switch-xp.html (2010)
- Scythe Japan product page USBフットスイッチ２: http://www.scythe.co.jp/en/products/inputdevice/usbfootswitch2.html (2011); Scythe EU "USB Foot Switch II": https://www.scythe-eu.com/en/products/pc-accessory/usb-foot-switch-ii.html (archived 2019)
- Scythe EU software (listed in Wayback CDX, **not fetched** — Wayback returned HTTP 429): http://scythe-eu.com/fileadmin/Support/OKI/USB-Foot-Switch-Software/USB-Foot-Switch-{Single,Double,Triple}.rar (2014–2015); forum threads "footswitch-2-tried-all-alternative-software-still-doesnt-work" (2018), "usb-foot-switch-ii-software-update-available" (2015) [U]
- linux-usb.org usb.ids (0426 = Integrated Device Technology) — http://www.linux-usb.org/usb.ids
- linux-hardware.org device page — https://linux-hardware.org/?id=usb:0426-3011
- Search engines: DuckDuckGo HTML/lite, Bing, Google, Brave, Mojeek all returned bot-challenges or unrelated results from this host; StackExchange API had 0 hits; Reddit API blocked. Findings therefore come from the GitHub API, direct fetches, Bitbucket API and the Wayback Machine CDX.
