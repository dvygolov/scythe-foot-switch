// setupapi.dll proxy: fixes HID device-interface enumeration on Windows 11
// 24H2 builds where SetupDiEnumDeviceInterfaces returns nothing, and lets a
// legacy 32-bit vendor tool find the pedal. Only the four functions the
// Scythe tools import are implemented (via CfgMgr32); every other export is
// forwarded to setupapi_real.dll (a copy of the system setupapi.dll).
//
// Build (32-bit, the vendor tools are PE32):
//   i686-w64-mingw32-gcc -shared -O2 -o setupapi.dll setupapiproxy.c setupapi.def
//     -lcfgmgr32 -lkernel32 -Wl,--enable-stdcall-fixup
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <setupapi.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <stdarg.h>

// GUID_DEVINTERFACE_HID {4D1E55B2-F16F-11CF-88CB-001111000030}
static const GUID GUID_HID = {0x4D1E55B2, 0xF16F, 0x11CF, {0x88, 0xCB, 0x00, 0x11, 0x11, 0x00, 0x00, 0x30}};

#define CM_GET_DEVICE_INTERFACE_LIST_PRESENT 0x00000001
#define CR_SUCCESS 0

typedef DWORD(WINAPI *PFN_Size)(PULONG, LPGUID, PCWSTR, ULONG);
typedef DWORD(WINAPI *PFN_List)(LPGUID, PCWSTR, PWSTR, ULONG, ULONG);

typedef struct {
	char path[1024];
} Entry;

typedef struct {
	DWORD count;
	Entry *e;
} DevInfoSet;

static PFN_Size pSize;
static PFN_List pList;

static void dbg(const char *fmt, ...)
{
	char buf[2048];
	va_list ap;
	va_start(ap, fmt);
	vsnprintf(buf, sizeof(buf), fmt, ap);
	va_end(ap);
	OutputDebugStringA("[setupapi-proxy] ");
	OutputDebugStringA(buf);
	OutputDebugStringA("\n");
	FILE *f = fopen("proxy.log", "a");
	if (f) {
		SYSTEMTIME st;
		GetLocalTime(&st);
		fprintf(f, "%02u:%02u:%02u.%03u [setupapi] %s\n", st.wHour, st.wMinute, st.wSecond, st.wMilliseconds, buf);
		fclose(f);
	}
}

static void init(void)
{
	if (pSize)
		return;
	HMODULE m = LoadLibraryA("cfgmgr32.dll");
	if (m) {
		pSize = (PFN_Size)(void (*)(void))GetProcAddress(m, "CM_Get_Device_Interface_List_SizeW");
		pList = (PFN_List)(void (*)(void))GetProcAddress(m, "CM_Get_Device_Interface_ListW");
	}
	dbg("cfgmgr32: size=%p list=%p", (void *)pSize, (void *)pList);
}

static HDEVINFO makeSet(DWORD count)
{
	DevInfoSet *s = (DevInfoSet *)calloc(1, sizeof(DevInfoSet));
	s->count = count;
	s->e = (Entry *)calloc(count ? count : 1, sizeof(Entry));
	return (HDEVINFO)s;
}

__declspec(dllexport) HDEVINFO WINAPI SetupDiGetClassDevsA(const GUID *classGuid, PCSTR enumerator, HWND hwndParent, DWORD flags)
{
	init();
	char guid[64] = {0};
	if (classGuid) {
		snprintf(guid, sizeof(guid), "{%08lX-%04X-%04X}", (unsigned long)classGuid->Data1, classGuid->Data2, classGuid->Data3);
	}
	dbg("SetupDiGetClassDevsA(class=%s enum=%s flags=0x%08lX)", classGuid ? guid : "NULL", enumerator ? enumerator : "NULL", (unsigned long)flags);

	int wantHid = 0;
	if (classGuid && IsEqualGUID(classGuid, &GUID_HID))
		wantHid = 1;
	else if (!classGuid && (flags & DIGCF_ALLCLASSES))
		wantHid = 1; // we can only speak about HID

	if (!(flags & DIGCF_DEVICEINTERFACE) || !wantHid || !pSize || !pList) {
		dbg(" -> unsupported request, returning empty set");
		return makeSet(0);
	}

	ULONG len = 0;
	DWORD cr = pSize(&len, (LPGUID)&GUID_HID, NULL, CM_GET_DEVICE_INTERFACE_LIST_PRESENT);
	if (cr != CR_SUCCESS || len < 2) {
		dbg(" -> CM size failed cr=%lu len=%lu", (unsigned long)cr, (unsigned long)len);
		return makeSet(0);
	}
	PWSTR buf = (PWSTR)malloc((size_t)len * sizeof(WCHAR));
	cr = pList((LPGUID)&GUID_HID, NULL, buf, len, CM_GET_DEVICE_INTERFACE_LIST_PRESENT);
	if (cr != CR_SUCCESS) {
		dbg(" -> CM list failed cr=%lu", (unsigned long)cr);
		free(buf);
		return makeSet(0);
	}

	// Count entries of the REG_SZ_MULTI_SZ.
	DWORD n = 0;
	for (ULONG i = 0; i < len && buf[i];) {
		ULONG j = i;
		while (j < len && buf[j])
			j++;
		n++;
		i = j + 1;
	}
	HDEVINFO set = makeSet(n);
	DevInfoSet *s = (DevInfoSet *)set;
	DWORD k = 0;
	for (ULONG i = 0; i < len && buf[i] && k < n;) {
		ULONG j = i;
		while (j < len && buf[j])
			j++;
		int m = WideCharToMultiByte(CP_ACP, 0, buf + i, (int)(j - i), s->e[k].path, sizeof(s->e[k].path) - 1, NULL, NULL);
		s->e[k].path[m > 0 ? m : 0] = 0;
		dbg("   [%lu] %s", (unsigned long)k, s->e[k].path);
		k++;
		i = j + 1;
	}
	free(buf);
	dbg(" -> %lu interfaces", (unsigned long)n);
	return set;
}

