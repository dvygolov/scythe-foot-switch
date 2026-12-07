// Package scythe implements the configuration protocol of the first-generation
// Scythe USB Foot Switch (VID 0x0426, PID 0x3011): the pedal is programmed
// through 8-byte HID feature reports (report ID 0x06) on the vendor-defined
// interface MI_01. No driver and no administrator rights are needed.
//
// Report format (reverse engineered by others and re-verified here):
//
//	read :  SET_FEATURE 06 BB <slot> 00 00 00 00 00, then GET_FEATURE 06
//	        -> 06 <mod|mouse|FF> <00> <k1> <k2> <k3> <k4> <k5>
//	write:  SET_FEATURE 06 <slot> 08 <item[0..4]>       ; keyboard item:
//	        SET_FEATURE 06 <item[5..7]> FF 00 00 00     ;   01 <mod> 00 k1 k2 k3 k4 k5
//	        or, for an undefined slot, 06 <slot> 00 FF 00 00 00 00
//	        framed by 06 00 00 FF ... at the start, 06 04 00 FF ..., 06 05 00 FF ...
//	        and 06 AA FF FF 00 00 00 00 at the end (>=200 ms between reports).
package scythe

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/scythe-foot-switch/scythe-foot-switch/internal/hid"
)

const (
	VendorID  = 0x0426
	ProductID = 0x3011
	UsagePage = 0xFF00
	ReportID  = 0x06

	reportLen = 8

	cmdRead = 0xBB // read slot
	cmdEnd  = 0xAA // end of write transaction

	opSet   = 0x08 // slot record carries data
	opClear = 0x00 // slot record without data

	typeKeyboard = 0x01
	typeMouse    = 0x04

	undefined = 0xFF

	// MaxKeys is the number of key usage IDs one pedal can send.
	MaxKeys = 5
	// Pedals is the number of pedal slots written in one transaction.
	Pedals = 3
)

// Modifier bits of the keyboard item.
type Modifier byte

const (
	Ctrl Modifier = 1 << iota
	Shift
	Alt
	Win
	RCtrl
	RShift
	RAlt
	RWin
)

// Mouse button codes of a mouse item.
type Mouse byte

const (
	MouseDouble Mouse = 0x80
	MouseLeft   Mouse = 0x81
	MouseRight  Mouse = 0x82
	MouseMiddle Mouse = 0x84
)

// Binding is the assignment of one pedal: a key combination, a mouse button
// or "undefined".
type Binding struct {
	Defined bool
	Mouse   Mouse
	Mods    Modifier
	Keys    []byte // HID keyboard usage IDs, 1..MaxKeys
}

// Undefined is an unassigned pedal.
var Undefined = Binding{}

// Keys builds a keyboard binding.
func Keys(mods Modifier, keys ...byte) (Binding, error) {
	if len(keys) == 0 {
		return Binding{}, errors.New("at least one key is required")
	}
	if len(keys) > MaxKeys {
		return Binding{}, fmt.Errorf("at most %d keys per pedal", MaxKeys)
	}
	return Binding{Defined: true, Mods: mods, Keys: append([]byte(nil), keys...)}, nil
}

// MouseButton builds a mouse binding.
func MouseButton(m Mouse) Binding { return Binding{Defined: true, Mouse: m} }

// item returns the 8-byte slot record payload.
func (b Binding) item() [8]byte {
	var it [8]byte
	if b.Mouse != 0 {
		it[0], it[1] = typeMouse, byte(b.Mouse)
		return it
	}
	it[0], it[1] = typeKeyboard, byte(b.Mods)
	for i, k := range b.Keys {
		if i == MaxKeys {
			break
		}
		it[3+i] = k
	}
	return it
}

