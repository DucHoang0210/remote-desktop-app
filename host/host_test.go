package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	mqttserver "github.com/mochi-mqtt/server/v2"
	"github.com/mochi-mqtt/server/v2/hooks/auth"
	"github.com/mochi-mqtt/server/v2/listeners"
	"github.com/pion/webrtc/v4"
)

func TestSealOpen(t *testing.T) {
	key, err := deriveKey("123456789", "secret-pass")
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := seal(key, []byte("hello"))
	if err != nil {
		t.Fatal(err)
	}
	plain, err := open(key, sealed)
	if err != nil || string(plain) != "hello" {
		t.Fatalf("open: %q, %v", plain, err)
	}
	other, _ := deriveKey("123456789", "wrong-pass")
	if _, err := open(other, sealed); err == nil {
		t.Fatal("wrong password must not decrypt")
	}
}

func TestReplayGuard(t *testing.T) {
	var g replayGuard
	now := time.Now().UnixMilli()
	if !g.check("n1", now) {
		t.Fatal("fresh message rejected")
	}
	if g.check("n1", now) {
		t.Fatal("repeated message accepted")
	}
	if g.check("n2", now-int64(5*time.Minute/time.Millisecond)) {
		t.Fatal("old message accepted")
	}
}

// recordingInput remembers injected events so tests can check them.
type recordingInput struct {
	mu     sync.Mutex
	events []string
}

func (r *recordingInput) add(s string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, s)
	return nil
}
func (r *recordingInput) MoveAbs(x, y float64) error {
	return r.add(fmt.Sprintf("move %.2f %.2f", x, y))
}
func (r *recordingInput) Button(b int, down bool) error {
	return r.add(fmt.Sprintf("button %d %v", b, down))
}
func (r *recordingInput) Wheel(dx, dy int) error { return r.add(fmt.Sprintf("wheel %d %d", dx, dy)) }
func (r *recordingInput) Key(vk int, down bool) error {
	return r.add(fmt.Sprintf("key %d %v", vk, down))
}
func (r *recordingInput) Text(s string) error { return r.add("text " + s) }
func (r *recordingInput) all() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return strings.Join(r.events, "\n")
}

func testSessions(t *testing.T, rec *recordingInput) *SessionManager {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	cfg := CaptureConfig{FFmpeg: "ffmpeg", Source: "test", Encoder: "auto", FPS: 30, BitrateKbps: 2000}
	enc, err := resolveEncoder(cfg)
	if err != nil {
		t.Fatal(err)
	}
	sm := NewSessionManager(cfg, enc, nil, NewInputInjector(rec))
	sm.FilesDir = t.TempDir()
	return sm
}

// TestLANSignaling connects a Go WebRTC viewer over the local HTTP API,
// checks that H.264 video arrives and that input reaches the backend.
func TestLANSignaling(t *testing.T) {
	rec := &recordingInput{}
	srv := httptest.NewServer(newServer(testSessions(t, rec), "password1"))
	defer srv.Close()

	post := func(password string, msg SignalMsg) (int, SignalMsg) {
		body, _ := json.Marshal(lanRequest{Password: password, Msg: msg})
		res, err := http.Post(srv.URL+"/api/signal", "application/json", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var reply SignalMsg
		_ = json.NewDecoder(res.Body).Decode(&reply)
		return res.StatusCode, reply
	}

	if code, _ := post("wrong", SignalMsg{Type: "hello", SID: "session-1"}); code != http.StatusUnauthorized {
		t.Fatalf("wrong password: status %d", code)
	}

	_, offer := post("password1", SignalMsg{Type: "hello", SID: "session-1"})
	if offer.Type != "offer" {
		t.Fatalf("expected offer, got %+v", offer)
	}

	pc, err := webrtc.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	video := make(chan string, 1)
	pc.OnTrack(func(track *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		for i := 0; i < 50; i++ {
			if _, _, err := track.ReadRTP(); err != nil {
				return
			}
		}
		video <- track.Codec().MimeType
	})
	inputOpen := make(chan *webrtc.DataChannel, 1)
	pc.OnDataChannel(func(dc *webrtc.DataChannel) {
		if dc.Label() == "input" {
			dc.OnOpen(func() { inputOpen <- dc })
		}
	})

	if err := pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: offer.SDP}); err != nil {
		t.Fatal(err)
	}
	answer, _ := pc.CreateAnswer(nil)
	gathered := webrtc.GatheringCompletePromise(pc)
	_ = pc.SetLocalDescription(answer)
	<-gathered
	if _, ok := post("password1", SignalMsg{Type: "answer", SID: "session-1", SDP: pc.LocalDescription().SDP}); ok.Type != "ok" {
		t.Fatalf("answer: %+v", ok)
	}

	select {
	case mime := <-video:
		if mime != webrtc.MimeTypeH264 {
			t.Fatalf("codec %s", mime)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("no video")
	}
	select {
	case dc := <-inputOpen:
		_ = dc.SendText(`{"t":"button","b":0,"d":true}`)
		_ = dc.SendText(`{"t":"text","s":"xin chào"}`)
	case <-time.After(10 * time.Second):
		t.Fatal("input channel did not open")
	}
	waitFor(t, func() bool { return strings.Contains(rec.all(), "text xin chào") })
	pc.Close()
	// The button held by the viewer is released when it goes away.
	waitFor(t, func() bool { return strings.Contains(rec.all(), "button 0 false") })
}

