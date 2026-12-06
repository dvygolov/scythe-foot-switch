package hotkey

import (
	"sync/atomic"
	"testing"
	"time"
)

func newDetector(holdMs, doubleMs int) (*Detector, *int32, *int32, *int32) {
	var taps, doubles, holds int32
	d := &Detector{
		HoldMs:   holdMs,
		DoubleMs: doubleMs,
		OnTap:    func() { atomic.AddInt32(&taps, 1) },
		OnDouble: func() { atomic.AddInt32(&doubles, 1) },
		OnHold:   func() { atomic.AddInt32(&holds, 1) },
	}
	return d, &taps, &doubles, &holds
}

func press(d *Detector, hold time.Duration) {
	d.KeyDown()
	time.Sleep(hold)
	d.KeyUp()
}

func TestTap(t *testing.T) {
	d, taps, doubles, holds := newDetector(300, 120)
	press(d, 10*time.Millisecond)
	time.Sleep(250 * time.Millisecond)
	if got := atomic.LoadInt32(taps); got != 1 {
		t.Fatalf("taps = %d, want 1", got)
	}
	if atomic.LoadInt32(doubles) != 0 || atomic.LoadInt32(holds) != 0 {
		t.Fatal("unexpected double/hold")
	}
}

func TestDoubleTap(t *testing.T) {
	d, taps, doubles, _ := newDetector(300, 200)
	press(d, 10*time.Millisecond)
	time.Sleep(60 * time.Millisecond)
	press(d, 10*time.Millisecond)
	time.Sleep(300 * time.Millisecond)
	if got := atomic.LoadInt32(doubles); got != 1 {
		t.Fatalf("doubles = %d, want 1", got)
	}
	if atomic.LoadInt32(taps) != 0 {
		t.Fatal("double tap must not also fire a single tap")
	}
}

func TestHold(t *testing.T) {
	d, taps, _, holds := newDetector(80, 200)
	press(d, 150*time.Millisecond)
	time.Sleep(250 * time.Millisecond)
	if got := atomic.LoadInt32(holds); got != 1 {
		t.Fatalf("holds = %d, want 1", got)
	}
	if atomic.LoadInt32(taps) != 0 {
		t.Fatal("a long press must not fire a tap")
	}
}
