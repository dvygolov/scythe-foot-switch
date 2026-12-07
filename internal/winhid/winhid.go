//go:build windows

// Package winhid is a minimal, dependency-free (no cgo) Windows HID client.
//
// It covers what is needed to talk to HID devices from user space on
// Windows 10/11: enumeration of HID collections, capabilities, raw report
// descriptor, string descriptors, overlapped input-report reads with a
// timeout, output/feature reports.
package winhid

import (
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unsafe"

	"github.com/scythe-foot-switch/scythe-foot-switch/internal/winutil"

	"golang.org/x/sys/windows"
)

// Device describes one HID top-level collection (one interface or one
// collection on a composite interface) as enumerated by the HID class driver.
type Device struct {
	// Path is the device interface path, e.g.
	// \\?\hid#vid_0426&pid_3011&mi_01#7&10f67111&0&0000#{...}
	Path string
	// InterfaceNumber is the USB interface number taken from the path
	// (field &mi_NN), or -1 when the path has no such field.
	InterfaceNumber int

	VendorID  uint16
	ProductID uint16
	Version   uint16 // BCD device version

	UsagePage uint16
	Usage     uint16

	InputReportLength   int // bytes, including the report ID byte
	OutputReportLength  int
	FeatureReportLength int

	InstanceID string // PnP device instance ID, e.g. HID\VID_0426&PID_3011&MI_01\7&...

	Manufacturer string
	Product      string
	SerialNumber string
}

// KeyboardOrMouse reports whether the collection is a system keyboard or
// mouse collection. Windows denies read/write access to those collections.
func (d *Device) KeyboardOrMouse() bool {
	return d.UsagePage == 0x01 && (d.Usage == 0x06 || d.Usage == 0x02)
}

func (d *Device) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s  VID:PID=%04x:%04x  usage=%04x/%04x  in=%d out=%d feat=%d  mi=%d",
		d.Path, d.VendorID, d.ProductID, d.UsagePage, d.Usage,
		d.InputReportLength, d.OutputReportLength, d.FeatureReportLength, d.InterfaceNumber)
	if d.Product != "" || d.Manufacturer != "" {
		fmt.Fprintf(&b, "  \"%s\" / \"%s\"", d.Manufacturer, d.Product)
	}
	return b.String()
}

// ---------------------------------------------------------------------------
// DLL bindings
// ---------------------------------------------------------------------------

var (
	modHid = windows.NewLazySystemDLL("hid.dll")

	procHidD_GetHidGuid            = modHid.NewProc("HidD_GetHidGuid")
	procHidD_GetAttributes         = modHid.NewProc("HidD_GetAttributes")
	procHidD_GetPreparsedData      = modHid.NewProc("HidD_GetPreparsedData")
	procHidD_FreePreparsedData     = modHid.NewProc("HidD_FreePreparsedData")
	procHidP_GetCaps               = modHid.NewProc("HidP_GetCaps")
	procHidP_GetValueCaps          = modHid.NewProc("HidP_GetValueCaps")
	procHidP_GetButtonCaps         = modHid.NewProc("HidP_GetButtonCaps")
	procHidD_GetProductString      = modHid.NewProc("HidD_GetProductString")
	procHidD_GetManufacturerString = modHid.NewProc("HidD_GetManufacturerString")
	procHidD_GetSerialNumberString = modHid.NewProc("HidD_GetSerialNumberString")
	procHidD_GetIndexedString      = modHid.NewProc("HidD_GetIndexedString")
	procHidD_SetOutputReport       = modHid.NewProc("HidD_SetOutputReport")
	procHidD_GetInputReport        = modHid.NewProc("HidD_GetInputReport")
	procHidD_SetFeature            = modHid.NewProc("HidD_SetFeature")
	procHidD_GetFeature            = modHid.NewProc("HidD_GetFeature")
)

// HID class IOCTLs (hidclass.h). HID_CTL_CODE uses METHOD_OUT_DIRECT with
// FILE_ANY_ACCESS, so they work on handles opened for query only.
const (
	fileDeviceKeyboard = 0x0b
	methodBuffered     = 0
	methodInDirect     = 1
	methodOutDirect    = 2
	fileAnyAccess      = 0

	IOCTL_HID_GET_REPORT_DESCRIPTOR      = fileDeviceKeyboard<<16 | 1<<2 | methodOutDirect   // HID_CTL_CODE(1)
	IOCTL_HID_GET_COLLECTION_DESCRIPTOR  = fileDeviceKeyboard<<16 | 100<<2 | methodOutDirect // HID_CTL_CODE(100)
	IOCTL_HID_GET_COLLECTION_INFORMATION = fileDeviceKeyboard<<16 | 106<<2 | methodBuffered  // HID_BUFFER_CTL_CODE(106)
)

