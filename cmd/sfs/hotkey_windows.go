//go:build windows

package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strings"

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
	case "keys", "key":
		b, err := scythe.ParseBinding(arg)
		if err != nil {
			fmt.Fprintf(os.Stderr, "hotkey: %v\n", err)
			return
		}
		var strokes []winhid.KeyStroke
		for _, vk := range b.ModifierVKs() {
			strokes = append(strokes, winhid.KeyStroke{VK: vk})
		}
		for _, vk := range b.KeyVKs() {
			strokes = append(strokes, winhid.KeyStroke{VK: vk})
		}
		for i := len(strokes) - 1; i >= 0; i-- {
			strokes = append(strokes, winhid.KeyStroke{VK: strokes[i].VK, Up: true})
		}
		if err := winhid.SendKeys(strokes); err != nil {
			fmt.Fprintf(os.Stderr, "hotkey: %v\n", err)
			return
		}
		if verbose {
			fmt.Printf("  -> sent keys %s\n", b)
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
	hold := fs.String("hold", "", "action on a long press")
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

	actions := map[string]action{"tap": {*tap}, "double": {*double}, "hold": {*hold}}
	if actions["tap"].empty() && actions["double"].empty() && actions["hold"].empty() {
		must(errors.New("nothing to do: give at least one of --tap, --double, --hold"))
	}

	d := &hotkey.Detector{HoldMs: *holdMs, DoubleMs: *doubleMs, Verbose: *verbose}
	wrap := func(kind string) func() {
		return func() {
			if a, ok := actions[kind]; ok && !a.empty() {
				a.fire(*verbose)
			}
		}
	}
	d.OnTap = wrap("tap")
	d.OnDouble = wrap("double")
	d.OnHold = wrap("hold")

	fmt.Printf("hotkey: watching %s (vk=0x%02X) tap=%q double=%q hold=%q\n",
		strings.ToUpper(*sentinel), vk, *tap, *double, *hold)
	fmt.Println("Ctrl+C to stop.")

	quit := make(chan struct{})
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	go func() { <-sig; close(quit) }()

	must(winhid.WatchKeys(func(ev winhid.KeyEvent) bool {
		if ev.VK != vk || ev.Injected {
			return false
		}
		if ev.Up {
			d.KeyUp()
		} else {
			d.KeyDown()
		}
		return true // hide the sentinel from applications
	}, quit))
}
