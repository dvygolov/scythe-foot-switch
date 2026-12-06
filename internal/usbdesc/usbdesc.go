//go:build windows

// Package usbdesc reads raw USB descriptors of an attached device through
// the USB hub driver IOCTLs (the approach used by USBView / USB Device Tree
// Viewer). It complements winhid, which only sees what the HID class parser
// exposes (caps), by giving access to the complete HID report descriptor,
// string descriptors and the configuration descriptor.
package usbdesc

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"unsafe"

	"github.com/scythe-foot-switch/scythe-foot-switch/internal/winutil"
	"golang.org/x/sys/windows"
)

var (
	modCfgmgr                              = windows.NewLazySystemDLL("cfgmgr32.dll")
	procCM_Get_Device_Interface_ListW      = modCfgmgr.NewProc("CM_Get_Device_Interface_ListW")
	procCM_Get_Device_Interface_List_SizeW = modCfgmgr.NewProc("CM_Get_Device_Interface_List_SizeW")
)

// GUID_DEVINTERFACE_USB_HUB {f18a0e88-c30c-11d0-8815-00a0c906bed8}
var guidUsbHub = windows.GUID{
	Data1: 0xf18a0e88, Data2: 0xc30c, Data3: 0x11d0,
	Data4: [8]byte{0x88, 0x15, 0x00, 0xa0, 0xc9, 0x06, 0xbe, 0xd8},
}

const (
	ioctlGetNodeInformation             = 0x00220408
	ioctlGetNodeConnectionInformation   = 0x0022040C
	ioctlGetNodeConnectionInformationEx = 0x00220448
	ioctlGetNodeConnectionName          = 0x00220414
	ioctlGetDescriptorFromNode          = 0x00220410
)

// Device is what was read from one attached USB device.
type Device struct {
	HubPath       string
	ConnectionIdx uint32
	DeviceDesc    []byte // 18 bytes
	ConfigDesc    []byte // full configuration descriptor incl. interfaces/endpoints
	// Strings maps string descriptor index -> UTF-16 decoded text ("" when
	// the descriptor is absent).
	Strings map[int]string
	// ReportDescriptors maps HID interface number -> raw HID report
	// descriptor.
	ReportDescriptors map[int][]byte
	// Interfaces is the list of interface descriptors inside ConfigDesc.
	Interfaces []Interface
}

// Interface is a parsed USB interface descriptor.
type Interface struct {
	Number                    int
	AltSetting                int
	Class, SubClass, Protocol int
	StringIndex               int
	// HIDReportLength is the HID descriptor's wDescriptorLength for the
	// report descriptor, or 0 for non-HID interfaces.
	HIDReportLength int
}

func (d *Device) VendorID() uint16  { return binary.LittleEndian.Uint16(d.DeviceDesc[8:10]) }
func (d *Device) ProductID() uint16 { return binary.LittleEndian.Uint16(d.DeviceDesc[10:12]) }
func (d *Device) String(i int) string {
	if d.Strings == nil {
		return ""
	}
	return d.Strings[i]
}

