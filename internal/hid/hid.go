// Package hid is a tiny cross-platform transport for HID feature reports:
// what the Scythe pedal's configuration interface needs and nothing more.
package hid

import (
	"fmt"
	"strings"
)

// Device describes the HID collection a Transport is attached to.
type Device struct {
	Path             string // OS handle path (diagnostics)
	InstanceID       string // PnP instance id (Windows) or usb path (Linux/macOS)
	VendorID         uint16
	ProductID        uint16
	UsagePage        uint16
	Usage            uint16
	FeatureReportLen int
	Product          string
	Manufacturer     string
}

func (d Device) String() string {
	s := fmt.Sprintf("%04x:%04x usage=%04x/%04x feature=%d", d.VendorID, d.ProductID, d.UsagePage, d.Usage, d.FeatureReportLen)
	if d.Product != "" || d.Manufacturer != "" {
		s += fmt.Sprintf(" %q", strings.TrimSpace(d.Manufacturer+" "+d.Product))
	}
	return s
}

// Transport is an open HID collection that supports feature reports.
type Transport interface {
	// Device returns the collection description.
	Device() Device
	// SetFeature writes a feature report. payload must not include the report
	// ID: it is passed separately.
	SetFeature(reportID byte, payload []byte) error
	// GetFeature reads a feature report; the returned slice starts with the
	// report ID and has size bytes.
	GetFeature(reportID byte, size int) ([]byte, error)
	// Close releases the device.
	Close() error
}

// ErrNotFound is returned when no matching collection is present.
var ErrNotFound = fmt.Errorf("HID device not found")