func (b Binding) String() string {
	if !b.Defined {
		return "undefined"
	}
	var parts []string
	if b.Mouse != 0 {
		switch b.Mouse {
		case MouseLeft:
			return "mouse-left"
		case MouseRight:
			return "mouse-right"
		case MouseMiddle:
			return "mouse-middle"
		case MouseDouble:
			return "mouse-double"
		}
		return fmt.Sprintf("mouse-0x%02x", byte(b.Mouse))
	}
	for _, e := range modNames {
		if b.Mods&e.m != 0 {
			parts = append(parts, e.n)
		}
	}
	for _, k := range b.Keys {
		parts = append(parts, KeyName(k))
	}
	return strings.Join(parts, "+")
}

var modNames = []struct {
	m Modifier
	n string
}{
	{Ctrl, "ctrl"}, {Shift, "shift"}, {Alt, "alt"}, {Win, "win"},
	{RCtrl, "rctrl"}, {RShift, "rshift"}, {RAlt, "ralt"}, {RWin, "rwin"},
}

// ParseBinding parses strings such as "esc", "ctrl+shift+a", "win+l",
// "mouse-left". Names are case-insensitive.
func ParseBinding(s string) (Binding, error) { return parseBinding(s, false) }

// ParseHeldBinding is ParseBinding, but a bare modifier is allowed ("rctrl",
// "shift"): it is meant for actions that press and release a key around a
// gesture, where holding just the modifier is the point.
func ParseHeldBinding(s string) (Binding, error) { return parseBinding(s, true) }

func parseBinding(s string, allowModsOnly bool) (Binding, error) {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" || s == "undefined" || s == "none" {
		return Undefined, nil
	}
	parts := strings.Split(s, "+")
	var b Binding
	b.Defined = true
	for _, p := range parts {
		p = strings.TrimSpace(p)
		switch p {
		case "":
			return Binding{}, fmt.Errorf("empty element in %q", s)
		case "mouse_left", "mouse-left", "mouseleft", "left click", "leftclick", "lmb":
			b.Mouse = MouseLeft
		case "mouse_right", "mouse-right", "mouseright", "right click", "rightclick", "rmb":
			b.Mouse = MouseRight
		case "mouse_middle", "mouse-middle", "mousemiddle", "middle click", "middleclick", "mmb":
			b.Mouse = MouseMiddle
		case "mouse_double", "mouse-double", "mousedouble", "double click", "doubleclick", "dblclick":
			b.Mouse = MouseDouble
		case "ctrl", "control", "ctrl_l", "control_l", "lctrl":
			b.Mods |= Ctrl
		case "shift", "shift_l", "lshift":
			b.Mods |= Shift
		case "alt", "alt_l", "option", "lalt":
			b.Mods |= Alt
		case "win", "super", "meta", "win_l", "super_l", "lwin":
			b.Mods |= Win
		case "ctrl_r", "control_r", "rctrl":
			b.Mods |= RCtrl
		case "shift_r", "rshift":
			b.Mods |= RShift
		case "alt_r", "ralt":
			b.Mods |= RAlt
		case "win_r", "super_r", "rwin":
			b.Mods |= RWin
		default:
			u, err := UsageByName(p)
			if err != nil {
				return Binding{}, err
			}
			if len(b.Keys) == MaxKeys {
				return Binding{}, fmt.Errorf("at most %d keys per pedal", MaxKeys)
			}
			b.Keys = append(b.Keys, u)
		}
	}
	if b.Mouse != 0 && (len(b.Keys) > 0 || b.Mods != 0) {
		return Binding{}, errors.New("a mouse binding cannot contain keys or modifiers")
	}
	if b.Mouse == 0 && len(b.Keys) == 0 && !(allowModsOnly && b.Mods != 0) {
		return Binding{}, errors.New("at least one key is required")
	}
	return b, nil
}

// SlotState is the raw answer of a slot read.
type SlotState struct {
	Slot    byte
	Raw     [8]byte
	Binding Binding
}

// Client talks to the pedal.
type Client struct {
	t hid.Transport
}

