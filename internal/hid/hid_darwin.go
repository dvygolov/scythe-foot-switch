//go:build darwin && cgo

package hid

/*
#cgo LDFLAGS: -framework IOKit -framework CoreFoundation
#include <stdlib.h>
#include <string.h>
#include <IOKit/hid/IOHIDManager.h>
#include <IOKit/hid/IOHIDKeys.h>
#include <CoreFoundation/CoreFoundation.h>

static long long cf_int(CFTypeRef v) {
	if (!v || CFGetTypeID(v) != CFNumberGetTypeID()) return -1;
	long long n = -1;
	CFNumberGetValue((CFNumberRef)v, kCFNumberLongLongType, &n);
	return n;
}

// find_device returns a retained IOHIDDevice whose usage page is usagePage
// and whose vendor/product match, or NULL.
static void *find_device_raw(int vid, int pid, int usagePage) {
	IOHIDManagerRef mgr = IOHIDManagerCreate(kCFAllocatorDefault, kIOHIDOptionsTypeNone);
	if (!mgr) return NULL;
	CFMutableDictionaryRef match = CFDictionaryCreateMutable(kCFAllocatorDefault, 0,
		&kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
	CFNumberRef v = CFNumberCreate(kCFAllocatorDefault, kCFNumberIntType, &vid);
	CFNumberRef p = CFNumberCreate(kCFAllocatorDefault, kCFNumberIntType, &pid);
	CFDictionarySetValue(match, CFSTR(kIOHIDVendorIDKey), v);
	CFDictionarySetValue(match, CFSTR(kIOHIDProductIDKey), p);
	IOHIDManagerSetDeviceMatching(mgr, match);
	IOHIDManagerOpen(mgr, kIOHIDOptionsTypeNone);
	CFSetRef devices = IOHIDManagerCopyDevices(mgr);
	IOHIDDeviceRef found = NULL;
	if (devices) {
		CFIndex n = CFSetGetCount(devices);
		const void **values = calloc((size_t)n, sizeof(void *));
		CFSetGetValues(devices, values);
		for (CFIndex i = 0; i < n; i++) {
			IOHIDDeviceRef d = (IOHIDDeviceRef)values[i];
			long long up = cf_int(IOHIDDeviceGetProperty(d, CFSTR(kIOHIDPrimaryUsagePageKey)));
			long long fl = cf_int(IOHIDDeviceGetProperty(d, CFSTR(kIOHIDMaxFeatureReportSizeKey)));
			if ((usagePage <= 0 || up == usagePage) && fl > 0) {
				found = (IOHIDDeviceRef)CFRetain(d);
				break;
			}
		}
		free(values);
		CFRelease(devices);
	}
	CFRelease(match);
	CFRelease(v);
	CFRelease(p);
	IOHIDManagerClose(mgr, kIOHIDOptionsTypeNone);
	CFRelease(mgr);
	return (void *)found;
}

static int dev_open(void *p) {
	return IOHIDDeviceOpen((IOHIDDeviceRef)p, kIOHIDOptionsTypeNone) == kIOReturnSuccess;
}

static int dev_set(void *p, uint8_t id, const uint8_t *data, CFIndex len) {
	return IOHIDDeviceSetReport((IOHIDDeviceRef)p, kIOHIDReportTypeFeature, id, data, len) == kIOReturnSuccess;
}

static int dev_get(void *p, uint8_t id, uint8_t *data, CFIndex *len) {
	return IOHIDDeviceGetReport((IOHIDDeviceRef)p, kIOHIDReportTypeFeature, id, data, len) == kIOReturnSuccess;
}

static void dev_close(void *p) {
	IOHIDDeviceClose((IOHIDDeviceRef)p, kIOHIDOptionsTypeNone);
	CFRelease((IOHIDDeviceRef)p);
}
*/
import "C"

import (
	"fmt"
	"time"
	"unsafe"
)

type darwinTransport struct {
	dev  unsafe.Pointer // IOHIDDeviceRef
	info Device
}

// Open finds the HID collection with the given ids and usage page.
func Open(vid, pid, usagePage uint16, featureLen int) (Transport, error) {
	d := C.find_device_raw(C.int(vid), C.int(pid), C.int(usagePage))
	if d == nil {
		return nil, ErrNotFound
	}
	if C.dev_open(d) == 0 {
		C.dev_close(d)
		return nil, fmt.Errorf("IOHIDDeviceOpen failed (grant Input Monitoring permission?)")
	}
	return &darwinTransport{dev: d, info: Device{
		VendorID: vid, ProductID: pid, UsagePage: usagePage,
		FeatureReportLen: featureLen,
	}}, nil
}

func (t *darwinTransport) Device() Device { return t.info }

func (t *darwinTransport) SetFeature(reportID byte, payload []byte) error {
	buf := make([]byte, len(payload))
	copy(buf, payload)
	if C.dev_set(t.dev, C.uint8_t(reportID), (*C.uint8_t)(unsafe.Pointer(&buf[0])), C.CFIndex(len(buf))) == 0 {
		return fmt.Errorf("IOHIDDeviceSetReport failed")
	}
	return nil
}

func (t *darwinTransport) GetFeature(reportID byte, size int) ([]byte, error) {
	buf := make([]byte, size)
	n := C.CFIndex(size)
	if C.dev_get(t.dev, C.uint8_t(reportID), (*C.uint8_t)(unsafe.Pointer(&buf[0])), &n) == 0 {
		return nil, fmt.Errorf("IOHIDDeviceGetReport failed")
	}
	out := make([]byte, size)
	out[0] = reportID
	copy(out[1:], buf[:min(int(n), size-1)])
	return out, nil
}

func (t *darwinTransport) Close() error {
	C.dev_close(t.dev)
	t.dev = nil
	return nil
}

// FeatureDelay is the pause the firmware needs between configuration reports.
var FeatureDelay = 200 * time.Millisecond
