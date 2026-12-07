// Package hotkey turns press/release of a single key into tap, double-tap and
// long-press gestures.
package hotkey

import (
	"fmt"
	"sync"
	"time"
)

// Detector turns key press/release pairs of one key into tap, double-tap and
// long-press events.
type Detector struct {
	HoldMs     int
	DoubleMs   int
	OnTap      func()
	OnDouble   func()
	OnHold     func() // fires once when the hold threshold is crossed
	OnHoldDown func() // fires at the hold threshold (for "press and hold" actions)
	OnHoldUp   func() // fires when the key is released after a hold
	Verbose    bool

	mu       sync.Mutex
	downAt   time.Time
	isDown   bool
	tapTimer *time.Timer
	tapCount int
	holdDone bool
}

// KeyDown reports that the watched key was pressed.
func (d *Detector) KeyDown() {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := time.Now()
	if d.isDown {
		return
	}
	d.isDown = true
	d.downAt = now
	d.holdDone = false
	if (d.OnHold == nil && d.OnHoldDown == nil) || d.HoldMs <= 0 {
		return
	}
	time.AfterFunc(time.Duration(d.HoldMs)*time.Millisecond, func() {
		d.mu.Lock()
		if !d.isDown || !d.downAt.Equal(now) {
			d.mu.Unlock()
			return
		}
		d.holdDone = true
		d.mu.Unlock()
		if d.Verbose {
			fmt.Printf("hold (>%d ms)\n", d.HoldMs)
		}
		if d.OnHold != nil {
			d.OnHold()
		}
		if d.OnHoldDown != nil {
			d.OnHoldDown()
		}
	})
}

// KeyUp reports that the watched key was released.
func (d *Detector) KeyUp() {
	d.mu.Lock()
	held := time.Since(d.downAt)
	holdFired := d.holdDone
	d.isDown = false
	d.holdDone = false
	d.tapCount++
	count := d.tapCount
	if d.tapTimer != nil {
		d.tapTimer.Stop()
		d.tapTimer = nil
	}
	d.mu.Unlock()

	if holdFired {
		d.tapCount = 0
		if d.OnHoldUp != nil {
			if d.Verbose {
				fmt.Println("hold released")
			}
			d.OnHoldUp()
		}
		return
	}
	if d.Verbose {
		fmt.Printf("release after %d ms\n", held.Milliseconds())
	}

	if count >= 2 && d.OnDouble != nil && d.DoubleMs > 0 {
		d.mu.Lock()
		d.tapCount = 0
		d.mu.Unlock()
		if d.Verbose {
			fmt.Println("double tap")
		}
		d.OnDouble()
		return
	}
	if d.OnDouble == nil || d.DoubleMs <= 0 {
		d.mu.Lock()
		d.tapCount = 0
		d.mu.Unlock()
		if d.OnTap != nil {
			d.OnTap()
		}
		return
	}
	// wait for a possible second tap
	d.mu.Lock()
	d.tapTimer = time.AfterFunc(time.Duration(d.DoubleMs)*time.Millisecond, func() {
		d.mu.Lock()
		d.tapCount = 0
		d.tapTimer = nil
		d.mu.Unlock()
		if d.Verbose {
			fmt.Println("tap")
		}
		if d.OnTap != nil {
			d.OnTap()
		}
	})
	d.mu.Unlock()
}