// Summary returns a multi-line text dump of the device.
func (d *Device) Summary() string {
	var b strings.Builder
	fmt.Fprintf(&b, "USB device %04x:%04x bcdUSB=%04x class=%02x proto=%02x on %s port %d\n",
		d.VendorID(), d.ProductID(), binary.LittleEndian.Uint16(d.DeviceDesc[2:4]),
		d.DeviceDesc[4], d.DeviceDesc[6], d.HubPath, d.ConnectionIdx)
	fmt.Fprintf(&b, "  iManufacturer=%d %q  iProduct=%d %q  iSerial=%d %q\n",
		d.DeviceDesc[14], d.String(int(d.DeviceDesc[14])), d.DeviceDesc[15], d.String(int(d.DeviceDesc[15])),
		d.DeviceDesc[16], d.String(int(d.DeviceDesc[16])))
	for i, s := range d.Strings {
		fmt.Fprintf(&b, "  string[%d] %q\n", i, s)
	}
	for _, ifc := range d.Interfaces {
		fmt.Fprintf(&b, "  interface %d alt %d class %02x/%02x/%02x iString=%d %q", ifc.Number, ifc.AltSetting,
			ifc.Class, ifc.SubClass, ifc.Protocol, ifc.StringIndex, d.String(ifc.StringIndex))
		if ifc.HIDReportLength > 0 {
			fmt.Fprintf(&b, " HID report descriptor %d bytes (have %d)", ifc.HIDReportLength, len(d.ReportDescriptors[ifc.Number]))
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// ---------------------------------------------------------------------------
// Enumeration
// ---------------------------------------------------------------------------

func hubPaths() ([]string, error) {
	guid := guidUsbHub
	var n uint32
	cr, _, _ := procCM_Get_Device_Interface_List_SizeW.Call(
		uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&guid)), 0, 1)
	if cr != 0 {
		return nil, fmt.Errorf("CM_Get_Device_Interface_List_SizeW(hub): CONFIGRET %d", cr)
	}
	buf := make([]uint16, n)
	cr, _, _ = procCM_Get_Device_Interface_ListW.Call(
		uintptr(unsafe.Pointer(&guid)), 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 1)
	if cr != 0 {
		return nil, fmt.Errorf("CM_Get_Device_Interface_ListW(hub): CONFIGRET %d", cr)
	}
	var out []string
	for i := 0; i < len(buf); {
		j := i
		for j < len(buf) && buf[j] != 0 {
			j++
		}
		if j == i {
			break
		}
		out = append(out, windows.UTF16ToString(buf[i:j]))
		i = j + 1
	}
	return out, nil
}

// usbDeviceDescriptor mirrors the packed 18-byte USB_DEVICE_DESCRIPTOR.
type usbDeviceDescriptor struct {
	BLength            uint8
	BDescriptorType    uint8
	BcdUSB             uint16
	BDeviceClass       uint8
	BDeviceSubClass    uint8
	BDeviceProtocol    uint8
	BMaxPacketSize0    uint8
	IDVendor           uint16
	IDProduct          uint16
	BcdDevice          uint16
	IManufacturer      uint8
	IProduct           uint8
	ISerialNumber      uint8
	BNumConfigurations uint8
}

// usbNodeConnectionInformationEx mirrors the packed (1-byte aligned)
// USB_NODE_CONNECTION_INFORMATION_EX (35 bytes) — kept as a byte array to
// avoid Go struct alignment differences.
type usbNodeConnectionInformationEx [35]byte

func (ci *usbNodeConnectionInformationEx) connectionIndex() uint32 {
	return binary.LittleEndian.Uint32(ci[0:4])
}

func (ci *usbNodeConnectionInformationEx) deviceDescriptor() usbDeviceDescriptor {
	var d usbDeviceDescriptor
	d.BLength = ci[4]
	d.BDescriptorType = ci[5]
	d.BcdUSB = binary.LittleEndian.Uint16(ci[6:8])
	d.BDeviceClass = ci[8]
	d.BDeviceSubClass = ci[9]
	d.BDeviceProtocol = ci[10]
	d.BMaxPacketSize0 = ci[11]
	d.IDVendor = binary.LittleEndian.Uint16(ci[12:14])
	d.IDProduct = binary.LittleEndian.Uint16(ci[14:16])
	d.BcdDevice = binary.LittleEndian.Uint16(ci[16:18])
	d.IManufacturer = ci[18]
	d.IProduct = ci[19]
	d.ISerialNumber = ci[20]
	d.BNumConfigurations = ci[21]
	return d
}

func (ci *usbNodeConnectionInformationEx) connectionStatus() uint32 {
	return binary.LittleEndian.Uint32(ci[31:35])
}

func (d *usbDeviceDescriptor) bytes() []byte {
	var b [18]byte
	b[0], b[1] = d.BLength, d.BDescriptorType
	binary.LittleEndian.PutUint16(b[2:4], d.BcdUSB)
	b[4], b[5], b[6], b[7] = d.BDeviceClass, d.BDeviceSubClass, d.BDeviceProtocol, d.BMaxPacketSize0
	binary.LittleEndian.PutUint16(b[8:10], d.IDVendor)
	binary.LittleEndian.PutUint16(b[10:12], d.IDProduct)
	binary.LittleEndian.PutUint16(b[12:14], d.BcdDevice)
	b[14], b[15], b[16], b[17] = d.IManufacturer, d.IProduct, d.ISerialNumber, d.BNumConfigurations
	return b[:]
}

type usbSetupPacket struct {
	BmRequest uint8
	BRequest  uint8
	WValue    uint16
	WIndex    uint16
	WLength   uint16
}

// usbDescriptorRequest mirrors the packed USB_DESCRIPTOR_REQUEST header;
// the descriptor data follows immediately after the 12 header bytes.
type usbDescriptorRequest struct {
	ConnectionIndex uint32
	SetupPacket     usbSetupPacket
}

type hub struct {
	h windows.Handle
}

func openHub(path string) (*hub, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(p, windows.GENERIC_WRITE, windows.FILE_SHARE_WRITE, nil,
		windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return nil, err
	}
	return &hub{h: h}, nil
}

func (hb *hub) Close() error { return windows.CloseHandle(hb.h) }

// connectionInfo returns the connection information of a hub port (1-based).
func (hb *hub) connectionInfo(port uint32) (*usbNodeConnectionInformationEx, error) {
	var ci usbNodeConnectionInformationEx
	binary.LittleEndian.PutUint32(ci[0:4], port)
	var n uint32
	err := windows.DeviceIoControl(hb.h, ioctlGetNodeConnectionInformationEx,
		(*byte)(unsafe.Pointer(&ci)), uint32(unsafe.Sizeof(ci)),
		(*byte)(unsafe.Pointer(&ci)), uint32(unsafe.Sizeof(ci)), &n, nil)
	if err != nil {
		return nil, err
	}
	return &ci, nil
}

// descriptor performs a GET_DESCRIPTOR control transfer through the hub.
func (hb *hub) descriptor(port uint32, descType, index byte, wIndex uint16, length int) ([]byte, error) {
	req := usbDescriptorRequest{
		ConnectionIndex: port,
		SetupPacket: usbSetupPacket{
			BmRequest: 0x80, BRequest: 0x06, // GET_DESCRIPTOR
			WValue:  uint16(descType)<<8 | uint16(index),
			WIndex:  wIndex,
			WLength: uint16(length),
		},
	}
	buf := make([]byte, int(unsafe.Sizeof(req))+length)
	copy(buf, (*[unsafe.Sizeof(req)]byte)(unsafe.Pointer(&req))[:])
	var n uint32
	err := windows.DeviceIoControl(hb.h, ioctlGetDescriptorFromNode,
		&buf[0], uint32(len(buf)), &buf[0], uint32(len(buf)), &n, nil)
	if err != nil {
		return nil, err
	}
	hdr := int(unsafe.Sizeof(req))
	if int(n) <= hdr {
		return nil, errors.New("empty descriptor")
	}
	return buf[hdr:n], nil
}

// stringDescriptor reads string descriptor index (0 = language IDs).
func (hb *hub) stringDescriptor(port uint32, index byte, langID uint16) (string, error) {
	raw, err := hb.descriptor(port, 3, index, langID, 255)
	if err != nil {
		return "", err
	}
	return decodeString(raw)
}

func decodeString(raw []byte) (string, error) {
	if len(raw) < 2 || int(raw[0]) > len(raw) || raw[1] != 3 {
		return "", errors.New("bad string descriptor")
	}
	u := make([]uint16, (int(raw[0])-2)/2)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(raw[2+2*i:])
	}
	return windows.UTF16ToString(u), nil
}

