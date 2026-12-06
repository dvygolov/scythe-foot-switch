package scythe

import (
	"fmt"
	"strings"
)

// HID keyboard usage IDs (HID Usage Tables, Keyboard/Keypad page 0x07).
// Only usages the first-generation firmware accepts are listed; the
// device's keyboard report declares usages 0x00..0x6A.
const (
	UsageA       = 0x04
	UsageZ       = 0x1D
	Usage1       = 0x1E
	Usage0       = 0x27
	UsageEnter   = 0x28
	UsageEsc     = 0x29
	UsageBacksp  = 0x2A
	UsageTab     = 0x2B
	UsageSpace   = 0x2C
	UsageMinus   = 0x2D
	UsageEqual   = 0x2E
	UsageLBrack  = 0x2F
	UsageRBrack  = 0x30
	UsageBSlash  = 0x31
	UsageSemi    = 0x33
	UsageQuote   = 0x34
	UsageGrave   = 0x35
	UsageComma   = 0x36
	UsageDot     = 0x37
	UsageSlash   = 0x38
	UsageCaps    = 0x39
	UsageF1      = 0x3A
	UsageF12     = 0x45
	UsageF13     = 0x68
	UsageF17     = 0x6C
	UsagePrtSc   = 0x46
	UsageScrLock = 0x47
	UsagePause   = 0x48
	UsageInsert  = 0x49
	UsageHome    = 0x4A
	UsagePgUp    = 0x4B
	UsageDelete  = 0x4C
	UsageEnd     = 0x4D
	UsagePgDn    = 0x4E
	UsageRight   = 0x4F
	UsageLeft    = 0x50
	UsageDown    = 0x51
	UsageUp      = 0x52
	UsageNumLock = 0x53
	UsageKPSlash = 0x54
	UsageKPMul   = 0x55
	UsageKPMinus = 0x56
	UsageKPPlus  = 0x57
	UsageKPEnter = 0x58
	UsageKP1     = 0x59
	UsageKP9     = 0x61
	UsageKP0     = 0x62
	UsageKPDot   = 0x63
	UsageLess    = 0x64 // non-US backslash / 102nd key
	UsageCompose = 0x65
)

// usageNames maps usage IDs to canonical (lower-case) key names.
var usageNames = map[byte]string{}

// nameUsage maps canonical and alias names to usage IDs.
var nameUsage = map[string]byte{}

func add(usage byte, canonical string, aliases ...string) {
	usageNames[usage] = canonical
	nameUsage[canonical] = usage
	for _, a := range aliases {
		nameUsage[a] = usage
	}
}

func init() {
	letters := "abcdefghijklmnopqrstuvwxyz"
	for i := 0; i < 26; i++ {
		add(UsageA+byte(i), string(letters[i]), "key"+string(letters[i]))
	}
	digits := "123456789"
	for i := 0; i < 9; i++ {
		add(Usage1+byte(i), string(digits[i]))
	}
	add(Usage0, "0")

	add(UsageEnter, "enter", "return")
	add(UsageEsc, "esc", "escape")
	add(UsageBacksp, "backspace", "bksp")
	add(UsageTab, "tab")
	add(UsageSpace, "space", " ")
	add(UsageMinus, "minus", "-", "dash")
	add(UsageEqual, "equal", "=")
	add(UsageLBrack, "lbracket", "[", "bracketleft")
	add(UsageRBrack, "rbracket", "]", "bracketright")
	add(UsageBSlash, "backslash", "\\")
	add(UsageSemi, "semicolon", ";")
	add(UsageQuote, "quote", "'", "apostrophe")
	add(UsageGrave, "grave", "`", "backquote", "tilde")
	add(UsageComma, "comma", ",")
	add(UsageDot, "dot", ".", "period")
	add(UsageSlash, "slash", "/")
	add(UsageCaps, "capslock", "caps")
	for i := 0; i < 12; i++ {
		add(UsageF1+byte(i), fmt.Sprintf("f%d", i+1))
	}
	// F13..F17 are inside the device's declared usage range; F18+ are not.
	add(UsageF13, "f13")
	add(UsageF13+1, "f14")
	add(UsageF13+2, "f15")
	add(UsageF13+3, "f16")
	add(UsageF17, "f17")
	add(UsagePrtSc, "printscreen", "prtsc", "sysrq")
	add(UsageScrLock, "scrolllock", "scrollock")
	add(UsagePause, "pause", "break")
	add(UsageInsert, "insert", "ins")
	add(UsageHome, "home")
	add(UsagePgUp, "pageup", "prior")
	add(UsageDelete, "delete", "del")
	add(UsageEnd, "end")
	add(UsagePgDn, "pagedown", "next")
	add(UsageRight, "right", "arrowright")
	add(UsageLeft, "left", "arrowleft")
	add(UsageDown, "down", "arrowdown")
	add(UsageUp, "up", "arrowup")
	add(UsageNumLock, "numlock")
	add(UsageKPSlash, "kp_slash", "kp_divide", "numslash")
	add(UsageKPMul, "kp_mul", "kp_multiply", "nummul")
	add(UsageKPMinus, "kp_subtract", "kp_minus", "numminus")
	add(UsageKPPlus, "kp_add", "kp_plus", "numplus")
	add(UsageKPEnter, "kp_enter", "numenter")
	digits = "123456789"
	for i := 0; i < 9; i++ {
		add(UsageKP1+byte(i), "kp_"+string(digits[i]), "num"+string(digits[i]))
	}
	add(UsageKP0, "kp_0", "kp_insert", "num0")
	add(UsageKPDot, "kp_dot", "kp_delete", "numdot")
	add(UsageLess, "less", "nonusbackslash", "102nd")
	add(UsageCompose, "compose", "multi_key", "menu")
}

// KeyName returns the canonical name of a HID usage ID ("0x7f" when unknown).
func KeyName(usage byte) string {
	if n, ok := usageNames[usage]; ok {
		return n
	}
	if usage >= 0xE0 && usage <= 0xE7 {
		return modNames[usage-0xE0].n
	}
	return fmt.Sprintf("0x%02x", usage)
}

// UsageByName resolves a key name (canonical or alias) to a usage ID. Raw
// values may be given as "0xNN".
func UsageByName(name string) (byte, error) {
	name = strings.ToLower(strings.TrimSpace(name))
	if u, ok := nameUsage[name]; ok {
		return u, nil
	}
	var v int
	if _, err := fmt.Sscanf(name, "0x%x", &v); err == nil && v >= 0 && v <= 0xFF {
		return byte(v), nil
	}
	if _, err := fmt.Sscanf(name, "usage%d", &v); err == nil && v >= 0 && v <= 0xFF {
		return byte(v), nil
	}
	return 0, fmt.Errorf("unknown key %q", name)
}
