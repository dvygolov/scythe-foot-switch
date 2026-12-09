//go:build windows

package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"time"

	"github.com/scythe-foot-switch/scythe-foot-switch/internal/hotkey"
	"github.com/scythe-foot-switch/scythe-foot-switch/internal/scythe"
	"github.com/scythe-foot-switch/scythe-foot-switch/internal/winhid"
)

// action is what the daemon does for a gesture: send keys or start a program.
type action struct {
	expr string // "keys:<binding>" or "run:<command>"; empty = do nothing
}

func (a action) empty() bool { return strings.TrimSpace(a.expr) == "" }

func (a action) fire(verbose bool) {
	kind, arg, ok := strings.Cut(a.expr, ":")
	if !ok {
		kind, arg = "keys", a.expr
	}
	arg = strings.TrimSpace(arg)
	switch strings.ToLower(kind) {
	case "keys", "key", "down", "up":
		parse := scythe.ParseBinding
		if strings.ToLower(kind) != "keys" && strings.ToLower(kind) != "key" {
			parse = scythe.ParseHeldBinding // "down:ctrl" / "up:ctrl" may be a bare modifier
		}
		b, err := parse(arg)
		if err != nil {
			fmt.Fprintf(os.Stderr, "hotkey: %v\n", err)
			return
		}
		vks := append(b.ModifierVKs(), b.KeyVKs()...)
		if len(vks) == 0 {
			msg := fmt.Sprintf("hotkey: cannot send %q (no virtual-key code for these keys)", arg)
			fmt.Fprintln(os.Stderr, msg)
			logLine("%s", msg)
			return
		}
		var strokes []winhid.KeyStroke
		switch strings.ToLower(kind) {
		case "down":
			// leave the keys held until an "up:" action releases them
			for _, vk := range vks {
				strokes = append(strokes, winhid.KeyStroke{VK: vk})
			}
		case "up":
			for i := len(vks) - 1; i >= 0; i-- {
				strokes = append(strokes, winhid.KeyStroke{VK: vks[i], Up: true})
			}
		default:
			for _, vk := range vks {
				strokes = append(strokes, winhid.KeyStroke{VK: vk})
			}
			for i := len(vks) - 1; i >= 0; i-- {
				strokes = append(strokes, winhid.KeyStroke{VK: vks[i], Up: true})
			}
		}
		if err := winhid.SendKeys(strokes); err != nil {
			fmt.Fprintf(os.Stderr, "hotkey: %v\n", err)
			return
		}
		if verbose {
			fmt.Printf("  -> %s %s\n", strings.ToLower(kind), b)
		}
	case "run", "exec":
		cmd := exec.Command("cmd.exe", "/c", "start", "", arg)
		if err := cmd.Start(); err != nil {
			fmt.Fprintf(os.Stderr, "hotkey: %v\n", err)
			return
		}
		if verbose {
			fmt.Printf("  -> started %s\n", arg)
		}
	default:
		fmt.Fprintf(os.Stderr, "hotkey: unknown action %q (use keys:… or run:…)\n", a.expr)
	}
}

