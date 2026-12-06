//go:build windows

package hid

import (
	"fmt"
	"time"

	"github.com/scythe-foot-switch/scythe-foot-switch/internal/winhid"
)

type winTransport struct {
	h   *winhid.Handle
	dev Device
}

// Open returns the first HID collection with the given vendor/product ids,
// usage page and feature report length.
func Open(vid, pid, usagePage uint16, featureLen int) (Transport, error) {
	devs, err := winhid.Enumerate(vid, pid)
	if err != nil {
		return nil, err
	}
	for _, d := range devs {
		if d.UsagePage != usagePage || d.FeatureReportLength != featureLen {
			continue
		}
		h, err := winhid.Open(d)
		if err != nil {
			return nil, err
		}
		return &winTransport{h: h, dev: Device{
			Path: d.Path, InstanceID: d.InstanceID,
			VendorID: d.VendorID, ProductID: d.ProductID,
			UsagePage: d.UsagePage, Usage: d.Usage,
			FeatureReportLen: d.FeatureReportLength,
			Product:          d.Product, Manufacturer: d.Manufacturer,
		}}, nil
	}
	return nil, ErrNotFound
}

func (t *winTransport) Device() Device { return t.dev }

func (t *winTransport) SetFeature(reportID byte, payload []byte) error {
	buf := make([]byte, 1+len(payload))
	buf[0] = reportID
	copy(buf[1:], payload)
	if err := t.h.SetFeature(buf); err != nil {
		return err
	}
	return nil
}

func (t *winTransport) GetFeature(reportID byte, size int) ([]byte, error) {
	b, err := t.h.GetFeature(reportID)
	if err != nil {
		return nil, err
	}
	if len(b) < size {
		return nil, fmt.Errorf("feature report too short: %d < %d", len(b), size)
	}
	return b[:size], nil
}

func (t *winTransport) Close() error { return t.h.Close() }

// FeatureDelay is the pause the firmware needs between configuration reports.
var FeatureDelay = 200 * time.Millisecond