func parseInterfaces(cfg []byte) []Interface {
	var out []Interface
	total := int(binary.LittleEndian.Uint16(cfg[2:4]))
	if total > len(cfg) {
		total = len(cfg)
	}
	i := 0
	for i+1 < total {
		l, t := int(cfg[i]), cfg[i+1]
		if l < 2 {
			break
		}
		switch t {
		case 4: // INTERFACE
			if l >= 9 {
				out = append(out, Interface{
					Number: int(cfg[i+2]), AltSetting: int(cfg[i+3]),
					Class: int(cfg[i+5]), SubClass: int(cfg[i+6]), Protocol: int(cfg[i+7]),
					StringIndex: int(cfg[i+8]),
				})
			}
		case 0x21: // HID
			if l >= 9 {
				// find the last interface (the HID descriptor follows its interface descriptor)
				if n := len(out); n > 0 && out[n-1].HIDReportLength == 0 {
					// HID descriptor may carry several class descriptors; the report
					// descriptor (type 0x22) is normally the first.
					num := int(cfg[i+5])
					off := 6
					for k := 0; k < num && off+2 < l; k++ {
						if cfg[i+off] == 0x22 {
							out[n-1].HIDReportLength = int(binary.LittleEndian.Uint16(cfg[i+off+1:]))
							break
						}
						off += 3
					}
				}
			}
		}
		i += l
	}
	return out
}