type hiddAttributes struct {
	Size          uint32
	VendorID      uint16
	ProductID     uint16
	VersionNumber uint16
	_             [2]byte
}

type hidpCaps struct {
	Usage                     uint16
	UsagePage                 uint16
	InputReportByteLength     uint16
	OutputReportByteLength    uint16
	FeatureReportByteLength   uint16
	Reserved                  [17]uint16
	NumberLinkCollectionNodes uint16
	NumberInputButtonCaps     uint16
	NumberInputValueCaps      uint16
	NumberInputDataIndices    uint16
	NumberOutputButtonCaps    uint16
	NumberOutputValueCaps     uint16
	NumberOutputDataIndices   uint16
	NumberFeatureButtonCaps   uint16
	NumberFeatureValueCaps    uint16
	NumberFeatureDataIndices  uint16
}

// hidpValueCaps mirrors HIDP_VALUE_CAPS (72 bytes on x64).
type hidpValueCaps struct {
	UsagePage         uint16
	ReportID          uint8
	IsAlias           uint8
	BitField          uint16
	LinkCollection    uint16
	LinkUsage         uint16
	LinkUsagePage     uint16
	IsRange           uint8
	IsStringRange     uint8
	IsDesignatorRange uint8
	IsAbsolute        uint8
	HasNull           uint8
	Reserved          uint8
	BitSize           uint16
	ReportCount       uint16
	Reserved2         [5]uint16
	UnitsExp          uint32
	Units             uint32
	LogicalMin        int32
	LogicalMax        int32
	PhysicalMin       int32
	PhysicalMax       int32
	UsageMin          uint16
	UsageMax          uint16
	StringMin         uint16
	StringMax         uint16
	DesignatorMin     uint16
	DesignatorMax     uint16
	DataIndexMin      uint16
	DataIndexMax      uint16
}

// hidpButtonCaps mirrors HIDP_BUTTON_CAPS (72 bytes on x64).
type hidpButtonCaps struct {
	UsagePage         uint16
	ReportID          uint8
	IsAlias           uint8
	BitField          uint16
	LinkCollection    uint16
	LinkUsage         uint16
	LinkUsagePage     uint16
	IsRange           uint8
	IsStringRange     uint8
	IsDesignatorRange uint8
	IsAbsolute        uint8
	_                 [10]uint32
	UsageMin          uint16
	UsageMax          uint16
	StringMin         uint16
	StringMax         uint16
	DesignatorMin     uint16
	DesignatorMax     uint16
	DataIndexMin      uint16
	DataIndexMax      uint16
}

// ReportType selects Input/Output/Feature for caps queries.
type ReportType int

const (
	Input ReportType = iota
	Output
	Feature
)

// ValueCaps describes every value (non-button) field of the given report type.
type ValueCaps struct {
	ReportID      byte
	UsagePage     uint16
	UsageMin      uint16
	UsageMax      uint16
	BitSize       uint16
	ReportCount   uint16
	LogicalMin    int32
	LogicalMax    int32
	LinkUsagePage uint16
	LinkUsage     uint16
	IsAbsolute    bool
}

// ButtonCaps describes every button field of the given report type.
type ButtonCaps struct {
	ReportID    byte
	UsagePage   uint16
	UsageMin    uint16
	UsageMax    uint16
	BitSize     uint16
	ReportCount uint16
}

type capsCounts struct {
	Buttons, Values uint16
}

func (hd *Handle) capsCounts(rt ReportType) capsCounts {
	var prep uintptr
	r, _, _ := procHidD_GetPreparsedData.Call(uintptr(hd.h), uintptr(unsafe.Pointer(&prep)))
	if r == 0 || prep == 0 {
		return capsCounts{}
	}
	defer procHidD_FreePreparsedData.Call(prep)
	var caps hidpCaps
	if nt, _, _ := procHidP_GetCaps.Call(prep, uintptr(unsafe.Pointer(&caps))); nt != 0x00110000 {
		return capsCounts{}
	}
	switch rt {
	case Input:
		return capsCounts{caps.NumberInputButtonCaps, caps.NumberInputValueCaps}
	case Output:
		return capsCounts{caps.NumberOutputButtonCaps, caps.NumberOutputValueCaps}
	default:
		return capsCounts{caps.NumberFeatureButtonCaps, caps.NumberFeatureValueCaps}
	}
}