func cmdHotkey(args []string) {
	fs := flag.NewFlagSet("hotkey", flag.ExitOnError)
	sentinel := fs.String("key", "f15", "key the pedal sends (set the pedal to it with `sfs set`)")
	holdMs := fs.Int("hold-ms", 400, "how long the key must be held to count as a long press")
	doubleMs := fs.Int("double-ms", 350, "max gap between two taps to count as a double tap")
	tap := fs.String("tap", "", `action on a single tap: "keys:esc" or "run:C:\path\app.exe"`)
	double := fs.String("double", "", "action on a double tap")
	hold := fs.String("hold", "", "action fired once when the hold threshold is crossed")
	holdDown := fs.String("hold-down", "", "action when the hold starts: down:ctrl keeps ctrl pressed")
	holdUp := fs.String("hold-up", "", "action when a held key is released: up:ctrl releases it")
	allowInjected := fs.Bool("include-injected", false, "also react to synthetic keys (for testing)")
	logFile := fs.String("log", "", "append detected gestures to this file (helpful when setting up)")
	verbose := fs.Bool("v", false, "print every detected gesture")
	fs.Parse(args)

	b, err := scythe.ParseBinding(*sentinel)
	if err != nil || len(b.Keys) != 1 || b.Mods != 0 {
		must(fmt.Errorf("--key must be a single key name such as f15, scrolllock or pause"))
	}
	vk, ok := scythe.VKFromUsage(b.Keys[0])
	if !ok {
		must(fmt.Errorf("unsupported key %q", *sentinel))
	}

	actions := map[string]action{
		"tap": {*tap}, "double": {*double}, "hold": {*hold},
		"hold-down": {*holdDown}, "hold-up": {*holdUp},
	}
	empty := true
	for _, a := range actions {
		if !a.empty() {
			empty = false
		}
	}
	if empty {
		must(errors.New("nothing to do: give at least one of --tap, --double, --hold, --hold-down, --hold-up"))
	}
	if (*holdDown == "") != (*holdUp == "") {
		must(errors.New("--hold-down and --hold-up go together (press and release)"))
	}

	d := &hotkey.Detector{HoldMs: *holdMs, DoubleMs: *doubleMs, Verbose: *verbose}
	if *logFile != "" {
		f, err := os.OpenFile(*logFile, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			fmt.Fprintf(os.Stderr, "hotkey: cannot open log %s: %v\n", *logFile, err)
		} else {
			defer f.Close()
			hotkeyLog = f
			logLine("daemon started: key=%s hold-ms=%d double-ms=%d", *sentinel, *holdMs, *doubleMs)
		}
	}
	wrap := func(kind string) func() {
		return func() {
			logLine("%s", kind)
			if a, ok := actions[kind]; ok && !a.empty() {
				a.fire(*verbose)
			}
		}
	}
	d.OnTap = wrap("tap")
	d.OnDouble = wrap("double")
	d.OnHold = wrap("hold")
	d.OnHoldDown = wrap("hold-down")
	d.OnHoldUp = wrap("hold-up")

	fmt.Printf("hotkey: watching %s (vk=0x%02X) tap=%q double=%q hold=%q hold-down=%q hold-up=%q\n",
		strings.ToUpper(*sentinel), vk, *tap, *double, *hold, *holdDown, *holdUp)
	fmt.Println("Ctrl+C to stop.")

	quit := make(chan struct{})
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	go func() {
		<-sig
		if d.ReleasePending() {
			// The foot was still down: release the held action before quitting,
			// otherwise the layer it switched on would stay on.
			logLine("shutdown while holding, sending hold-up")
			if a, ok := actions["hold-up"]; ok && !a.empty() {
				a.fire(*verbose)
			}
		}
		close(quit)
	}()

	// A held key keeps repeating on most keyboards (and on this foot switch),
	// so only the transitions are logged; otherwise the log grows by tens of
	// megabytes a day while the pedal is pressed.
	keyDown := false
	must(winhid.WatchKeys(func(ev winhid.KeyEvent) bool {
		if ev.VK != vk || (ev.Injected && !*allowInjected) {
			return false
		}
		if ev.Up {
			if keyDown {
				logLine("sentinel released")
				keyDown = false
			}
			d.KeyUp()
		} else {
			if !keyDown {
				logLine("sentinel pressed")
				keyDown = true
			}
			d.KeyDown()
		}
		return true // hide the sentinel from applications
	}, quit))
}

// hotkeyLog receives the gesture log when --log is given.
var hotkeyLog io.Writer

// logLine writes a timestamped line to the gesture log.
func logLine(format string, a ...any) {
	if hotkeyLog == nil {
		return
	}
	fmt.Fprintf(hotkeyLog, "%s "+format+"\n", append([]any{time.Now().Format("15:04:05.000")}, a...)...)
}
