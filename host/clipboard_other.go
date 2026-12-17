//go:build !windows

package main

func newSystemClipboard() Clipboard { return &memoryClipboard{} }