// Open finds the pedal's vendor interface and opens it.
func Open() (*Client, error) {
	t, err := hid.Open(VendorID, ProductID, UsagePage, reportLen)
	if err != nil {
		if errors.Is(err, hid.ErrNotFound) {
			return nil, fmt.Errorf("Scythe USB Foot Switch (%04x:%04x, vendor HID interface) not found; is it plugged in?", VendorID, ProductID)
		}
		return nil, err
	}
	return &Client{t: t}, nil
}

// Dev describes the device the client is attached to.
func (c *Client) Dev() hid.Device { return c.t.Device() }

// Close releases the device handle.
func (c *Client) Close() error { return c.t.Close() }

func (c *Client) setFeature(payload [7]byte) error {
	return c.t.SetFeature(ReportID, payload[:])
}

func (c *Client) getFeature() ([8]byte, error) {
	var r [8]byte
	b, err := c.t.GetFeature(ReportID, reportLen)
	if err != nil {
		return r, err
	}
	copy(r[:], b)
	return r, nil
}

// Read returns the current assignment of a slot.
func (c *Client) Read(slot byte) (SlotState, error) {
	var st SlotState
	st.Slot = slot
	var q [7]byte
	q[0], q[1] = cmdRead, slot
	if err := c.setFeature(q); err != nil {
		return st, fmt.Errorf("read slot %d: %w", slot, err)
	}
	time.Sleep(20 * time.Millisecond)
	raw, err := c.getFeature()
	if err != nil {
		return st, fmt.Errorf("read slot %d: %w", slot, err)
	}
	st.Raw = raw
	st.Binding = parseRead(raw)
	return st, nil
}

// parseRead decodes the GET_FEATURE answer of a slot read.
func parseRead(r [8]byte) Binding {
	switch r[1] {
	case undefined:
		return Undefined
	case byte(MouseLeft), byte(MouseRight), byte(MouseMiddle), byte(MouseDouble):
		return MouseButton(Mouse(r[1]))
	}
	b := Binding{Defined: true, Mods: Modifier(r[1])}
	for i := 3; i < 8; i++ {
		if r[i] == 0 {
			break
		}
		b.Keys = append(b.Keys, r[i])
	}
	return b
}

// Write programs the pedals. bindings maps slot numbers 1..Pedals to their
// new assignments; a missing or undefined slot is cleared. After a successful
// write the device must be re-plugged (or re-enumerated) to apply the change.
func (c *Client) Write(bindings map[byte]Binding) error {
	nop := func(slot byte) [7]byte { return [7]byte{slot, opClear, undefined, 0, 0, 0, 0} }
	send := func(p [7]byte) error {
		if err := c.setFeature(p); err != nil {
			return err
		}
		time.Sleep(hid.FeatureDelay)
		return nil
	}

	if err := send(nop(0)); err != nil {
		return fmt.Errorf("write start record: %w", err)
	}
	for slot := byte(1); slot <= Pedals; slot++ {
		b := bindings[slot]
		if !b.Defined {
			if err := send(nop(slot)); err != nil {
				return fmt.Errorf("clear slot %d: %w", slot, err)
			}
			continue
		}
		it := b.item()
		var first, second [7]byte
		first[0], first[1] = slot, opSet
		copy(first[2:], it[:5])
		second[0], second[1], second[2] = it[5], it[6], it[7]
		second[3] = undefined
		if err := send(first); err != nil {
			return fmt.Errorf("write slot %d: %w", slot, err)
		}
		if err := send(second); err != nil {
			return fmt.Errorf("write slot %d: %w", slot, err)
		}
	}
	if err := send(nop(Pedals + 1)); err != nil {
		return fmt.Errorf("write trailer: %w", err)
	}
	if err := send(nop(Pedals + 2)); err != nil {
		return fmt.Errorf("write trailer: %w", err)
	}
	var end [7]byte
	end[0], end[1], end[2] = cmdEnd, undefined, undefined
	if err := send(end); err != nil {
		return fmt.Errorf("write end record: %w", err)
	}
	return nil
}