// ValueCaps returns the value caps of the given report type.
func (hd *Handle) ValueCaps(rt ReportType) []ValueCaps {
	n := hd.capsCounts(rt).Values
	if n == 0 {
		return nil
	}
	var prep uintptr
	r, _, _ := procHidD_GetPreparsedData.Call(uintptr(hd.h), uintptr(unsafe.Pointer(&prep)))
	if r == 0 || prep == 0 {
		return nil
	}
	defer procHidD_FreePreparsedData.Call(prep)
	raw := make([]hidpValueCaps, n)
	cnt := uint32(n)
	if nt, _, _ := procHidP_GetValueCaps.Call(uintptr(rt), uintptr(unsafe.Pointer(&raw[0])), uintptr(unsafe.Pointer(&cnt)), prep); nt != 0x00110000 {
		return nil
	}
	if winutil.DebugEnabled() {
		for i := range raw[:cnt] {
			dbg("valuecaps[%d] raw: %s", i, HexSpaced((*[72]byte)(unsafe.Pointer(&raw[i]))[:]))
		}
	}
	out := make([]ValueCaps, 0, cnt)
	for _, c := range raw[:cnt] {
		out = append(out, ValueCaps{
			ReportID: c.ReportID, UsagePage: c.UsagePage, UsageMin: c.UsageMin, UsageMax: c.UsageMax,
			BitSize: c.BitSize, ReportCount: c.ReportCount, LogicalMin: c.LogicalMin, LogicalMax: c.LogicalMax,
			LinkUsagePage: c.LinkUsagePage, LinkUsage: c.LinkUsage, IsAbsolute: c.IsAbsolute != 0,
		})
	}
	return out
}

// ButtonCaps returns the button caps of the given report type.
func (hd *Handle) ButtonCaps(rt ReportType) []ButtonCaps {
	n := hd.capsCounts(rt).Buttons
	if n == 0 {
		return nil
	}
	var prep uintptr
	r, _, _ := procHidD_GetPreparsedData.Call(uintptr(hd.h), uintptr(unsafe.Pointer(&prep)))
	if r == 0 || prep == 0 {
		return nil
	}
	defer procHidD_FreePreparsedData.Call(prep)
	raw := make([]hidpButtonCaps, n)
	cnt := uint32(n)
	if nt, _, _ := procHidP_GetButtonCaps.Call(uintptr(rt), uintptr(unsafe.Pointer(&raw[0])), uintptr(unsafe.Pointer(&cnt)), prep); nt != 0x00110000 {
		return nil
	}
	if winutil.DebugEnabled() {
		for i := range raw[:cnt] {
			dbg("buttoncaps[%d] raw: %s", i, HexSpaced((*[72]byte)(unsafe.Pointer(&raw[i]))[:]))
		}
	}
	out := make([]ButtonCaps, 0, cnt)
	for _, c := range raw[:cnt] {
		out = append(out, ButtonCaps{
			ReportID: c.ReportID, UsagePage: c.UsagePage, UsageMin: c.UsageMin, UsageMax: c.UsageMax,
		})
		if c.IsRange != 0 {
			out[len(out)-1].ReportCount = c.UsageMax - c.UsageMin + 1
		} else {
			out[len(out)-1].ReportCount = 1
		}
		out[len(out)-1].BitSize = 1
	}
	return out
}

type hidCollectionInformation struct {
	DescriptorSize uint32
	Polled         BOOLEAN
	Reserved       [1]byte
	VendorID       uint16
	ProductID      uint16
	VersionNumber  uint16
}

// BOOLEAN is the Windows UCHAR-typed BOOLEAN.
type BOOLEAN byte

// ---------------------------------------------------------------------------
// Enumeration
// ---------------------------------------------------------------------------

func hidGuid() (g windows.GUID) {
	procHidD_GetHidGuid.Call(uintptr(unsafe.Pointer(&g)))
	return g
}

func dbg(format string, a ...any) { winutil.Debugf(format, a...) }

