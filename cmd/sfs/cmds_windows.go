//go:build windows

package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"time"

	"github.com/scythe-foot-switch/scythe-foot-switch/internal/nativeui"
	"github.com/scythe-foot-switch/scythe-foot-switch/internal/usbdesc"
	"github.com/scythe-foot-switch/scythe-foot-switch/internal/winhid"
)

func init() {
	// Starting the tool without arguments opens the window.
	defaultCommand = "gui"
	register("list", "list HID collections", "sfs list [--vid 0426] [--pid 3011] [--mi NN] [--raw]", cmdList)
	register("info", "caps, strings and report descriptor of one collection", "sfs info [--vid 0426] [--pid 3011] [--mi NN]", cmdInfo)
	register("read", "print input reports until the timeout", "sfs read [--timeout 5s] [--count N] [--mi NN]", cmdRead)
	register("write", "write an output report", `sfs write --bytes "01 02 03" [--mi NN] [-r=false]`, cmdWrite)
	register("gui", "open the window (same as running without arguments)", "sfs gui", cmdGui)
	register("hotkey", "tap / double-tap / long-press actions for a key the pedal sends", "sfs hotkey [--key f15] [--tap ACTION] [--double ACTION] [--hold ACTION] [--hold-ms 400] [--double-ms 350] [-v]", cmdHotkey)
	register("restart-owned", "internal: restart a device node, runs elevated", "sfs restart-owned <instance-id>", cmdRestartOwned)
	register("watch", "print every key press on the system (pedal test)", "sfs watch", cmdWatch)
	register("restart", "re-enumerate the device so a new assignment is applied (UAC)", "sfs restart [--vid 0426] [--pid 3011] [--mi NN]", cmdRestart)
	register("getfeat", "read a HID feature report", "sfs getfeat --id 6 [--mi NN]", cmdGetfeat)
	register("setfeat", "write a HID feature report", `sfs setfeat --bytes "06 AA FF FF 00 00 00 00" [--mi NN] [-r=false]`, cmdSetfeat)
	register("usb", "raw USB descriptors through the hub driver", "sfs usb [--vid 0426] [--pid 3011]", cmdUsb)
}

type selector struct {
	vid, pid uint16
	mi       int // -1 = any
	up, us   int // -1 = any
	hasUPUS  bool
	timeout  time.Duration
	count    int
	bytes    []byte
	reportID byte
	raw      bool
}

func parseHex16(s string) (uint16, error) {
	if s == "" {
		return 0, nil
	}
	v, err := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(s), "0x"), 16, 16)
	return uint16(v), err
}

func parseHexInt(s string) (int, error) {
	if s == "" {
		return -1, nil
	}
	v, err := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(s), "0x"), 16, 32)
	return int(v), err
}

func parseBytes(s string) ([]byte, error) {
	s = strings.Map(func(r rune) rune {
		if r == ' ' || r == ',' || r == ':' || r == '_' {
			return -1
		}
		return r
	}, s)
	if s == "" {
		return nil, nil
	}
	if len(s)%2 == 1 {
		return nil, errors.New("hex byte string must have an even number of digits")
	}
	out := make([]byte, len(s)/2)
	for i := 0; i < len(out); i++ {
		v, err := strconv.ParseUint(s[2*i:2*i+2], 16, 8)
		if err != nil {
			return nil, fmt.Errorf("bad hex byte %q: %w", s[2*i:2*i+2], err)
		}
		out[i] = byte(v)
	}
	return out, nil
}

func (s *selector) addFlags(fs *flag.FlagSet) {
	fs.Func("vid", "vendor id (hex, e.g. 0426)", func(v string) error {
		x, err := parseHex16(v)
		s.vid = x
		return err
	})
	fs.Func("pid", "product id (hex, e.g. 3011)", func(v string) error {
		x, err := parseHex16(v)
		s.pid = x
		return err
	})
	fs.Func("mi", "USB interface number (hex, e.g. 01)", func(v string) error {
		x, err := parseHexInt(v)
		s.mi = x
		return err
	})
	fs.Func("up", "usage page (hex)", func(v string) error {
		x, err := parseHexInt(v)
		s.up, s.hasUPUS = x, true
		return err
	})
	fs.Func("us", "usage (hex)", func(v string) error {
		x, err := parseHexInt(v)
		s.us, s.hasUPUS = x, true
		return err
	})
	fs.DurationVar(&s.timeout, "timeout", 5*time.Second, "read timeout")
	fs.IntVar(&s.count, "count", 0, "max reports to read (0 = until timeout)")
}

