//go:build windows

// Package winutil holds small Windows-only helpers shared by the probe packages.
package winutil

import (
	"fmt"
	"os"
)

var debug = os.Getenv("SFS_DEBUG") != ""

// DebugEnabled reports whether SFS_DEBUG is set.
func DebugEnabled() bool { return debug }

// Debugf prints a debug line to stderr when SFS_DEBUG is set.
func Debugf(format string, a ...any) {
	if debug {
		fmt.Fprintf(os.Stderr, "[dbg] "+format+"\n", a...)
	}
}