func vidPidFromPath(path string) (uint16, uint16) {
	var vid, pid uint16
	l := strings.ToLower(path)
	if i := strings.Index(l, "&vid_"); i >= 0 && len(l) >= i+9 {
		fmt.Sscanf(l[i+5:i+9], "%04x", &vid)
	}
	if i := strings.Index(l, "&pid_"); i >= 0 && len(l) >= i+9 {
		fmt.Sscanf(l[i+5:i+9], "%04x", &pid)
	}
	return vid, pid
}

func interfaceNumberFromPath(path string) int {
	const tag = "&mi_"
	i := strings.Index(strings.ToLower(path), tag)
	if i < 0 || len(path) < i+len(tag)+2 {
		return -1
	}
	var n int
	if _, err := fmt.Sscanf(path[i+len(tag):i+len(tag)+2], "%2x", &n); err != nil {
		return -1
	}
	return n
}

var (
	modCfgmgr                              = windows.NewLazySystemDLL("cfgmgr32.dll")
	procCM_Get_Device_Interface_ListW      = modCfgmgr.NewProc("CM_Get_Device_Interface_ListW")
	procCM_Get_Device_Interface_List_SizeW = modCfgmgr.NewProc("CM_Get_Device_Interface_List_SizeW")

	procCM_Locate_DevNodeW = modCfgmgr.NewProc("CM_Locate_DevNodeW")
	procCM_Get_Parent      = modCfgmgr.NewProc("CM_Get_Parent")
	procCM_Get_Device_IDW  = modCfgmgr.NewProc("CM_Get_Device_IDW")
)

// CM_GET_DEVICE_INTERFACE_LIST_PRESENT
const cmListPresent = 0x00000001

// instanceIDFromPath derives the PnP device instance ID from a device
// interface path:
//
//	\\?\HID#VID_0426&PID_3011&MI_01#7&10f67111&0&0000#{...}  ->  HID\VID_0426&PID_3011&MI_01\7&10f67111&0&0000
//
// InstanceIDFromPath derives the PnP device instance ID from a device
// interface path (see instanceIDFromPath).
func InstanceIDFromPath(path string) string { return instanceIDFromPath(path) }

