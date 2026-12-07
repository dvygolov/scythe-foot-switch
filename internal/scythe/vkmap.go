//go:build windows

package scythe

// Virtual-key codes of Win32 that map onto HID keyboard usage IDs. Only the
// keys the pedal firmware can send are listed.
var vkToUsage = map[uint16]byte{
	// letters
	0x41: UsageA, 0x42: UsageA + 1, 0x43: UsageA + 2, 0x44: UsageA + 3, 0x45: UsageA + 4,
	0x46: UsageA + 5, 0x47: UsageA + 6, 0x48: UsageA + 7, 0x49: UsageA + 8, 0x4A: UsageA + 9,
	0x4B: UsageA + 10, 0x4C: UsageA + 11, 0x4D: UsageA + 12, 0x4E: UsageA + 13, 0x4F: UsageA + 14,
	0x50: UsageA + 15, 0x51: UsageA + 16, 0x52: UsageA + 17, 0x53: UsageA + 18, 0x54: UsageA + 19,
	0x55: UsageA + 20, 0x56: UsageA + 21, 0x57: UsageA + 22, 0x58: UsageA + 23, 0x59: UsageA + 24,
	0x5A: UsageA + 25,
	// digits
	0x31: Usage1, 0x32: Usage1 + 1, 0x33: Usage1 + 2, 0x34: Usage1 + 3, 0x35: Usage1 + 4,
	0x36: Usage1 + 5, 0x37: Usage1 + 6, 0x38: Usage1 + 7, 0x39: Usage1 + 8, 0x30: Usage0,
	// function keys
	0x70: UsageF1, 0x71: UsageF1 + 1, 0x72: UsageF1 + 2, 0x73: UsageF1 + 3,
	0x74: UsageF1 + 4, 0x75: UsageF1 + 5, 0x76: UsageF1 + 6, 0x77: UsageF1 + 7,
	0x78: UsageF1 + 8, 0x79: UsageF1 + 9, 0x7A: UsageF1 + 10, 0x7B: UsageF1 + 11,
	// F13..F17: only F13..F15 (usages 0x68..0x6A) can be stored in the pedal
	// itself, but any of them can be sent synthetically, which is what the
	// hotkey daemon does for its "held" / "released" signals.
	0x7C: UsageF13, 0x7D: UsageF13 + 1, 0x7E: UsageF13 + 2,
	0x7F: UsageF13 + 3 /* F16 */, 0x80: UsageF17, /* F17 */
	0x81: UsageF17 + 1, 0x82: UsageF17 + 2, 0x83: UsageF17 + 3,
	0x84: UsageF17 + 4, 0x85: UsageF17 + 5, 0x86: UsageF17 + 6, 0x87: UsageF17 + 7,
	// editing / navigation
	0x08: UsageBacksp, 0x09: UsageTab, 0x0D: UsageEnter, 0x1B: UsageEsc, 0x20: UsageSpace,
	0x2D: UsageInsert, 0x2E: UsageDelete, 0x24: UsageHome, 0x23: UsageEnd,
	0x21: UsagePgUp, 0x22: UsagePgDn, 0x25: UsageLeft, 0x26: UsageUp, 0x27: UsageRight, 0x28: UsageDown,
	0x2C: UsagePrtSc, 0x91: UsageScrLock, 0x13: UsagePause, 0x14: UsageCaps,
	// numeric keypad
	0x60: UsageKP0, 0x61: UsageKP1, 0x62: UsageKP1 + 1, 0x63: UsageKP1 + 2, 0x64: UsageKP1 + 3,
	0x65: UsageKP1 + 4, 0x66: UsageKP1 + 5, 0x67: UsageKP1 + 6, 0x68: UsageKP1 + 7, 0x69: UsageKP9,
	0x6A: UsageKPMul, 0x6B: UsageKPPlus, 0x6D: UsageKPMinus, 0x6E: UsageKPDot, 0x6F: UsageKPSlash,
	0x90: UsageNumLock,
	// OEM keys (US layout positions)
	0xBA: UsageSemi, 0xBB: UsageEqual, 0xBC: UsageComma, 0xBD: UsageMinus, 0xBE: UsageDot,
	0xBF: UsageSlash, 0xC0: UsageGrave, 0xDB: UsageLBrack, 0xDC: UsageBSlash, 0xDD: UsageRBrack,
	0xDE: UsageQuote, 0xE2: UsageLess,
}

// UsageFromVK converts a virtual-key code to a HID usage ID.
func UsageFromVK(vk uint16) (byte, bool) {
	u, ok := vkToUsage[vk]
	return u, ok
}

// ModifierFromVK reports the modifier bit for a modifier virtual-key code, or
// 0 when vk is not a modifier.
func ModifierFromVK(vk uint16) Modifier {
	switch vk {
	case 0x10, 0xA0: // VK_SHIFT, VK_LSHIFT
		return Shift
	case 0xA1:
		return RShift
	case 0x11, 0xA2: // VK_CONTROL, VK_LCONTROL
		return Ctrl
	case 0xA3:
		return RCtrl
	case 0x12, 0xA4: // VK_MENU, VK_LMENU
		return Alt
	case 0xA5:
		return RAlt
	case 0x5B: // VK_LWIN
		return Win
	case 0x5C: // VK_RWIN
		return RWin
	}
	return 0
}

// vkFromUsage is the reverse of vkToUsage, built once at start-up.
var vkFromUsage = func() map[byte]uint16 {
	m := make(map[byte]uint16, len(vkToUsage))
	for vk, usage := range vkToUsage {
		if _, taken := m[usage]; !taken {
			m[usage] = vk
		}
	}
	return m
}()

// VKFromUsage converts a HID usage ID back to a virtual-key code.
func VKFromUsage(usage byte) (uint16, bool) {
	vk, ok := vkFromUsage[usage]
	return vk, ok
}

// modifierVK returns the virtual-key code that carries a modifier bit.
func modifierVK(m Modifier) (uint16, bool) {
	switch m {
	case Ctrl:
		return 0x11, true // VK_CONTROL
	case Shift:
		return 0x10, true // VK_SHIFT
	case Alt:
		return 0x12, true // VK_MENU
	case Win:
		return 0x5B, true // VK_LWIN
	case RCtrl:
		return 0xA3, true
	case RShift:
		return 0xA1, true
	case RAlt:
		return 0xA5, true
	case RWin:
		return 0x5C, true
	}
	return 0, false
}

// ModifierVKs lists the virtual-key codes for the modifier bits of a binding,
// left side first, so callers can press and release them in order.
func (b Binding) ModifierVKs() []uint16 {
	var out []uint16
	for _, m := range []Modifier{Ctrl, Shift, Alt, Win, RCtrl, RShift, RAlt, RWin} {
		if b.Mods&m != 0 {
			if vk, ok := modifierVK(m); ok {
				out = append(out, vk)
			}
		}
	}
	return out
}

// KeyVKs converts the binding's key usages to virtual-key codes, skipping any
// the platform cannot synthesize.
func (b Binding) KeyVKs() []uint16 {
	var out []uint16
	for _, u := range b.Keys {
		if vk, ok := VKFromUsage(u); ok {
			out = append(out, vk)
		}
	}
	return out
}
