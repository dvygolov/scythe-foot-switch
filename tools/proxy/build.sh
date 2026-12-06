#!/usr/bin/env bash
# Builds the two proxy DLLs (32-bit) used to run the official Scythe tools on
# Windows 11 24H2 and log their HID traffic. Requires g++-mingw-w64-i686
# (apt) and python3-pefile (pip).
#
# Output: dist/proxy32/{setupapi.dll,setupapi_real.dll,hid.dll,hid_real.dll}
set -euo pipefail
cd "$(dirname "$0")"
SYSWOW64=${SYSWOW64:-/mnt/c/Windows/SysWOW64}
OUT=dist/proxy32
mkdir -p "$OUT"

python3 - "$SYSWOW64" <<'EOF'
import sys, pefile
sysdir = sys.argv[1]
def exports(name):
    pe = pefile.PE(f"{sysdir}/{name}.dll")
    return [e.name.decode() for e in pe.DIRECTORY_ENTRY_EXPORT.symbols if e.name]
HID_HOOKED = {"HidD_SetFeature", "HidD_GetFeature", "HidD_GetAttributes", "HidP_GetCaps"}
SETUPAPI_HOOKED = {"SetupDiGetClassDevsA", "SetupDiEnumDeviceInterfaces", "SetupDiGetDeviceInterfaceDetailA", "SetupDiDestroyDeviceInfoList"}
for name, hooked in (("hid", HID_HOOKED), ("setupapi", SETUPAPI_HOOKED)):
    with open(f"{name}.def", "w") as f:
        f.write(f"LIBRARY {name}\nEXPORTS\n")
        for e in exports(name):
            if e in hooked:
                f.write(f"  {e}\n")
            else:
                f.write(f"  {e} = {name}_real.{e}\n")
    print(f"{name}.def written ({len(exports(name))} exports)")
EOF

CC=i686-w64-mingw32-gcc
$CC -shared -O2 -o "$OUT/setupapi.dll" setupapiproxy.c setupapi.def -lcfgmgr32 -Wl,--enable-stdcall-fixup -Wl,--exclude-all-symbols
$CC -shared -O2 -o "$OUT/hid.dll" hidproxy.c hid.def -Wl,--enable-stdcall-fixup -Wl,--exclude-all-symbols
cp "$SYSWOW64/setupapi.dll" "$OUT/setupapi_real.dll"
cp "$SYSWOW64/hid.dll" "$OUT/hid_real.dll"

python3 - "$OUT" <<'EOF'
import sys, pefile, os
out = sys.argv[1]
for name in ("setupapi", "hid"):
    pe = pefile.PE(f"{out}/{name}.dll")
    exp = {e.name.decode(): e for e in pe.DIRECTORY_ENTRY_EXPORT.symbols}
    fwd = [n for n, e in exp.items() if e.forwarder]
    print(f"{name}.dll: {len(exp)} exports, {len(fwd)} forwarded; machine=0x{pe.FILE_HEADER.Machine:x}")
    for must in ({"setupapi": ["SetupDiGetClassDevsA", "SetupDiEnumDeviceInterfaces", "SetupDiGetDeviceInterfaceDetailA", "SetupDiDestroyDeviceInfoList"],
                  "hid": ["HidD_SetFeature", "HidD_GetFeature", "HidD_GetAttributes", "HidP_GetCaps"]}[name]):
        print(f"   {must}: {'ok (implemented)' if must in exp and not exp[must].forwarder else 'MISSING'}")
EOF
ls -la "$OUT"