// Find locates the attached USB device with the given VID/PID and reads all
// of its descriptors. Pass vid=pid=0 to get the first device.
func Find(vid, pid uint16) (*Device, error) {
	paths, err := hubPaths()
	if err != nil {
		return nil, err
	}
	winutil.Debugf("usb hubs: %d", len(paths))
	for _, hp := range paths {
		hb, err := openHub(hp)
		if err != nil {
			winutil.Debugf("open hub %s: %v", hp, err)
			continue
		}
		for port := uint32(1); port <= 64; port++ {
			ci, err := hb.connectionInfo(port)
			if err != nil {
				if port == 1 {
					winutil.Debugf("%s port 1: %v", hp, err)
				}
				break // past the last port of this hub
			}
			dd := ci.deviceDescriptor()
			winutil.Debugf("%s port %d: %04x:%04x status=%d", hp, port, dd.IDVendor, dd.IDProduct, ci.connectionStatus())
			if ci.connectionStatus() != 1 { // DeviceConnected
				continue
			}
			if vid != 0 && dd.IDVendor != vid {
				continue
			}
			if pid != 0 && dd.IDProduct != pid {
				continue
			}
			dev := &Device{HubPath: hp, ConnectionIdx: port,
				DeviceDesc:        append([]byte(nil), dd.bytes()...),
				Strings:           map[int]string{},
				ReportDescriptors: map[int][]byte{},
			}
			e := hb.readAll(dev)
			hb.Close()
			if e != nil {
				return nil, e
			}
			return dev, nil
		}
		hb.Close()
	}
	return nil, fmt.Errorf("USB device %04x:%04x not found on any hub", vid, pid)
}

func (hb *hub) readAll(d *Device) error {
	dd := d.DeviceDesc
	// Language IDs.
	lang := uint16(0x0409)
	if raw, err := hb.descriptor(d.ConnectionIdx, 3, 0, 0, 255); err == nil && len(raw) >= 4 {
		lang = binary.LittleEndian.Uint16(raw[2:4])
	}
	// String descriptors referenced by the device descriptor + 1..8.
	for _, idx := range []byte{dd[14], dd[15], dd[16], 1, 2, 3, 4, 5, 6, 7, 8} {
		if idx == 0 {
			continue
		}
		if _, done := d.Strings[int(idx)]; done {
			continue
		}
		if s, err := hb.stringDescriptor(d.ConnectionIdx, idx, lang); err == nil {
			d.Strings[int(idx)] = s
		}
	}
	// Configuration descriptor: first 9 bytes for the total length, then full.
	cfg, err := hb.descriptor(d.ConnectionIdx, 2, 0, 0, 9)
	if err != nil {
		return fmt.Errorf("config descriptor: %w", err)
	}
	total := int(binary.LittleEndian.Uint16(cfg[2:4]))
	cfg, err = hb.descriptor(d.ConnectionIdx, 2, 0, 0, total)
	if err != nil {
		return fmt.Errorf("config descriptor (full): %w", err)
	}
	d.ConfigDesc = cfg
	d.Interfaces = parseInterfaces(cfg)
	for _, ifc := range d.Interfaces {
		if ifc.AltSetting != 0 {
			continue
		}
		if ifc.StringIndex != 0 {
			if _, done := d.Strings[ifc.StringIndex]; !done {
				if s, err := hb.stringDescriptor(d.ConnectionIdx, byte(ifc.StringIndex), lang); err == nil {
					d.Strings[ifc.StringIndex] = s
				}
			}
		}
		if ifc.Class == 3 {
			n := ifc.HIDReportLength
			if n <= 0 || n > 4096 {
				n = 1024
			}
			rd, err := hb.descriptor(d.ConnectionIdx, 0x22, 0, uint16(ifc.Number), n)
			if err != nil {
				winutil.Debugf("report descriptor ifc %d: %v (retrying with wLength 0)", ifc.Number, err)
				rd, err = hb.descriptor(d.ConnectionIdx, 0x22, 0, uint16(ifc.Number), 0)
			}
			if err != nil {
				return fmt.Errorf("HID report descriptor of interface %d: %w", ifc.Number, err)
			}
			d.ReportDescriptors[ifc.Number] = rd
		}
	}
	return nil
}
