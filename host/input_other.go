//go:build !windows

package main

import (
	"log"
	"os/exec"
)

// On other systems input is only logged; this keeps the host runnable for
// development and tests on Linux or macOS.
type logInput struct{}

func newInputBackend(int) (InputBackend, error) { return logInput{}, nil }

func (logInput) MoveAbs(x, y float64) error { return nil }
func (logInput) Button(b int, down bool) error {
	log.Printf("input: button %d down=%v", b, down)
	return nil
}
func (logInput) Wheel(dx, dy int) error { log.Printf("input: wheel %d,%d", dx, dy); return nil }
func (logInput) Key(vk int, down bool) error {
	log.Printf("input: key %d down=%v", vk, down)
	return nil
}
func (logInput) Text(s string) error { log.Printf("input: text %q", s); return nil }
func hideWindow(*exec.Cmd)           {}

// listMonitors reports one monitor the size of the synthetic test picture.
func listMonitors() []MonitorInfo {
	return []MonitorInfo{{I: 0, W: 1280, H: 720, Primary: true}}
}
