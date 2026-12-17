package main

import (
	"context"
	"log"
	"sync"
	"time"
)

// maxClipboardBytes is the largest clipboard text sent either way.
const maxClipboardBytes = 1 << 20

// Clipboard is the computer's text clipboard.
type Clipboard interface {
	// Seq changes every time the clipboard content changes.
	Seq() uint32
	ReadText() (string, error)
	WriteText(s string) error
}

// systemClipboard is the real clipboard on Windows and an in-memory one elsewhere.
var systemClipboard Clipboard = newSystemClipboard()

// clipboardSync forwards clipboard changes to the viewer and writes text from
// the viewer, without echoing the viewer's own text back.
type clipboardSync struct {
	cb   Clipboard
	send func(text string)

	mu   sync.Mutex
	last string // last text sent to or received from the viewer
}

func newClipboardSync(cb Clipboard, send func(string)) *clipboardSync {
	return &clipboardSync{cb: cb, send: send}
}

// Watch polls the clipboard until ctx is done. Only changes made after the
// viewer connected are sent, so old clipboard content is not leaked.
func (c *clipboardSync) Watch(ctx context.Context, every time.Duration) {
	seq := c.cb.Seq()
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		now := c.cb.Seq()
		if now == seq {
			continue
		}
		seq = now
		text, err := c.cb.ReadText()
		if err != nil || text == "" || len(text) > maxClipboardBytes {
			continue // not text (an image or files), busy, or too large
		}
		c.mu.Lock()
		same := text == c.last
		c.last = text
		c.mu.Unlock()
		if !same {
			c.send(text)
		}
	}
}

// Write puts text from the viewer on the computer's clipboard.
func (c *clipboardSync) Write(text string) error {
	if len(text) > maxClipboardBytes {
		return errTooLarge
	}
	c.mu.Lock()
	c.last = text
	c.mu.Unlock()
	err := c.cb.WriteText(text)
	if err != nil {
		log.Printf("clipboard: %v", err)
	}
	return err
}

// memoryClipboard stands in for the system clipboard on systems other than
// Windows, so the host runs and can be tested on Linux.
type memoryClipboard struct {
	mu   sync.Mutex
	seq  uint32
	text string
}

func (m *memoryClipboard) Seq() uint32 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.seq
}

func (m *memoryClipboard) ReadText() (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.text, nil
}

func (m *memoryClipboard) WriteText(s string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.text = s
	m.seq++
	return nil
}
