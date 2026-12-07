// sfs — Scythe USB Foot Switch configuration tool.
//
// The commands that talk to the pedal through the configuration protocol
// (get/set) work on Windows, Linux and macOS. Diagnostics and the desktop
// window are Windows-only and live in cmds_windows.go.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/scythe-foot-switch/scythe-foot-switch/internal/scythe"
)

type command struct {
	name  string
	help  string // one line, printed in the command list
	usage string // full invocation with flags
	run   func(args []string)
}

var commands []command

func register(name, help, usage string, run func([]string)) {
	commands = append(commands, command{name: name, help: help, usage: usage, run: run})
}

// defaultCommand runs when the tool is started without arguments.
var defaultCommand = "help"

func lookup(name string) *command {
	for i := range commands {
		if commands[i].name == name {
			return &commands[i]
		}
	}
	return nil
}

// hexSpaced formats bytes as upper-case hex separated by spaces.
func hexSpaced(b []byte) string {
	const digits = "0123456789ABCDEF"
	out := make([]byte, 0, len(b)*3)
	for i, v := range b {
		if i > 0 {
			out = append(out, ' ')
		}
		out = append(out, digits[v>>4], digits[v&0xF])
	}
	return string(out)
}

func hexdump(b []byte) {
	for i := 0; i < len(b); i += 16 {
		e := i + 16
		if e > len(b) {
			e = len(b)
		}
		fmt.Printf("  %04x  %s\n", i, hexSpaced(b[i:e]))
	}
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func main() {
	if len(os.Args) < 2 {
		// No arguments: open the window (Windows) or print the help.
		if cmd := lookup(defaultCommand); cmd != nil && cmd.run != nil {
			cmd.run(nil)
			return
		}
		usage()
	}
	switch os.Args[1] {
	case "help", "--help", "-h", "-?", "/?", "?":
		usage()
	}
	cmd := lookup(os.Args[1])
	if cmd == nil {
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", os.Args[1])
		usage()
	}
	cmd.run(os.Args[2:])
}

func usage() {
	fmt.Fprintln(os.Stderr, "sfs — Scythe USB Foot Switch configuration tool (0426:3011)")
	fmt.Fprintln(os.Stderr)
	fmt.Fprintln(os.Stderr, "usage: sfs [command] [flags]")
	fmt.Fprintln(os.Stderr)
	fmt.Fprintln(os.Stderr, "Run without arguments to open the window (Windows).")
	fmt.Fprintln(os.Stderr)
	fmt.Fprintln(os.Stderr, "commands:")
	for _, c := range commands {
		fmt.Fprintf(os.Stderr, "  %-13s %s\n", c.name, c.help)
	}
	fmt.Fprintln(os.Stderr, "\ninvocation:")
	for _, c := range commands {
		fmt.Fprintf(os.Stderr, "  %s\n", c.usage)
	}
	fmt.Fprintln(os.Stderr, "\nbinding syntax:")
	fmt.Fprintln(os.Stderr, "  key            esc, enter, tab, f5, a, 1, pageup, kp_enter, …")
	fmt.Fprintln(os.Stderr, "  modifiers      ctrl+shift+a, alt+tab, win+l, rctrl+alt+e")
	fmt.Fprintln(os.Stderr, "  mouse          mouse-left, mouse-right, mouse-middle, mouse-double")
	fmt.Fprintln(os.Stderr, "  clear          undefined")
	fmt.Fprintln(os.Stderr, "  up to 5 keys per pedal; the pedal accepts HID usages up to 0x6A (F15)")
	fmt.Fprintln(os.Stderr, "\nnew assignments take effect after the pedal is re-plugged (or `sfs restart`).")
	os.Exit(2)
}

func init() {
	register("get", "read the current assignment of every pedal",
		"sfs get [--slots N]", cmdGet)
	register("set", "program the pedals (keys, modifiers, mouse buttons)",
		"sfs set [--clear] 1=esc 2=ctrl+shift+a 3=mouse-left", cmdSet)
}

func cmdGet(args []string) {
	fs := flag.NewFlagSet("get", flag.ExitOnError)
	var maxSlot int
	fs.IntVar(&maxSlot, "slots", 5, "read slots 0..N")
	fs.Parse(args)
	c, err := scythe.Open()
	must(err)
	defer c.Close()
	fmt.Printf("Device: %s\n", c.Dev().String())
	for slot := 0; slot <= maxSlot; slot++ {
		st, err := c.Read(byte(slot))
		must(err)
		fmt.Printf("slot %d: raw=%s  %-24s", slot, hexSpaced(st.Raw[:]), st.Binding.String())
		if st.Binding.Defined && st.Binding.Mouse == 0 {
			fmt.Printf("  (mods=0x%02x keys=%s)", byte(st.Binding.Mods), hexSpaced(st.Binding.Keys))
		}
		fmt.Println()
	}
}

func cmdSet(args []string) {
	fs := flag.NewFlagSet("set", flag.ExitOnError)
	clearUnlisted := fs.Bool("clear", false, "clear slots that are not given on the command line (default: keep their current binding)")
	fs.Parse(args)
	if fs.NArg() == 0 {
		must(errors.New("nothing to do: give N=binding arguments, e.g. 1=esc 2=ctrl+shift+a 3=mouse-left"))
	}
	want := map[byte]scythe.Binding{}
	for _, arg := range fs.Args() {
		n, expr, ok := strings.Cut(arg, "=")
		if !ok {
			must(fmt.Errorf("bad argument %q, expected N=binding", arg))
		}
		slot, err := strconv.Atoi(n)
		if err != nil || slot < 1 || slot > scythe.Pedals {
			must(fmt.Errorf("bad slot %q (1..%d)", n, scythe.Pedals))
		}
		b, err := scythe.ParseBinding(expr)
		if err != nil {
			must(fmt.Errorf("slot %s: %w", n, err))
		}
		want[byte(slot)] = b
	}
	c, err := scythe.Open()
	must(err)
	defer c.Close()
	target := map[byte]scythe.Binding{}
	for slot := byte(1); slot <= scythe.Pedals; slot++ {
		if b, ok := want[slot]; ok {
			target[slot] = b
			continue
		}
		if *clearUnlisted {
			target[slot] = scythe.Undefined
			continue
		}
		st, err := c.Read(slot)
		must(err)
		target[slot] = st.Binding
	}
	fmt.Println("writing:")
	for slot := byte(1); slot <= scythe.Pedals; slot++ {
		fmt.Printf("  slot %d: %s\n", slot, target[slot])
	}
	must(c.Write(target))
	fmt.Println("done. Re-plug the pedal (or run `sfs restart` as administrator) to apply the new binding.")
}