__declspec(dllexport) BOOL WINAPI SetupDiEnumDeviceInterfaces(HDEVINFO set, PSP_DEVINFO_DATA devInfoData,
                                                              CONST GUID *InterfaceClassGuid, DWORD memberIndex,
                                                              PSP_DEVICE_INTERFACE_DATA out)
{
	DevInfoSet *s = (DevInfoSet *)set;
	dbg("SetupDiEnumDeviceInterfaces(set=%p idx=%lu)", (void *)set, (unsigned long)memberIndex);
	if (!s || memberIndex >= s->count) {
		SetLastError(ERROR_NO_MORE_ITEMS);
		return FALSE;
	}
	out->cbSize = sizeof(SP_DEVICE_INTERFACE_DATA);
	out->InterfaceClassGuid = GUID_HID;
	out->Flags = 0; // active
	out->Reserved = (ULONG_PTR)(memberIndex + 1);
	return TRUE;
}

__declspec(dllexport) BOOL WINAPI SetupDiGetDeviceInterfaceDetailA(HDEVINFO set, PSP_DEVICE_INTERFACE_DATA ifc,
                                                                   PSP_DEVICE_INTERFACE_DETAIL_DATA_A detail,
                                                                   DWORD size, PDWORD required, PSP_DEVINFO_DATA devInfo)
{
	DevInfoSet *s = (DevInfoSet *)set;
	dbg("SetupDiGetDeviceInterfaceDetailA(set=%p ifc=%p detail=%p size=%lu req=%p)", (void *)set, (void *)ifc,
	    (void *)detail, (unsigned long)size, (void *)required);
	if (!s || !ifc || ifc->Reserved == 0 || ifc->Reserved > s->count) {
		SetLastError(ERROR_INVALID_PARAMETER);
		return FALSE;
	}
	const char *path = s->e[ifc->Reserved - 1].path;
	DWORD needed = (DWORD)(sizeof(SP_DEVICE_INTERFACE_DETAIL_DATA_A) + strlen(path));
	if (required)
		*required = needed;
	if (!detail || size < needed) {
		SetLastError(ERROR_INSUFFICIENT_BUFFER);
		return FALSE;
	}
	if (detail->cbSize != sizeof(SP_DEVICE_INTERFACE_DETAIL_DATA_A)) {
		dbg("   unexpected cbSize %lu (expected %u)", (unsigned long)detail->cbSize, (unsigned)sizeof(SP_DEVICE_INTERFACE_DETAIL_DATA_A));
		SetLastError(ERROR_INVALID_PARAMETER);
		return FALSE;
	}
	strcpy(detail->DevicePath, path);
	dbg("   -> %s", path);
	return TRUE;
}

__declspec(dllexport) BOOL WINAPI SetupDiDestroyDeviceInfoList(HDEVINFO set)
{
	DevInfoSet *s = (DevInfoSet *)set;
	dbg("SetupDiDestroyDeviceInfoList(%p)", (void *)set);
	if (s) {
		free(s->e);
		free(s);
	}
	return TRUE;
}

BOOL WINAPI DllMain(HINSTANCE h, DWORD reason, LPVOID r)
{
	(void)h;
	(void)r;
	if (reason == DLL_PROCESS_ATTACH)
		init();
	return TRUE;
}