func (s *selector) pick() ([]*winhid.Device, error) {
	devs, err := winhid.Enumerate(s.vid, s.pid)
	if err != nil {
		return nil, err
	}
	var out []*winhid.Device
	for _, d := range devs {
		if s.mi >= 0 && d.InterfaceNumber != s.mi {
			continue
		}
		if s.hasUPUS {
			if s.up >= 0 && int(d.UsagePage) != s.up {
				continue
			}
			if s.us >= 0 && int(d.Usage) != s.us {
				continue
			}
		}
		out = append(out, d)
	}
	return out, nil
}

func (s *selector) pickOne() (*winhid.Device, error) {
	devs, err := s.pick()
	if err != nil {
		return nil, err
	}
	switch len(devs) {
	case 0:
		return nil, errors.New("no matching HID device; check --vid/--pid/--mi")
	case 1:
		return devs[0], nil
	}
	fmt.Fprintln(os.Stderr, "Several devices match, using the first:")
	for _, d := range devs {
		fmt.Fprintln(os.Stderr, "  "+d.String())
	}
	return devs[0], nil
}

func cmdList(args []string) {
	var s selector
	s.mi, s.up, s.us = -1, -1, -1
	fs := flag.NewFlagSet("list", flag.ExitOnError)
	s.addFlags(fs)
	raw := fs.Bool("raw", false, "print only device paths")
	fs.Parse(args)
	devs, err := s.pick()
	must(err)
	for _, d := range devs {
		if *raw {
			fmt.Println(d.Path)
		} else {
			fmt.Println(d.String())
		}
	}
}

func cmdInfo(args []string) {
	var s selector
	s.mi, s.up, s.us = -1, -1, -1
	fs := flag.NewFlagSet("info", flag.ExitOnError)
	s.addFlags(fs)
	fs.Parse(args)
	d, err := s.pickOne()
	must(err)
	h, err := winhid.Open(d)
	must(err)
	defer h.Close()
	fmt.Println("Path:            ", d.Path)
	fmt.Printf("VID:PID:Ver      %04x:%04x v%04x\n", d.VendorID, d.ProductID, d.Version)
	fmt.Printf("UsagePage/Usage   %04x / %04x\n", d.UsagePage, d.Usage)
	fmt.Printf("Report lengths    in=%d out=%d feature=%d\n", d.InputReportLength, d.OutputReportLength, d.FeatureReportLength)
	fmt.Printf("Strings           manufacturer=%q product=%q serial=%q\n", d.Manufacturer, d.Product, d.SerialNumber)
	fmt.Printf("Access            rw=%v\n", h.RW())
	for i := 1; i <= 8; i++ {
		if str := h.String(i); str != "" {
			fmt.Printf("String[%d]          %q\n", i, str)
		}
	}
	if ci, err := h.CollectionInformation(); err == nil {
		fmt.Printf("CollectionInfo    %v\n", ci)
	}
	for _, rt := range []struct {
		t winhid.ReportType
		n string
	}{{winhid.Input, "Input"}, {winhid.Output, "Output"}, {winhid.Feature, "Feature"}} {
		for _, c := range h.ValueCaps(rt.t) {
			fmt.Printf("  %-7s value  id=%-3d up=%04x usage=%x..%x bits=%d x%d log=[%d..%d] link=%04x/%x abs=%v\n",
				rt.n, c.ReportID, c.UsagePage, c.UsageMin, c.UsageMax, c.BitSize, c.ReportCount, c.LogicalMin, c.LogicalMax, c.LinkUsagePage, c.LinkUsage, c.IsAbsolute)
		}
		for _, c := range h.ButtonCaps(rt.t) {
			fmt.Printf("  %-7s button id=%-3d up=%04x usage=%x..%x x%d\n",
				rt.n, c.ReportID, c.UsagePage, c.UsageMin, c.UsageMax, c.ReportCount)
		}
	}
	rd, err := h.ReportDescriptor()
	if err != nil {
		fmt.Println("ReportDescriptor  unavailable:", err)
	} else {
		fmt.Printf("ReportDescriptor  (%d bytes)\n", len(rd))
		for i := 0; i < len(rd); i += 16 {
			e := min(i+16, len(rd))
			fmt.Printf("  %04x  %-48s\n", i, winhid.HexSpaced(rd[i:e]))
		}
	}
}

