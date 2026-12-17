package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pion/rtp"
	"github.com/pion/webrtc/v4"
)

func TestRTPRewriter(t *testing.T) {
	var rw rtpRewriter
	out := func(seq uint16, ts uint32) (uint16, uint32) {
		p := rtp.Packet{Header: rtp.Header{SequenceNumber: seq, Timestamp: ts}}
		rw.Rewrite(&p)
		return p.SequenceNumber, p.Timestamp
	}
	// The first run passes through unchanged, including wrap-around.
	if s, ts := out(65535, 1000); s != 65535 || ts != 1000 {
		t.Fatalf("first packet changed: %d %d", s, ts)
	}
	if s, _ := out(0, 4000); s != 0 {
		t.Fatalf("wrap: %d", s)
	}
	// A new ffmpeg run starts at random values: it must continue the old ones.
	rw.Restart(3000)
	if s, ts := out(12345, 777777); s != 1 || ts != 7000 {
		t.Fatalf("after restart: %d %d, want 1 7000", s, ts)
	}
	if s, ts := out(12346, 777777+1500); s != 2 || ts != 8500 {
		t.Fatalf("second packet after restart: %d %d", s, ts)
	}
}

func TestSanitizeFileName(t *testing.T) {
	cases := map[string]string{
		"ảnh đẹp.jpg":         "ảnh đẹp.jpg",
		`..\..\Windows\x.dll`: "x.dll",
		"../../etc/passwd":    "passwd",
		"a:b*c?.txt":          "a_b_c_.txt",
		"CON.txt":             "file_CON.txt",
		"...":                 "file_",
		"":                    "file_",
		" name. ":             "name",
	}
	for in, want := range cases {
		if got := sanitizeFileName(in); got != want {
			t.Errorf("sanitizeFileName(%q) = %q, want %q", in, got, want)
		}
	}
	long := strings.Repeat("a", 300) + ".pdf"
	if got := sanitizeFileName(long); len([]rune(got)) != 150 || !strings.HasSuffix(got, ".pdf") {
		t.Errorf("long name: %q", got)
	}
}

func TestFileReceiver(t *testing.T) {
	dir := t.TempDir()
	f := NewFileReceiver(dir)
	send := func(id, name string, chunks ...string) *FileMsg {
		size := 0
		for _, c := range chunks {
			size += len(c)
		}
		start, _ := json.Marshal(FileMsg{T: "start", ID: id, Name: name, Size: int64(size)})
		if r := f.HandleText(start); r != nil {
			return r
		}
		for _, c := range chunks {
			if r := f.HandleChunk([]byte(c)); r != nil {
				return r
			}
		}
		return f.HandleText([]byte(`{"t":"end","id":"` + id + `"}`))
	}

	r := send("1", "../note.txt", "xin ", "chào")
	if r.T != "ok" || r.Name != "note.txt" || filepath.Dir(r.Path) != dir {
		t.Fatalf("first file: %+v", r)
	}
	if data, _ := os.ReadFile(r.Path); string(data) != "xin chào" {
		t.Fatalf("content %q", data)
	}
	// Same name again: kept side by side, not replaced.
	if r := send("2", "note.txt", "second"); r.T != "ok" || r.Name != "note (1).txt" {
		t.Fatalf("duplicate: %+v", r)
	}

	// More data than announced is refused and nothing is left behind.
	start, _ := json.Marshal(FileMsg{T: "start", ID: "3", Name: "big.bin", Size: 2})
	f.HandleText(start)
	if r := f.HandleChunk([]byte("too much")); r == nil || r.T != "error" {
		t.Fatalf("overflow accepted: %+v", r)
	}
	if r := f.HandleText([]byte(`{"t":"end","id":"3"}`)); r != nil {
		t.Fatalf("failed transfer reported twice: %+v", r)
	}

	// Too large.
	start, _ = json.Marshal(FileMsg{T: "start", ID: "4", Name: "huge.iso", Size: 5 << 30})
	if r := f.HandleText(start); r == nil || r.T != "error" {
		t.Fatal("5 GB file accepted")
	}

	// Disconnect in the middle: the partial file is deleted.
	start, _ = json.Marshal(FileMsg{T: "start", ID: "5", Name: "cut.bin", Size: 10})
	f.HandleText(start)
	f.HandleChunk([]byte("12345"))
	f.Abort()

	entries, _ := os.ReadDir(dir)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if strings.Join(names, ",") != "note (1).txt,note.txt" {
		t.Fatalf("files left in folder: %v", names)
	}
}

func TestClipboardSyncNoEcho(t *testing.T) {
	cb := &memoryClipboard{}
	var mu sync.Mutex
	var sent []string
	c := newClipboardSync(cb, func(s string) { mu.Lock(); sent = append(sent, s); mu.Unlock() })
	ctx, cancel := contextWithTimeout(5 * time.Second)
	defer cancel()
	go c.Watch(ctx, 10*time.Millisecond)
	time.Sleep(30 * time.Millisecond)

	_ = c.Write("from phone") // must not come back to the phone
	time.Sleep(50 * time.Millisecond)
	_ = cb.WriteText("from computer")
	waitFor(t, func() bool { mu.Lock(); defer mu.Unlock(); return len(sent) > 0 })
	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if strings.Join(sent, "|") != "from computer" {
		t.Fatalf("sent %q", sent)
	}
}

// goViewer is a minimal WebRTC viewer written in Go, for testing the host.
type goViewer struct {
	pc       *webrtc.PeerConnection
	channels chan *webrtc.DataChannel
	control  chan ControlMsg
	files    chan FileMsg

	mu   sync.Mutex
	seqs []uint16
}

