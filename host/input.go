package main

import (
	"encoding/json"
	"fmt"
	"sync"
)

// InputEvent is one mouse or keyboard action sent by the viewer over the data channel.
//
//	{"t":"move","x":0.5,"y":0.5}   move the pointer; x and y go from 0 to 1 across the captured monitor
//	{"t":"button","b":0,"d":true}  press (d=true) or release a button: 0 left, 1 middle, 2 right
//	{"t":"wheel","dx":0,"dy":-120} scroll; 120 is one wheel notch, positive dy scrolls up
//	{"t":"key","vk":13,"d":true}   press or release a key by Windows virtual-key code
//	{"t":"text","s":"xin chào"}    type text (any language, including Vietnamese)
type InputEvent struct {
	T  string  `json:"t"`
	X  float64 `json:"x"`
	Y  float64 `json:"y"`
	B  int     `json:"b"`
	D  bool    `json:"d"`
	DX int     `json:"dx"`
	DY int     `json:"dy"`
	VK int     `json:"vk"`
	S  string  `json:"s"`
}

// InputBackend injects events into the operating system.
type InputBackend interface {
	MoveAbs(x, y float64) error // 0..1 within the captured monitor
	Button(button int, down bool) error
	Wheel(dx, dy int) error
	Key(vk int, down bool) error
	Text(s string) error
}

// MonitorInfo describes one monitor the viewer can choose.
type MonitorInfo struct {
	I       int  `json:"i"`
	W       int  `json:"w"`
	H       int  `json:"h"`
	Primary bool `json:"primary"`
}

// monitorSetter is implemented by backends whose pointer coordinates depend
// on which monitor is being captured.
type monitorSetter interface {
	SetMonitor(i int)
}

// InputInjector validates events and remembers what is held down, so that
// nothing stays stuck if the viewer disconnects in the middle of a drag.
type InputInjector struct {
	backend InputBackend

	mu      sync.Mutex
	buttons map[int]bool
	keys    map[int]bool
}

func NewInputInjector(backend InputBackend) *InputInjector {
	return &InputInjector{backend: backend}
}

func (in *InputInjector) HandleJSON(data []byte) error {
	var ev InputEvent
	if err := json.Unmarshal(data, &ev); err != nil {
		return err
	}
	return in.Handle(ev)
}

func (in *InputInjector) Handle(ev InputEvent) error {
	if in.backend == nil {
		return nil
	}
	in.mu.Lock()
	defer in.mu.Unlock()
	switch ev.T {
	case "move":
		return in.backend.MoveAbs(clamp01(ev.X), clamp01(ev.Y))
	case "button":
		if ev.B < 0 || ev.B > 2 {
			return fmt.Errorf("bad button %d", ev.B)
		}
		in.track(&in.buttons, ev.B, ev.D)
		return in.backend.Button(ev.B, ev.D)
	case "wheel":
		return in.backend.Wheel(clampInt(ev.DX, -1200, 1200), clampInt(ev.DY, -1200, 1200))
	case "key":
		if ev.VK <= 0 || ev.VK > 0xFE {
			return fmt.Errorf("bad key %d", ev.VK)
		}
		in.track(&in.keys, ev.VK, ev.D)
		return in.backend.Key(ev.VK, ev.D)
	case "text":
		if len(ev.S) > 4096 {
			return fmt.Errorf("text too long")
		}
		return in.backend.Text(ev.S)
	default:
		return fmt.Errorf("unknown input event %q", ev.T)
	}
}

// SetMonitor switches pointer coordinates to another monitor.
func (in *InputInjector) SetMonitor(i int) {
	in.mu.Lock()
	defer in.mu.Unlock()
	if ms, ok := in.backend.(monitorSetter); ok {
		ms.SetMonitor(i)
	}
}

// ReleaseAll lets go of every button and key the viewer left pressed.
func (in *InputInjector) ReleaseAll() {
	if in.backend == nil {
		return
	}
	in.mu.Lock()
	defer in.mu.Unlock()
	for b := range in.buttons {
		_ = in.backend.Button(b, false)
	}
	for k := range in.keys {
		_ = in.backend.Key(k, false)
	}
	in.buttons, in.keys = nil, nil
}

func (in *InputInjector) track(set *map[int]bool, code int, down bool) {
	if *set == nil {
		*set = map[int]bool{}
	}
	if down {
		(*set)[code] = true
	} else {
		delete(*set, code)
	}
}

func clamp01(v float64) float64 {
	if v != v || v < 0 { // NaN or negative
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func clampInt(v, lo, hi int) int {
	return min(max(v, lo), hi)
}