func instanceIDFromPath(path string) string {
	p := strings.TrimPrefix(path, `\\?\`)
	if i := strings.Index(p, "#{"); i >= 0 {
		p = p[:i]
	}
	return strings.ReplaceAll(p, "#", `\`)
}

// devprop store types (DEVPROP_TYPE_*)
const devpropString uint32 = 0x0000000C

// Enumerate returns all present HID top-level collections. If vid/pid are
// non-zero the result is filtered by them.
//
// Enumeration uses CfgMgr32 (CM_Get_Device_Interface_List): on Windows 11
// 24H2 SetupDiEnumDeviceInterfaces returns no HID interfaces at all.
func Enumerate(vid, pid uint16) ([]*Device, error) {
	guid := hidGuid()
	var n uint32
	cr, _, _ := procCM_Get_Device_Interface_List_SizeW.Call(
		uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&guid)), 0, cmListPresent)
	if cr != 0 {
		return nil, fmt.Errorf("CM_Get_Device_Interface_List_SizeW: CONFIGRET %d", cr)
	}
	if n < 2 {
		return nil, nil
	}
	buf := make([]uint16, n)
	cr, _, _ = procCM_Get_Device_Interface_ListW.Call(
		uintptr(unsafe.Pointer(&guid)), 0,
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), cmListPresent)
	if cr != 0 {
		return nil, fmt.Errorf("CM_Get_Device_Interface_ListW: CONFIGRET %d", cr)
	}

	var out []*Device
	for i := 0; i < len(buf); {
		j := i
		for j < len(buf) && buf[j] != 0 {
			j++
		}
		if j == i {
			break // terminating empty entry
		}
		path := windows.UTF16ToString(buf[i:j])
		i = j + 1

		d := &Device{Path: path, InterfaceNumber: interfaceNumberFromPath(path)}
		vidFromPath, pidFromPath := vidPidFromPath(path)
		d.VendorID, d.ProductID = vidFromPath, pidFromPath
		if e := fillStatic(d); e != nil {
			dbg("fillStatic(%s): %v", path, e)
			continue
		}
		d.InstanceID = instanceIDFromPath(path)
		if (vid != 0 && d.VendorID != vid) || (pid != 0 && d.ProductID != pid) {
			continue
		}
		dbg("found %s", d.String())
		out = append(out, d)
	}
	return out, nil
}

func open(path string, wantRW bool) (windows.Handle, bool, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, false, err
	}
	share := uint32(windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE)
	if wantRW {
		h, err := windows.CreateFile(p, windows.GENERIC_READ|windows.GENERIC_WRITE, share, nil,
			windows.OPEN_EXISTING, windows.FILE_FLAG_OVERLAPPED, 0)
		if err == nil {
			return h, true, nil
		}
		if !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return 0, false, err
		}
	}
	h, err := windows.CreateFile(p, 0, share, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		return 0, false, err
	}
	return h, false, nil
}

func hidString(h windows.Handle, proc *windows.LazyProc) string {
	buf := make([]byte, 512)
	r, _, _ := proc.Call(uintptr(h), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if r == 0 {
		return ""
	}
	u := (*[256]uint16)(unsafe.Pointer(&buf[0]))
	n := 0
	for n < len(u) && u[n] != 0 {
		n++
	}
	return windows.UTF16ToString(u[:n])
}

func fillStatic(d *Device) error {
	h, _, err := open(d.Path, true)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)

	var attr hiddAttributes
	attr.Size = uint32(unsafe.Sizeof(attr))
	r, _, _ := procHidD_GetAttributes.Call(uintptr(h), uintptr(unsafe.Pointer(&attr)))
	if r == 0 {
		return errors.New("HidD_GetAttributes failed")
	}
	d.VendorID, d.ProductID, d.Version = attr.VendorID, attr.ProductID, attr.VersionNumber

	var prep uintptr
	r, _, _ = procHidD_GetPreparsedData.Call(uintptr(h), uintptr(unsafe.Pointer(&prep)))
	if r == 0 || prep == 0 {
		return errors.New("HidD_GetPreparsedData failed")
	}
	defer procHidD_FreePreparsedData.Call(prep)

	var caps hidpCaps
	nt, _, _ := procHidP_GetCaps.Call(prep, uintptr(unsafe.Pointer(&caps)))
	if nt != 0x00110000 { // HIDP_STATUS_SUCCESS
		return fmt.Errorf("HidP_GetCaps: NTSTATUS 0x%08x", uint32(nt))
	}
	d.UsagePage, d.Usage = caps.UsagePage, caps.Usage
	d.InputReportLength = int(caps.InputReportByteLength)
	d.OutputReportLength = int(caps.OutputReportByteLength)
	d.FeatureReportLength = int(caps.FeatureReportByteLength)

	d.Manufacturer = hidString(h, procHidD_GetManufacturerString)
	d.Product = hidString(h, procHidD_GetProductString)
	d.SerialNumber = hidString(h, procHidD_GetSerialNumberString)
	return nil
}

// ---------------------------------------------------------------------------
// Open handle
// ---------------------------------------------------------------------------

// Handle is an open HID collection.
type Handle struct {
	h        windows.Handle
	rw       bool
	Dev      *Device
	ev       windows.Handle
	interval time.Duration
}

// Open opens the device. rw reports whether read/write access was granted
// (false for keyboard/mouse collections, which Windows protects).
func Open(d *Device) (*Handle, error) {
	h, rw, err := open(d.Path, true)
	if err != nil {
		return nil, err
	}
	ev, err := windows.CreateEvent(nil, 0, 0, nil)
	if err != nil {
		windows.CloseHandle(h)
		return nil, err
	}
	return &Handle{h: h, rw: rw, Dev: d, ev: ev}, nil
}

func (hd *Handle) Close() error {
	windows.CloseHandle(hd.ev)
	return windows.CloseHandle(hd.h)
}

// RW reports whether the handle has read/write access.
func (hd *Handle) RW() bool { return hd.rw }

// String returns a USB string descriptor by index (1..n) or "" when absent.
func (hd *Handle) String(index int) string {
	buf := make([]byte, 512)
	r, _, _ := procHidD_GetIndexedString.Call(uintptr(hd.h), uintptr(index),
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if r == 0 {
		return ""
	}
	u := (*[256]uint16)(unsafe.Pointer(&buf[0]))
	n := 0
	for n < len(u) && u[n] != 0 {
		n++
	}
	return windows.UTF16ToString(u[:n])
}

// ReportDescriptor returns the raw HID report descriptor of the collection.
func (hd *Handle) ReportDescriptor() ([]byte, error) {
	for _, code := range []uint32{IOCTL_HID_GET_REPORT_DESCRIPTOR, IOCTL_HID_GET_COLLECTION_DESCRIPTOR} {
		buf := make([]byte, 4096)
		var n uint32
		err := windows.DeviceIoControl(hd.h, code, nil, 0, &buf[0], uint32(len(buf)), &n, nil)
		if err == nil && n > 0 {
			return buf[:n], nil
		}
		dbg("DeviceIoControl %#x: err=%v n=%d", code, err, n)
	}
	return nil, errors.New("report descriptor not available")
}

// CollectionInformation returns the descriptor size reported by the HID stack.
func (hd *Handle) CollectionInformation() (map[string]uint32, error) {
	buf := make([]byte, 64)
	var n uint32
	err := windows.DeviceIoControl(hd.h, IOCTL_HID_GET_COLLECTION_INFORMATION, nil, 0, &buf[0], uint32(len(buf)), &n, nil)
	if err != nil {
		return nil, err
	}
	ci := (*hidCollectionInformation)(unsafe.Pointer(&buf[0]))
	return map[string]uint32{
		"DescriptorSize": ci.DescriptorSize,
		"Polled":         uint32(ci.Polled),
		"VendorID":       uint32(ci.VendorID),
		"ProductID":      uint32(ci.ProductID),
		"Version":        uint32(ci.VersionNumber),
	}, nil
}

// ---------------------------------------------------------------------------
// Reports
// ---------------------------------------------------------------------------

// ErrTimeout is returned when no input report arrived within the deadline.
var ErrTimeout = errors.New("hid: read timeout")

// Read reads one input report (including the report ID byte) and returns the
// bytes actually received. It waits at most timeout for a report.
func (hd *Handle) Read(timeout time.Duration) ([]byte, error) {
	if !hd.rw {
		return nil, errors.New("hid: handle is query-only (protected collection)")
	}
	buf := make([]byte, max(hd.Dev.InputReportLength, 64))
	var ov windows.Overlapped
	ov.HEvent = hd.ev
	var n uint32
	err := windows.ReadFile(hd.h, buf, &n, &ov)
	if errors.Is(err, windows.ERROR_IO_PENDING) {
		w, werr := windows.WaitForSingleObject(hd.ev, uint32(timeout.Milliseconds()))
		if werr != nil {
			return nil, werr
		}
		if uint32(w) == uint32(windows.WAIT_TIMEOUT) {
			windows.CancelIoEx(hd.h, &ov)
			windows.GetOverlappedResult(hd.h, &ov, &n, true)
			return nil, ErrTimeout
		}
		err = windows.GetOverlappedResult(hd.h, &ov, &n, true)
	}
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, errors.New("hid: empty read")
	}
	return buf[:n], nil
}

// Write sends an output report. b must start with the report ID byte (0 when
// the device uses no report IDs) and should be Dev.OutputReportLength long;
// it is zero-padded to that length when shorter.
func (hd *Handle) Write(b []byte) error {
	if !hd.rw {
		return errors.New("hid: handle is query-only (protected collection)")
	}
	if hd.Dev.OutputReportLength > 0 && len(b) < hd.Dev.OutputReportLength {
		b = append(append([]byte(nil), b...), make([]byte, hd.Dev.OutputReportLength-len(b))...)
	}
	var n uint32
	return windows.WriteFile(hd.h, b, &n, nil)
}

// SetOutputReport sends an output report via HidD_SetOutputReport (the HID
// class driver waits for the device to accept it, with its own timeout).
func (hd *Handle) SetOutputReport(b []byte) error {
	if hd.Dev.OutputReportLength > 0 && len(b) < hd.Dev.OutputReportLength {
		b = append(append([]byte(nil), b...), make([]byte, hd.Dev.OutputReportLength-len(b))...)
	}
	r, _, err := procHidD_SetOutputReport.Call(uintptr(hd.h), uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	if r == 0 {
		return fmt.Errorf("HidD_SetOutputReport: %w", err)
	}
	return nil
}

// GetInputReport reads one input report synchronously (HidD_GetInputReport);
// b[0] must be the report ID.
func (hd *Handle) GetInputReport(reportID byte) ([]byte, error) {
	buf := make([]byte, max(hd.Dev.InputReportLength, 1))
	buf[0] = reportID
	r, _, err := procHidD_GetInputReport.Call(uintptr(hd.h), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if r == 0 {
		return nil, fmt.Errorf("HidD_GetInputReport: %w", err)
	}
	return buf, nil
}

// SetFeature sends a feature report; b[0] is the report ID.
func (hd *Handle) SetFeature(b []byte) error {
	if hd.Dev.FeatureReportLength > 0 && len(b) < hd.Dev.FeatureReportLength {
		b = append(append([]byte(nil), b...), make([]byte, hd.Dev.FeatureReportLength-len(b))...)
	}
	r, _, err := procHidD_SetFeature.Call(uintptr(hd.h), uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	if r == 0 {
		return fmt.Errorf("HidD_SetFeature: %w", err)
	}
	return nil
}

// GetFeature reads a feature report; b[0] is the report ID.
func (hd *Handle) GetFeature(reportID byte) ([]byte, error) {
	buf := make([]byte, max(hd.Dev.FeatureReportLength, 1))
	buf[0] = reportID
	r, _, err := procHidD_GetFeature.Call(uintptr(hd.h), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if r == 0 {
		return nil, fmt.Errorf("HidD_GetFeature: %w", err)
	}
	return buf, nil
}

func deviceID(dn uint32) (string, error) {
	buf := make([]uint16, 400)
	cr, _, _ := procCM_Get_Device_IDW.Call(uintptr(dn), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0)
	if cr != 0 {
		return "", fmt.Errorf("CM_Get_Device_IDW: CONFIGRET %d", cr)
	}
	n := 0
	for n < len(buf) && buf[n] != 0 {
		n++
	}
	return windows.UTF16ToString(buf[:n]), nil
}

// RestartDevice makes the USB device that owns the given HID collection
// re-enumerate, so the firmware reads its configuration again (the equivalent
// of unplugging and re-plugging the pedal). It uses CM_Reenumerate_DevNode,
// which is the only method that works on Windows 11 24H2 for this device
// (pnputil /restart-device and DIF_PROPERTYCHANGE both refuse with
// "device is pending system reboot" / ERROR_NOT_DISABLEABLE) and requires
// administrator rights.
func RestartDevice(instanceID string) (string, error) {
	id, err := usbParentOf(instanceID)
	if err != nil {
		return "", err
	}
	if err := ReenumerateDevNode(id); err != nil {
		return id, err
	}
	// Wait for the device to come back.
	for i := 0; i < 40; i++ {
		time.Sleep(250 * time.Millisecond)
		if DevicePresent(id) {
			time.Sleep(500 * time.Millisecond) // let the HID stack settle
			return id, nil
		}
	}
	return id, fmt.Errorf("device %s did not come back after re-enumeration", id)
}

// usbParentOf walks up from a HID collection instance ID to the USB device
// node (USB\VID_xxxx&PID_yyyy\serial) that can be restarted as a whole.
func usbParentOf(instanceID string) (string, error) {
	p, err := windows.UTF16PtrFromString(instanceID)
	if err != nil {
		return "", err
	}
	var dn uint32
	if cr, _, _ := procCM_Locate_DevNodeW.Call(uintptr(unsafe.Pointer(&dn)), uintptr(unsafe.Pointer(p)), 0); cr != 0 {
		return "", fmt.Errorf("CM_Locate_DevNodeW(%s): CONFIGRET %d", instanceID, cr)
	}
	name := instanceID
	for i := 0; i < 8; i++ {
		var parent uint32
		if cr, _, _ := procCM_Get_Parent.Call(uintptr(unsafe.Pointer(&parent)), uintptr(dn), 0); cr != 0 {
			break
		}
		dn = parent
		id, err := deviceID(dn)
		if err != nil {
			break
		}
		name = id
		l := strings.ToLower(id)
		dbg("usbParentOf: level %d = %s", i, id)
		if strings.HasPrefix(l, `usb\vid_`) && !strings.Contains(l, "&mi_") {
			break
		}
	}
	return name, nil
}

// HexSpaced formats bytes as upper-case hex separated by spaces.
func HexSpaced(b []byte) string {
	s := hex.EncodeToString(b)
	var sb strings.Builder
	for i := 0; i < len(s); i += 2 {
		if i > 0 {
			sb.WriteByte(' ')
		}
		sb.WriteString(s[i : i+2])
	}
	return strings.ToUpper(sb.String())
}

var procCM_Get_DevNode_Status = modCfgmgr.NewProc("CM_Get_DevNode_Status")