func connectGoViewer(t *testing.T, sm *SessionManager, sid string) *goViewer {
	t.Helper()
	offer := sm.Handle(SignalMsg{Type: "hello", SID: sid})
	if offer.Type != "offer" {
		t.Fatalf("hello: %+v", offer)
	}
	pc, err := webrtc.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pc.Close() })
	v := &goViewer{pc: pc, channels: make(chan *webrtc.DataChannel, 3),
		control: make(chan ControlMsg, 100), files: make(chan FileMsg, 10)}
	pc.OnTrack(func(track *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		for {
			p, _, err := track.ReadRTP()
			if err != nil {
				return
			}
			v.mu.Lock()
			v.seqs = append(v.seqs, p.SequenceNumber)
			v.mu.Unlock()
		}
	})
	pc.OnDataChannel(func(dc *webrtc.DataChannel) {
		dc.OnOpen(func() { v.channels <- dc })
		dc.OnMessage(func(msg webrtc.DataChannelMessage) {
			switch dc.Label() {
			case "control":
				var m ControlMsg
				_ = json.Unmarshal(msg.Data, &m)
				v.control <- m
			case "file":
				var m FileMsg
				_ = json.Unmarshal(msg.Data, &m)
				v.files <- m
			}
		})
	})
	if err := pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: offer.SDP}); err != nil {
		t.Fatal(err)
	}
	answer, _ := pc.CreateAnswer(nil)
	gathered := webrtc.GatheringCompletePromise(pc)
	_ = pc.SetLocalDescription(answer)
	<-gathered
	if ok := sm.Handle(SignalMsg{Type: "answer", SID: sid, SDP: pc.LocalDescription().SDP}); ok.Type != "ok" {
		t.Fatalf("answer: %+v", ok)
	}
	return v
}

func (v *goViewer) channel(t *testing.T, label string) *webrtc.DataChannel {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		select {
		case dc := <-v.channels:
			if dc.Label() == label {
				return dc
			}
			v.channels <- dc
			time.Sleep(10 * time.Millisecond)
		case <-deadline:
			t.Fatalf("channel %s did not open", label)
		}
	}
}

func (v *goViewer) nextControl(t *testing.T, typ string) ControlMsg {
	t.Helper()
	for {
		select {
		case m := <-v.control:
			if m.T == typ {
				return m
			}
		case <-time.After(15 * time.Second):
			t.Fatalf("no %s message", typ)
		}
	}
}

func (v *goViewer) packets() []uint16 {
	v.mu.Lock()
	defer v.mu.Unlock()
	return append([]uint16(nil), v.seqs...)
}

// TestControlChannel changes quality while connected and checks that video
// keeps flowing with continuous sequence numbers, then syncs the clipboard
// both ways and sends a file.
func TestControlChannel(t *testing.T) {
	sm := testSessions(t, &recordingInput{})
	v := connectGoViewer(t, sm, "control-test")
	ctl := v.channel(t, "control")
	info := v.nextControl(t, "info")
	if info.FPS != 30 || info.Kbps != 2000 || len(info.Monitors) != 1 {
		t.Fatalf("info: %+v", info)
	}
	waitFor(t, func() bool { return len(v.packets()) > 50 })

	// Quality change: same connection, new settings, video continues.
	before := len(v.packets())
	_ = ctl.SendText(`{"t":"quality","fps":15,"kbps":800}`)
	info = v.nextControl(t, "info")
	if info.FPS != 15 || info.Kbps != 800 {
		t.Fatalf("info after change: %+v", info)
	}
	waitFor(t, func() bool { return len(v.packets()) > before+100 })
	seqs := v.packets()
	for i := 1; i < len(seqs); i++ {
		if d := int16(seqs[i] - seqs[i-1]); d < -50 || d > 50 {
			t.Fatalf("sequence jump %d -> %d at packet %d", seqs[i-1], seqs[i], i)
		}
	}

	// A monitor that doesn't exist is refused, the connection stays.
	_ = ctl.SendText(`{"t":"monitor","i":7}`)
	if m := v.nextControl(t, "error"); m.Message == "" {
		t.Fatal("empty error")
	}

	// Clipboard: computer -> phone and phone -> computer.
	_ = systemClipboard.WriteText("mã OTP 123456")
	if m := v.nextControl(t, "clip"); m.S != "mã OTP 123456" {
		t.Fatalf("clip to phone: %q", m.S)
	}
	_ = ctl.SendText(`{"t":"clip","s":"từ điện thoại"}`)
	waitFor(t, func() bool { s, _ := systemClipboard.ReadText(); return s == "từ điện thoại" })

	// File upload in several chunks.
	fc := v.channel(t, "file")
	data := bytes.Repeat([]byte("0123456789abcdef"), 20000) // 320 KB
	_ = fc.SendText(`{"t":"start","id":"f1","name":"ảnh.jpg","size":320000}`)
	for i := 0; i < len(data); i += 64 << 10 {
		_ = fc.Send(data[i:min(i+64<<10, len(data))])
	}
	_ = fc.SendText(`{"t":"end","id":"f1"}`)
	select {
	case m := <-v.files:
		if m.T != "ok" {
			t.Fatalf("file: %+v", m)
		}
		got, _ := os.ReadFile(m.Path)
		if !bytes.Equal(got, data) || filepath.Dir(m.Path) != sm.FilesDir {
			t.Fatalf("file content or folder wrong: %s", m.Path)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no file reply")
	}
}

func contextWithTimeout(d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), d)
}