func cmdRead(args []string) {
	var s selector
	s.mi, s.up, s.us = -1, -1, -1
	fs := flag.NewFlagSet("read", flag.ExitOnError)
	s.addFlags(fs)
	fs.Parse(args)
	d, err := s.pickOne()
	must(err)
	h, err := winhid.Open(d)
	must(err)
	defer h.Close()
	if !h.RW() {
		must(errors.New("collection is protected (keyboard/mouse): read is not allowed"))
	}
	fmt.Printf("listening on %s (timeout %s)...\n", d.Path, s.timeout)
	start := time.Now()
	for i := 0; s.count == 0 || i < s.count; i++ {
		b, err := h.Read(s.timeout)
		if errors.Is(err, winhid.ErrTimeout) {
			fmt.Println("-- timeout --")
			break
		}
		must(err)
		fmt.Printf("%8.3fs  len=%-3d  %s\n", time.Since(start).Seconds(), len(b), winhid.HexSpaced(b))
	}
}

func cmdWrite(args []string) {
	var s selector
	s.mi, s.up, s.us = -1, -1, -1
	fs := flag.NewFlagSet("write", flag.ExitOnError)
	s.addFlags(fs)
	var hex string
	fs.StringVar(&hex, "bytes", "", "output report bytes (hex), first byte = report ID")
	readBack := fs.Bool("r", true, "wait for an input report after writing")
	fs.Parse(args)
	d, err := s.pickOne()
	must(err)
	b, err := parseBytes(hex)
	must(err)
	h, err := winhid.Open(d)
	must(err)
	defer h.Close()
	fmt.Printf("-> write len=%d  %s\n", len(b), winhid.HexSpaced(b))
	must(h.Write(b))
	if *readBack {
		rb, err := h.Read(s.timeout)
		if errors.Is(err, winhid.ErrTimeout) {
			fmt.Println("<- no input report within timeout")
		} else {
			must(err)
			fmt.Printf("<- read  len=%d  %s\n", len(rb), winhid.HexSpaced(rb))
		}
	}
}

func cmdGui(args []string) {
	fs := flag.NewFlagSet("gui", flag.ExitOnError)
	fs.Parse(args)
	must(nativeui.Run())
}

