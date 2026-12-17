package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode"
)

const maxFileBytes = 4 << 30 // 4 GiB

var errTooLarge = errors.New("too large")

// FileMsg is a text message on the "file" data channel. See
// specs/001-v2-upgrade/contracts/datachannels.md.
type FileMsg struct {
	T       string `json:"t"`
	ID      string `json:"id"`
	Name    string `json:"name,omitempty"`
	Size    int64  `json:"size,omitempty"`
	Path    string `json:"path,omitempty"`
	Message string `json:"message,omitempty"`
}

// FileReceiver saves files sent by the viewer, one at a time, into dir.
// Data goes to a ".part" file that is renamed once every byte has arrived,
// so a cut connection never leaves a half file under the real name.
type FileReceiver struct {
	dir string

	mu       sync.Mutex
	cur      *os.File
	id, name string
	size     int64
	received int64
	failed   string // id of a transfer that failed; its remaining chunks are dropped
}

func NewFileReceiver(dir string) *FileReceiver { return &FileReceiver{dir: dir} }

// HandleText processes a start or end message and returns the reply, if any.
func (f *FileReceiver) HandleText(data []byte) *FileMsg {
	var m FileMsg
	if err := json.Unmarshal(data, &m); err != nil {
		return &FileMsg{T: "error", Message: "bad message"}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	switch m.T {
	case "start":
		return f.start(m)
	case "end":
		return f.end(m.ID)
	default:
		return &FileMsg{T: "error", ID: m.ID, Message: "unknown message " + m.T}
	}
}

func (f *FileReceiver) start(m FileMsg) *FileMsg {
	if f.cur != nil {
		f.abortLocked()
	}
	f.failed = ""
	fail := func(msg string) *FileMsg {
		f.failed = m.ID
		return &FileMsg{T: "error", ID: m.ID, Message: msg}
	}
	if m.Size < 0 || m.Size > maxFileBytes {
		return fail("file is larger than 4 GB")
	}
	name := sanitizeFileName(m.Name)
	if err := os.MkdirAll(f.dir, 0o755); err != nil {
		return fail(err.Error())
	}
	part, err := os.CreateTemp(f.dir, "."+name+".*.part")
	if err != nil {
		return fail(err.Error())
	}
	f.cur, f.id, f.name, f.size, f.received = part, m.ID, name, m.Size, 0
	return nil
}

// HandleChunk appends file data. It returns an error reply when the transfer fails.
func (f *FileReceiver) HandleChunk(data []byte) *FileMsg {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.cur == nil {
		if f.failed != "" {
			return nil // already reported
		}
		return &FileMsg{T: "error", Message: "data without a file"}
	}
	id := f.id
	if f.received+int64(len(data)) > f.size {
		f.abortLocked()
		f.failed = id
		return &FileMsg{T: "error", ID: id, Message: "more data than announced"}
	}
	if _, err := f.cur.Write(data); err != nil {
		f.abortLocked()
		f.failed = id
		return &FileMsg{T: "error", ID: id, Message: err.Error()}
	}
	f.received += int64(len(data))
	return nil
}

func (f *FileReceiver) end(id string) *FileMsg {
	if f.cur == nil || f.id != id {
		if f.failed == id {
			return nil // already reported
		}
		return &FileMsg{T: "error", ID: id, Message: "no file in progress"}
	}
	if f.received != f.size {
		f.abortLocked()
		return &FileMsg{T: "error", ID: id, Message: fmt.Sprintf("file incomplete (%d of %d bytes)", f.received, f.size)}
	}
	part := f.cur.Name()
	if err := f.cur.Close(); err != nil {
		f.cur = nil
		os.Remove(part)
		return &FileMsg{T: "error", ID: id, Message: err.Error()}
	}
	f.cur = nil
	dest, err := renameUnique(part, f.dir, f.name)
	if err != nil {
		os.Remove(part)
		return &FileMsg{T: "error", ID: id, Message: err.Error()}
	}
	return &FileMsg{T: "ok", ID: id, Name: filepath.Base(dest), Path: dest}
}

// Abort deletes a transfer in progress, for example when the viewer disconnects.
func (f *FileReceiver) Abort() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.abortLocked()
}

func (f *FileReceiver) abortLocked() {
	if f.cur == nil {
		return
	}
	name := f.cur.Name()
	f.cur.Close()
	os.Remove(name)
	f.cur = nil
}

// renameUnique moves part to dir/name, adding " (1)", " (2)"... instead of
// replacing a file that already exists.
func renameUnique(part, dir, name string) (string, error) {
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for i := 0; i < 1000; i++ {
		n := name
		if i > 0 {
			n = fmt.Sprintf("%s (%d)%s", base, i, ext)
		}
		dest := filepath.Join(dir, n)
		// os.Link fails if dest exists, so two transfers can't pick the same name.
		if err := os.Link(part, dest); err == nil {
			os.Remove(part)
			return dest, nil
		} else if !errors.Is(err, os.ErrExist) {
			// Some file systems have no hard links: fall back to a checked rename.
			if _, statErr := os.Stat(dest); errors.Is(statErr, os.ErrNotExist) {
				return dest, os.Rename(part, dest)
			}
		}
	}
	return "", errors.New("too many files with this name")
}

// windowsReserved are device names Windows does not allow as file names.
var windowsReserved = map[string]bool{"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true, "COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true, "LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true}

// sanitizeFileName keeps only the last path element and removes characters
// that are not allowed in Windows file names, so a file always stays in its folder.
func sanitizeFileName(name string) string {
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`<>:"|?*`, r) {
			return '_'
		}
		return r
	}, name)
	name = strings.Trim(name, " .")
	if r := []rune(name); len(r) > 150 {
		ext := filepath.Ext(name)
		if len([]rune(ext)) > 20 {
			ext = ""
		}
		name = string(r[:150-len([]rune(ext))]) + ext
	}
	stem := strings.ToUpper(strings.TrimSuffix(name, filepath.Ext(name)))
	if name == "" || windowsReserved[stem] {
		name = "file_" + name
	}
	return name
}

// defaultFilesDir is Downloads\RemoteDesktop in the user's home folder.
func defaultFilesDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return filepath.Join(home, "Downloads", "RemoteDesktop")
}