// TestBrowserEndToEnd runs the real web client in headless Chrome against the
// host, through a local MQTT broker (Internet mode) and over HTTP (LAN mode).
// It needs node, Google Chrome and puppeteer-core (npm install in e2e/).
func TestBrowserEndToEnd(t *testing.T) {
	if _, err := os.Stat("e2e/node_modules/puppeteer-core"); err != nil {
		t.Skip("run `npm install` in host/e2e to enable the browser test")
	}
	rec := &recordingInput{}
	sessions := testSessions(t, rec)

	// Local MQTT broker with a WebSocket listener, standing in for the public relay.
	wsPort := freePort(t)
	broker := mqttserver.New(&mqttserver.Options{InlineClient: true})
	_ = broker.AddHook(new(auth.AllowHook), nil)
	if err := broker.AddListener(listeners.NewWebsocket(listeners.Config{ID: "ws", Address: fmt.Sprintf("127.0.0.1:%d", wsPort)})); err != nil {
		t.Fatal(err)
	}
	go broker.Serve()
	defer broker.Close()
	brokerURL := fmt.Sprintf("ws://127.0.0.1:%d/mqtt", wsPort)

	cfg := &Config{ID: "123456789", Password: "e2e-password", Broker: brokerURL}
	remote, err := StartRemoteSignaling(cfg, sessions)
	if err != nil {
		t.Fatal(err)
	}
	defer remote.Close()

	srv := httptest.NewServer(newServer(sessions, cfg.Password))
	defer srv.Close()
	// Use localhost so the page is a secure context (needed for WebCrypto).
	pageURL := strings.Replace(srv.URL, "127.0.0.1", "localhost", 1)

	// Put text on the computer's clipboard once the phone has typed (see browser.mjs).
	go func() {
		deadline := time.Now().Add(60 * time.Second)
		for !strings.Contains(rec.all(), "key 13 true") && time.Now().Before(deadline) {
			time.Sleep(50 * time.Millisecond)
		}
		time.Sleep(500 * time.Millisecond)
		_ = systemClipboard.WriteText("chữ từ máy tính")
	}()

	script, _ := filepath.Abs("e2e/browser.mjs")
	cmd := exec.Command("node", script, pageURL, brokerURL, cfg.ID, cfg.Password, srv.Listener.Addr().String())
	out, err := cmd.CombinedOutput()
	t.Logf("browser output:\n%s", out)
	if err != nil {
		t.Fatalf("browser test failed: %v", err)
	}
	if text, _ := systemClipboard.ReadText(); text != "chữ từ điện thoại" {
		t.Errorf("computer clipboard is %q", text)
	}
	events := rec.all()
	for _, want := range []string{"button 0 true", "button 0 false", "button 2 true", "text Việt", "key 13 true", "wheel"} {
		if !strings.Contains(events, want) {
			t.Errorf("missing input %q in:\n%s", want, events)
		}
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func freePort(t *testing.T) int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}
