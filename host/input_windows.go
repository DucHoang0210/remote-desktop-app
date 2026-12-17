//go:build windows

package main

import (
	"fmt"
	"os/exec"
	"sort"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32                            = windows.NewLazySystemDLL("user32.dll")
	procSendInput                     = user32.NewProc("SendInput")
	procGetSystemMetrics              = user32.NewProc("GetSystemMetrics")
	procEnumDisplayMonitors           = user32.NewProc("EnumDisplayMonitors")
	procGetMonitorInfoW               = user32.NewProc("GetMonitorInfoW")
	procMapVirtualKeyW                = user32.NewProc("MapVirtualKeyW")
	procSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
)

const (
	inputMouse    = 0
	inputKeyboard = 1

	mouseMove       = 0x0001
	mouseLeftDown   = 0x0002
	mouseLeftUp     = 0x0004
	mouseRightDown  = 0x0008
	mouseRightUp    = 0x0010
	mouseMiddleDown = 0x0020
	mouseMiddleUp   = 0x0040
	mouseWheel      = 0x0800
	mouseHWheel     = 0x1000
	mouseVirtualDsk = 0x4000
	mouseAbsolute   = 0x8000

	keyExtended = 0x0001
	keyUp       = 0x0002
	keyUnicode  = 0x0004

	smXVirtualScreen  = 76
	smYVirtualScreen  = 77
	smCXVirtualScreen = 78
	smCYVirtualScreen = 79
)

// INPUT structures as laid out by Windows on 64-bit (both are 40 bytes).
type mouseInput struct {
	typ       uint32
	_         uint32
	dx, dy    int32
	mouseData uint32
	flags     uint32
	time      uint32
	extra     uintptr
}

type keybdInput struct {
	typ   uint32
	_     uint32
	vk    uint16
	scan  uint16
	flags uint32
	time  uint32
	extra uintptr
	_     [8]byte
}

type rect struct{ left, top, right, bottom int32 }

type monitorInfo struct {
	size    uint32
	monitor rect
	work    rect
	flags   uint32
}

type windowsInput struct {
	monitor int
	rect    rect
	checked time.Time
}

func newInputBackend(monitor int) (InputBackend, error) {
	if unsafe.Sizeof(mouseInput{}) != 40 || unsafe.Sizeof(keybdInput{}) != 40 {
		return nil, fmt.Errorf("input injection needs 64-bit Windows")
	}
	// Work in real screen pixels even when Windows display scaling is not 100%.
	if procSetProcessDpiAwarenessContext.Find() == nil {
		procSetProcessDpiAwarenessContext.Call(^uintptr(3)) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 (-4)
	}
	return &windowsInput{monitor: monitor}, nil
}

type monitor struct {
	r       rect
	primary bool
}

// Windows allows a limited number of callbacks per process, so create it once.
var (
	enumMonitors []monitor
	enumCallback = syscall.NewCallback(func(h, hdc, lprc, lparam uintptr) uintptr {
		info := monitorInfo{size: uint32(unsafe.Sizeof(monitorInfo{}))}
		if r, _, _ := procGetMonitorInfoW.Call(h, uintptr(unsafe.Pointer(&info))); r != 0 {
			enumMonitors = append(enumMonitors, monitor{info.monitor, info.flags&1 != 0})
		}
		return 1
	})
)

var enumMu sync.Mutex

// monitorList returns the monitors with the primary one first, matching
// ffmpeg's ddagrab output numbering on typical setups.
func monitorList() []monitor {
	enumMu.Lock()
	defer enumMu.Unlock()
	enumMonitors = nil
	procEnumDisplayMonitors.Call(0, 0, enumCallback, 0)
	mons := append([]monitor(nil), enumMonitors...)
	sort.SliceStable(mons, func(i, j int) bool { return mons[i].primary && !mons[j].primary })
	return mons
}

// listMonitors describes the monitors for the viewer's monitor menu.
func listMonitors() []MonitorInfo {
	var out []MonitorInfo
	for i, m := range monitorList() {
		out = append(out, MonitorInfo{I: i, W: int(m.r.right - m.r.left), H: int(m.r.bottom - m.r.top), Primary: m.primary})
	}
	return out
}

// SetMonitor makes pointer coordinates refer to another monitor.
// Callers hold the injector's lock.
func (w *windowsInput) SetMonitor(i int) {
	w.monitor = i
	w.checked = time.Time{}
}