func cmdRestartOwned(args []string) {
	fs := flag.NewFlagSet("restart-owned", flag.ExitOnError)
	fs.Parse(args)
	if fs.NArg() != 1 {
		must(errors.New("usage: sfs restart-owned <instance-id>"))
	}
	logf := func(format string, a ...any) {
		line := fmt.Sprintf(format, a...)
		fmt.Println(line)
		p, _ := os.UserCacheDir()
		f, ferr := os.OpenFile(p+`\sfs-restart.log`, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if ferr == nil {
			fmt.Fprintf(f, "%s %s\n", time.Now().Format("15:04:05"), line)
			f.Close()
		}
	}
	logf("restart-owned %q elevated=%v", fs.Arg(0), winhid.IsElevated())
	id, err := winhid.RestartDevice(fs.Arg(0))
	if err != nil {
		logf("error: %v", err)
		os.Exit(1)
	}
	logf("restarted %s", id)
}

func cmdWatch(args []string) {
	fs := flag.NewFlagSet("watch", flag.ExitOnError)
	fs.Parse(args)
	quit := make(chan struct{})
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	go func() { <-sig; close(quit) }()
	fmt.Println("watching the keyboard (press the pedal, Ctrl+C to stop)...")
	must(winhid.WatchKeys(func(ev winhid.KeyEvent) bool {
		dir := "down"
		if ev.Up {
			dir = "up  "
		}
		fmt.Printf("%s  vk=0x%02X %-12s scancode=0x%02X%s\n", dir, ev.VK, vkName(ev.VK), ev.ScanCode,
			map[bool]string{true: " (injected)"}[ev.Injected])
		return false
	}, quit))
}

func cmdRestart(args []string) {
	var s selector
	s.mi, s.up, s.us = -1, -1, -1
	fs := flag.NewFlagSet("restart", flag.ExitOnError)
	s.addFlags(fs)
	fs.Parse(args)
	d, err := s.pickOne()
	must(err)
	id, err := winhid.RestartDevice(d.InstanceID)
	if err != nil && !winhid.IsElevated() {
		fmt.Println("administrator rights are required; asking for elevation...")
		code, e := winhid.RunElevated([]string{"restart-owned", d.InstanceID})
		must(e)
		if code != 0 {
			must(fmt.Errorf("elevated restart failed (exit code %d)", code))
		}
		fmt.Println("device restarted:", d.InstanceID)
		return
	}
	must(err)
	fmt.Println("device restarted:", id)
}

func cmdGetfeat(args []string) {
	var s selector
	s.mi, s.up, s.us = -1, -1, -1
	fs := flag.NewFlagSet("getfeat", flag.ExitOnError)
	s.addFlags(fs)
	var rid int
	fs.IntVar(&rid, "id", 0, "report id (decimal)")
	fs.Parse(args)
	d, err := s.pickOne()
	must(err)
	h, err := winhid.Open(d)
	must(err)
	defer h.Close()
	b, err := h.GetFeature(byte(rid))
	must(err)
	fmt.Printf("feature id=%d len=%d  %s\n", rid, len(b), winhid.HexSpaced(b))
}

func cmdSetfeat(args []string) {
	var s selector
	s.mi, s.up, s.us = -1, -1, -1
	fs := flag.NewFlagSet("setfeat", flag.ExitOnError)
	s.addFlags(fs)
	var hex string
	fs.StringVar(&hex, "bytes", "", "feature report bytes (hex), first byte = report ID")
	readBack := fs.Bool("r", true, "wait for an input report after writing")
	fs.Parse(args)
	d, err := s.pickOne()
	must(err)
	b, err := parseBytes(hex)
	must(err)
	h, err := winhid.Open(d)
	must(err)
	defer h.Close()
	fmt.Printf("-> setfeature len=%d  %s\n", len(b), winhid.HexSpaced(b))
	must(h.SetFeature(b))
	if *readBack {
		rb, err := h.Read(s.timeout)
		if errors.Is(err, winhid.ErrTimeout) {
			fmt.Println("<- no input report within timeout")
		} else {
			must(err)
			fmt.Printf("<- read  len=%d  %s\n", len(rb), winhid.HexSpaced(rb))
		}
	}
}

func cmdUsb(args []string) {
	var s selector
	s.mi, s.up, s.us = -1, -1, -1
	fs := flag.NewFlagSet("usb", flag.ExitOnError)
	s.addFlags(fs)
	fs.Parse(args)
	dev, err := usbdesc.Find(s.vid, s.pid)
	must(err)
	fmt.Print(dev.Summary())
	if len(dev.ConfigDesc) > 0 {
		fmt.Printf("ConfigDescriptor (%d bytes)\n", len(dev.ConfigDesc))
		hexdump(dev.ConfigDesc)
	}
	for _, ifc := range dev.Interfaces {
		if rd, ok := dev.ReportDescriptors[ifc.Number]; ok {
			fmt.Printf("ReportDescriptor interface %d (%d bytes)\n", ifc.Number, len(rd))
			hexdump(rd)
		}
	}
}

var vkNames = map[uint16]string{
	0x08: "backspace", 0x09: "tab", 0x0D: "enter", 0x10: "shift", 0x11: "ctrl", 0x12: "alt",
	0x13: "pause", 0x14: "capslock", 0x1B: "esc", 0x20: "space", 0x21: "pageup", 0x22: "pagedown",
	0x23: "end", 0x24: "home", 0x25: "left", 0x26: "up", 0x27: "right", 0x28: "down",
	0x2C: "printscreen", 0x2D: "insert", 0x2E: "delete", 0x5B: "lwin", 0x5C: "rwin",
	0x5D: "apps", 0x90: "numlock", 0x91: "scrolllock", 0xA0: "lshift", 0xA1: "rshift",
	0xA2: "lctrl", 0xA3: "rctrl", 0xA4: "lalt", 0xA5: "ralt", 0x0C: "kp_5",
}

func vkName(vk uint16) string {
	if n, ok := vkNames[vk]; ok {
		return n
	}
	switch {
	case vk >= 0x30 && vk <= 0x39:
		return string(rune(vk))
	case vk >= 0x41 && vk <= 0x5A:
		return strings.ToLower(string(rune(vk)))
	case vk >= 0x60 && vk <= 0x69:
		return fmt.Sprintf("kp_%d", vk-0x60)
	case vk >= 0x70 && vk <= 0x87:
		return fmt.Sprintf("f%d", vk-0x6F)
	case vk >= 0xBA && vk <= 0xC0:
		return []string{"semicolon", "equal", "comma", "minus", "dot", "slash", "grave"}[vk-0xBA]
	case vk >= 0xDB && vk <= 0xDE:
		return []string{"lbracket", "backslash", "rbracket", "quote"}[vk-0xDB]
	}
	return "?"
}
