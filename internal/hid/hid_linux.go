//go:build linux

package hid

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	hidIOCRead      = 2
	hidIOCWrite     = 1
	hidIOCReadWrite = 3
	hidType         = 'H'

	maxDescriptorSize = 4096
)

func hidIoctl(dir, nr, size uintptr) uintptr {
	return dir<<30 | size<<16 | uintptr(hidType)<<8 | nr
}

type reportDescriptor struct {
	size  uint32
	value [maxDescriptorSize]byte
}

type linuxTransport struct {
	f   *os.File
	dev Device
}

var hidIDPattern = regexp.MustCompile(`HID_ID=0003:([0-9A-Fa-f]{8}):([0-9A-Fa-f]{8})`)

// Open finds the hidraw node whose report descriptor declares the vendor
// usage page, matching the given ids. Requires read/write access to
// /dev/hidraw* (a udev rule or root).
func Open(vid, pid, usagePage uint16, featureLen int) (Transport, error) {
	nodes, _ := filepath.Glob("/sys/class/hidraw/hidraw*")
	for _, sys := range nodes {
		name := filepath.Base(sys)
		uevent, err := os.ReadFile(filepath.Join(sys, "device", "uevent"))
		if err != nil {
			continue
		}
		m := hidIDPattern.FindStringSubmatch(string(uevent))
		if m == nil {
			continue
		}
		v, _ := strconv.ParseUint(m[1], 16, 32)
		p, _ := strconv.ParseUint(m[2], 16, 32)
		if uint16(v) != vid || uint16(p) != pid {
			continue
		}
		// The usage page and report id live in the report descriptor of this
		// collection; pick the one that matches.
		desc, err := readReportDescriptor(filepath.Join("/dev", name))
		if err != nil || !descriptorMatches(desc, usagePage, featureLen) {
			continue
		}
		f, err := os.OpenFile(filepath.Join("/dev", name), os.O_RDWR, 0)
		if err != nil {
			return nil, fmt.Errorf("%s: %w (add a udev rule or run as root)", name, err)
		}
		product := ""
		for _, line := range strings.Split(string(uevent), "\n") {
			if strings.HasPrefix(line, "HID_NAME=") {
				product = strings.TrimPrefix(line, "HID_NAME=")
			}
		}
		return &linuxTransport{f: f, dev: Device{
			Path: "/dev/" + name, InstanceID: name,
			VendorID: vid, ProductID: pid, UsagePage: usagePage,
			FeatureReportLen: featureLen, Product: product,
		}}, nil
	}
	return nil, ErrNotFound
}

func readReportDescriptor(path string) ([]byte, error) {
	f, err := os.OpenFile(path, os.O_RDONLY, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var rd reportDescriptor
	rd.size = maxDescriptorSize
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(),
		hidIoctl(hidIOCRead, 0x02, unsafe.Sizeof(rd)), uintptr(unsafe.Pointer(&rd)))
	if errno != 0 {
		return nil, errno
	}
	if rd.size > maxDescriptorSize {
		rd.size = maxDescriptorSize
	}
	return rd.value[:rd.size], nil
}

// descriptorMatches looks for the usage page and a matching 8-bit feature
// field count in a raw report descriptor.
func descriptorMatches(desc []byte, usagePage uint16, featureLen int) bool {
	want := []byte{0x06, byte(usagePage & 0xFF), byte(usagePage >> 8)}
	found := false
	for i := 0; i+3 <= len(desc); i++ {
		if desc[i] == want[0] && desc[i+1] == want[1] && desc[i+2] == want[2] {
			found = true
			break
		}
	}
	if !found {
		return false
	}
	// Count 8-bit feature fields (0x75 0x08 ... 0xB1/0xB2).
	bits, count := 0, 0
	for i := 0; i+1 < len(desc); i++ {
		switch desc[i] {
		case 0x75: // REPORT_SIZE
			bits = int(desc[i+1])
		case 0x95: // REPORT_COUNT
			count = int(desc[i+1])
		case 0xB1, 0xB2: // FEATURE
			if bits == 8 && count+1 == featureLen {
				return true
			}
		}
	}
	return true
}

func (t *linuxTransport) Device() Device { return t.dev }

func (t *linuxTransport) SetFeature(reportID byte, payload []byte) error {
	buf := make([]byte, 1+len(payload))
	buf[0] = reportID
	copy(buf[1:], payload)
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, t.f.Fd(),
		hidIoctl(hidIOCReadWrite, 0x06, uintptr(len(buf))), uintptr(unsafe.Pointer(&buf[0])))
	if errno != 0 {
		return fmt.Errorf("HIDIOCSFEATURE: %w", errno)
	}
	return nil
}

func (t *linuxTransport) GetFeature(reportID byte, size int) ([]byte, error) {
	buf := make([]byte, size)
	buf[0] = reportID
	n, _, errno := syscall.Syscall(syscall.SYS_IOCTL, t.f.Fd(),
		hidIoctl(hidIOCReadWrite, 0x07, uintptr(len(buf))), uintptr(unsafe.Pointer(&buf[0])))
	if errno != 0 {
		return nil, fmt.Errorf("HIDIOCGFEATURE: %w", errno)
	}
	if int(n) >= 2 && n < uintptr(len(buf)) {
		binary.LittleEndian.PutUint16(buf[0:2], uint16(n))
	}
	return buf, nil
}

func (t *linuxTransport) Close() error { return t.f.Close() }

// FeatureDelay is the pause the firmware needs between configuration reports.
var FeatureDelay = 200 * time.Millisecond