// monitorRect returns the captured monitor's position on the virtual desktop,
// refreshed every few seconds in case the display layout changes.
// Callers hold the injector's lock.
func (w *windowsInput) monitorRect() rect {
	if time.Since(w.checked) > 3*time.Second {
		mons := monitorList()
		if w.monitor >= 0 && w.monitor < len(mons) {
			w.rect = mons[w.monitor].r
		} else {
			w.rect = rect{0, 0, int32(metric(smCXVirtualScreen)), int32(metric(smCYVirtualScreen))}
		}
		w.checked = time.Now()
	}
	return w.rect
}

func metric(i int) int {
	r, _, _ := procGetSystemMetrics.Call(uintptr(i))
	return int(int32(r))
}

func (w *windowsInput) MoveAbs(x, y float64) error {
	m := w.monitorRect()
	px := float64(m.left) + x*float64(m.right-m.left-1)
	py := float64(m.top) + y*float64(m.bottom-m.top-1)
	vx, vy := float64(metric(smXVirtualScreen)), float64(metric(smYVirtualScreen))
	vw, vh := float64(metric(smCXVirtualScreen)), float64(metric(smCYVirtualScreen))
	if vw < 2 || vh < 2 {
		return fmt.Errorf("cannot read screen size")
	}
	ax := int32((px - vx) * 65535 / (vw - 1))
	ay := int32((py - vy) * 65535 / (vh - 1))
	return sendMouse(mouseInput{dx: ax, dy: ay, flags: mouseMove | mouseAbsolute | mouseVirtualDsk})
}

func (w *windowsInput) Button(b int, down bool) error {
	flags := map[int][2]uint32{
		0: {mouseLeftDown, mouseLeftUp},
		1: {mouseMiddleDown, mouseMiddleUp},
		2: {mouseRightDown, mouseRightUp},
	}[b]
	f := flags[1]
	if down {
		f = flags[0]
	}
	return sendMouse(mouseInput{flags: f})
}

func (w *windowsInput) Wheel(dx, dy int) error {
	if dy != 0 {
		if err := sendMouse(mouseInput{flags: mouseWheel, mouseData: uint32(int32(dy))}); err != nil {
			return err
		}
	}
	if dx != 0 {
		return sendMouse(mouseInput{flags: mouseHWheel, mouseData: uint32(int32(dx))})
	}
	return nil
}

// Keys that Windows expects with the "extended" flag (arrows, navigation keys, right-hand modifiers...).
var extendedKeys = map[int]bool{
	0x21: true, 0x22: true, 0x23: true, 0x24: true, // PgUp PgDn End Home
	0x25: true, 0x26: true, 0x27: true, 0x28: true, // arrows
	0x2D: true, 0x2E: true, // Insert Delete
	0x5B: true, 0x5C: true, 0x5D: true, // Win keys, Menu
	0x6F: true, 0x90: true, 0xA3: true, 0xA5: true, // Num /, NumLock, RCtrl, RAlt
	0x2C: true, // PrintScreen
}

func (w *windowsInput) Key(vk int, down bool) error {
	scan, _, _ := procMapVirtualKeyW.Call(uintptr(vk), 0)
	var flags uint32
	if extendedKeys[vk] {
		flags |= keyExtended
	}
	if !down {
		flags |= keyUp
	}
	return sendKeys([]keybdInput{{typ: inputKeyboard, vk: uint16(vk), scan: uint16(scan), flags: flags}})
}

func (w *windowsInput) Text(s string) error {
	var events []keybdInput
	for _, r := range s {
		if r == '\n' || r == '\r' {
			events = append(events,
				keybdInput{typ: inputKeyboard, vk: 0x0D},
				keybdInput{typ: inputKeyboard, vk: 0x0D, flags: keyUp})
			continue
		}
		for _, unit := range utf16.Encode([]rune{r}) {
			events = append(events,
				keybdInput{typ: inputKeyboard, scan: unit, flags: keyUnicode},
				keybdInput{typ: inputKeyboard, scan: unit, flags: keyUnicode | keyUp})
		}
	}
	return sendKeys(events)
}

func sendMouse(in mouseInput) error {
	in.typ = inputMouse
	n, _, err := procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
	if n != 1 {
		return fmt.Errorf("SendInput: %v", err)
	}
	return nil
}

func sendKeys(events []keybdInput) error {
	if len(events) == 0 {
		return nil
	}
	n, _, err := procSendInput.Call(uintptr(len(events)), uintptr(unsafe.Pointer(&events[0])), unsafe.Sizeof(events[0]))
	if int(n) != len(events) {
		return fmt.Errorf("SendInput: %v", err)
	}
	return nil
}

// hideWindow stops ffmpeg from opening its own console window.
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}
