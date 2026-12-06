// hid.dll proxy: logs every HidD_SetFeature / HidD_GetFeature (plus the
// attribute/caps queries) a program sends to HID devices, and forwards
// everything to hid_real.dll (a copy of the system hid.dll).
//
// Build (32-bit, the vendor tools are PE32):
//   i686-w64-mingw32-gcc -shared -O2 -o hid.dll hidproxy.c hid.def -lkernel32
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <stdio.h>
#include <stdarg.h>
#include <string.h>

typedef BOOLEAN(WINAPI *FnReport)(HANDLE, PVOID, ULONG);
typedef BOOLEAN(WINAPI *FnAttrs)(HANDLE, PVOID);
typedef LONG (WINAPI *FnCaps)(PVOID, PVOID);

#pragma pack(push, 4)
typedef struct {
	ULONG Size;
	USHORT VendorID;
	USHORT ProductID;
	USHORT VersionNumber;
} HIDD_ATTRIBUTES_X;

typedef struct {
	USHORT Usage;
	USHORT UsagePage;
	USHORT InputReportByteLength;
	USHORT OutputReportByteLength;
	USHORT FeatureReportByteLength;
	USHORT Reserved[17];
	USHORT NumberLinkCollectionNodes;
	USHORT NumberInputButtonCaps;
	USHORT NumberInputValueCaps;
	USHORT NumberInputDataIndices;
	USHORT NumberOutputButtonCaps;
	USHORT NumberOutputValueCaps;
	USHORT NumberOutputDataIndices;
	USHORT NumberFeatureButtonCaps;
	USHORT NumberFeatureValueCaps;
	USHORT NumberFeatureDataIndices;
} HIDP_CAPS_X;
#pragma pack(pop)

static HMODULE real;
static FnReport pSetFeature, pGetFeature;
static FnAttrs pGetAttributes;
static FnCaps pGetCaps;
static CRITICAL_SECTION cs;
static int csInit;

static void logf_(const char *fmt, ...)
{
	char buf[4096];
	va_list ap;
	va_start(ap, fmt);
	vsnprintf(buf, sizeof(buf), fmt, ap);
	va_end(ap);
	OutputDebugStringA("[hid-proxy] ");
	OutputDebugStringA(buf);
	OutputDebugStringA("\n");
	if (!csInit) {
		InitializeCriticalSection(&cs);
		csInit = 1;
	}
	EnterCriticalSection(&cs);
	FILE *f = fopen("proxy.log", "a");
	if (f) {
		SYSTEMTIME st;
		GetLocalTime(&st);
		fprintf(f, "%02u:%02u:%02u.%03u [hid] %s\n", st.wHour, st.wMinute, st.wSecond, st.wMilliseconds, buf);
		fclose(f);
	}
	LeaveCriticalSection(&cs);
}

static void hex(char *dst, size_t n, const unsigned char *b, ULONG len)
{
	size_t o = 0;
	for (ULONG i = 0; i < len && o + 3 < n; i++)
		o += (size_t)snprintf(dst + o, n - o, "%02X ", b[i]);
	while (o > 0 && dst[o - 1] == ' ')
		dst[--o] = 0;
}

static int init(void)
{
	if (real)
		return 1;
	real = LoadLibraryA("hid_real.dll");
	if (!real) {
		logf_("FATAL: cannot load hid_real.dll (err=%lu)", GetLastError());
		return 0;
	}
	pSetFeature = (FnReport)(void (*)(void))GetProcAddress(real, "HidD_SetFeature");
	pGetFeature = (FnReport)(void (*)(void))GetProcAddress(real, "HidD_GetFeature");
	pGetAttributes = (FnAttrs)(void (*)(void))GetProcAddress(real, "HidD_GetAttributes");
	pGetCaps = (FnCaps)(void (*)(void))GetProcAddress(real, "HidP_GetCaps");
	logf_("loaded hid_real.dll (%p): set=%p get=%p attrs=%p caps=%p", (void *)real, (void *)pSetFeature,
	      (void *)pGetFeature, (void *)pGetAttributes, (void *)pGetCaps);
	return pSetFeature && pGetFeature && pGetAttributes && pGetCaps;
}

__declspec(dllexport) BOOLEAN WINAPI HidD_SetFeature(HANDLE h, PVOID buf, ULONG len)
{
	if (!init())
		return FALSE;
	char hx[1024] = {0};
	hex(hx, sizeof(hx), (const unsigned char *)buf, len);
	BOOLEAN r = pSetFeature(h, buf, len);
	DWORD e = r ? 0 : GetLastError();
	logf_("HidD_SetFeature(h=%p len=%lu) %s -> %d err=%lu", (void *)h, (unsigned long)len, hx, (int)r, (unsigned long)e);
	return r;
}

__declspec(dllexport) BOOLEAN WINAPI HidD_GetFeature(HANDLE h, PVOID buf, ULONG len)
{
	if (!init())
		return FALSE;
	unsigned char id = len ? ((unsigned char *)buf)[0] : 0;
	BOOLEAN r = pGetFeature(h, buf, len);
	DWORD e = r ? 0 : GetLastError();
	char hx[1024] = {0};
	hex(hx, sizeof(hx), (const unsigned char *)buf, len);
	logf_("HidD_GetFeature(h=%p len=%lu id=%u) %s -> %d err=%lu", (void *)h, (unsigned long)len, (unsigned)id, hx, (int)r,
	      (unsigned long)e);
	return r;
}

__declspec(dllexport) BOOLEAN WINAPI HidD_GetAttributes(HANDLE h, PVOID attr)
{
	if (!init())
		return FALSE;
	BOOLEAN r = pGetAttributes(h, attr);
	DWORD e = r ? 0 : GetLastError();
	HIDD_ATTRIBUTES_X *a = (HIDD_ATTRIBUTES_X *)attr;
	if (r)
		logf_("HidD_GetAttributes(h=%p) -> %04X:%04X ver=%04X", (void *)h, a->VendorID, a->ProductID, a->VersionNumber);
	else
		logf_("HidD_GetAttributes(h=%p) -> fail err=%lu", (void *)h, (unsigned long)e);
	return r;
}

__declspec(dllexport) LONG WINAPI HidP_GetCaps(PVOID prep, PVOID caps)
{
	if (!init())
		return 0xC0000001;
	LONG st = pGetCaps(prep, caps);
	HIDP_CAPS_X *c = (HIDP_CAPS_X *)caps;
	if (st == 0x00110000)
		logf_("HidP_GetCaps -> usage=%04X/%04X in=%u out=%u feat=%u", c->UsagePage, c->Usage, c->InputReportByteLength,
		      c->OutputReportByteLength, c->FeatureReportByteLength);
	else
		logf_("HidP_GetCaps -> NTSTATUS 0x%08lX", (unsigned long)st);
	return st;
}

BOOL WINAPI DllMain(HINSTANCE h, DWORD reason, LPVOID r)
{
	(void)h;
	(void)r;
	if (reason == DLL_PROCESS_ATTACH)
		init();
	return TRUE;
}
