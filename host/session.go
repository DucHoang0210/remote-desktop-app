package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/rtp"
	"github.com/pion/webrtc/v4"
)

var h264Codec = webrtc.RTPCodecCapability{
	MimeType:    webrtc.MimeTypeH264,
	ClockRate:   90000,
	SDPFmtpLine: "level-asymmetry-allowed=1;packetization-mode=1;profile-level-id=42e01f",
}

// SignalMsg is exchanged between viewer and host to set up a connection,
// over HTTP on the local network or through the MQTT broker over the Internet.
//
//	viewer -> host  {type:"hello"}                 start a session
//	host -> viewer  {type:"offer", sdp, iceServers}
//	viewer -> host  {type:"answer", sdp}
//	host -> viewer  {type:"ok"} or {type:"error", message}
type SignalMsg struct {
	Type       string             `json:"type"`
	SID        string             `json:"sid,omitempty"`
	SDP        string             `json:"sdp,omitempty"`
	ICEServers []webrtc.ICEServer `json:"iceServers,omitempty"`
	TS         int64              `json:"ts,omitempty"`
	Nonce      string             `json:"nonce,omitempty"`
	Message    string             `json:"message,omitempty"`
}

func errorMsg(sid string, err error) SignalMsg {
	return SignalMsg{Type: "error", SID: sid, Message: err.Error()}
}

// Session is one connected viewer: a WebRTC peer connection fed by one ffmpeg
// process, plus data channels for mouse and keyboard input ("input"),
// settings and clipboard ("control") and files sent by the viewer ("file").
type Session struct {
	sid    string
	m      *SessionManager
	pc     *webrtc.PeerConnection
	track  *webrtc.TrackLocalStaticRTP
	ctx    context.Context
	cancel context.CancelFunc
	once   sync.Once

	control *webrtc.DataChannel
	clip    *clipboardSync
	files   *FileReceiver

	// capMu serializes capture restarts. rw is only used by the forwarding
	// goroutine of the current capture; a restart waits for the old one to end.
	capMu   sync.Mutex
	cap     CaptureConfig  // settings of the running capture
	prevCfg *CaptureConfig // last settings that worked, to go back to if new ones fail
	capture *capture
	rw      rtpRewriter
}

// capture is one ffmpeg run feeding the session's video track.
type capture struct {
	cancel   context.CancelFunc
	done     chan struct{} // closed once ffmpeg and the forwarder have stopped
	packets  atomic.Int64
	stopping atomic.Bool
}

// stop ends the ffmpeg run on purpose and waits until it is gone.
func (c *capture) stop() {
	c.stopping.Store(true)
	c.cancel()
	<-c.done
}

// SessionManager allows one viewer at a time. A new viewer replaces the old one.
type SessionManager struct {
	// FilesDir is where files sent from the phone are saved.
	FilesDir string

	cfg        CaptureConfig
	encoder    string
	iceServers []webrtc.ICEServer
	input      *InputInjector

	mu      sync.Mutex
	current *Session
}

func NewSessionManager(cfg CaptureConfig, encoder string, iceServers []webrtc.ICEServer, input *InputInjector) *SessionManager {
	return &SessionManager{FilesDir: defaultFilesDir(), cfg: cfg, encoder: encoder, iceServers: iceServers, input: input}
}

// Handle processes one signaling message and returns the reply.
func (m *SessionManager) Handle(msg SignalMsg) SignalMsg {
	switch msg.Type {
	case "hello":
		return m.hello(msg.SID)
	case "answer":
		return m.answer(msg.SID, msg.SDP)
	default:
		return errorMsg(msg.SID, fmt.Errorf("unknown message type %q", msg.Type))
	}
}

func (m *SessionManager) hello(sid string) SignalMsg {
	if sid == "" {
		return errorMsg(sid, errors.New("missing session id"))
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.current != nil {
		log.Printf("new viewer connecting, closing previous session")
		// Tell the old viewer why, so it doesn't reconnect and push the new one out.
		if m.current.sendControl(ControlMsg{T: "bye", Message: "Một thiết bị khác vừa kết nối vào máy tính này."}) {
			time.Sleep(150 * time.Millisecond)
		}
		m.current.Close()
		m.current = nil
	}

	pc, err := webrtc.NewPeerConnection(webrtc.Configuration{ICEServers: m.iceServers})
	if err != nil {
		return errorMsg(sid, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &Session{sid: sid, m: m, pc: pc, ctx: ctx, cancel: cancel, cap: m.cfg, files: NewFileReceiver(m.FilesDir)}
	fail := func(err error) SignalMsg {
		s.Close()
		return errorMsg(sid, err)
	}

	s.track, err = webrtc.NewTrackLocalStaticRTP(h264Codec, "video", "screen")
	if err != nil {
		return fail(err)
	}
	sender, err := pc.AddTrack(s.track)
	if err != nil {
		return fail(err)
	}
	// Read RTCP (receiver reports, NACKs) so pion's interceptors keep working.
	go func() {
		buf := make([]byte, 1500)
		for {
			if _, _, err := sender.Read(buf); err != nil {
				return
			}
		}
	}()

	dc, err := pc.CreateDataChannel("input", nil)
	if err != nil {
		return fail(err)
	}
	dc.OnMessage(func(msg webrtc.DataChannelMessage) {
		if err := m.input.HandleJSON(msg.Data); err != nil {
			log.Printf("input: %v", err)
		}
	})
	dc.OnClose(func() { m.input.ReleaseAll() })
	if err := s.setupControl(); err != nil {
		return fail(err)
	}
	if err := s.setupFiles(); err != nil {
		return fail(err)
	}
	// Pointer coordinates follow the monitor this viewer starts on.
	m.input.SetMonitor(s.cap.Monitor)

	pc.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		log.Printf("viewer connection: %s", state)
		switch state {
		case webrtc.PeerConnectionStateFailed, webrtc.PeerConnectionStateClosed:
			go s.Close()
		}
	})

	offer, err := pc.CreateOffer(nil)
	if err != nil {
		return fail(err)
	}
	gathered := webrtc.GatheringCompletePromise(pc)
	if err := pc.SetLocalDescription(offer); err != nil {
		return fail(err)
	}
	select {
	case <-gathered:
	case <-time.After(5 * time.Second):
		log.Printf("ICE gathering slow, sending the candidates found so far")
	}

	// Give up if the viewer never answers.
	go func() {
		select {
		case <-ctx.Done():
		case <-time.After(30 * time.Second):
			if pc.ConnectionState() != webrtc.PeerConnectionStateConnected {
				log.Printf("viewer did not connect in time")
				s.Close()
			}
		}
	}()

	m.current = s
	return SignalMsg{Type: "offer", SID: sid, SDP: pc.LocalDescription().SDP, ICEServers: m.iceServers}
}

func (m *SessionManager) answer(sid, sdp string) SignalMsg {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.current
	if s == nil || s.sid != sid {
		return errorMsg(sid, errors.New("no session waiting for this answer, please connect again"))
	}
	if err := s.pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: sdp}); err != nil {
		s.Close()
		return errorMsg(sid, fmt.Errorf("bad answer: %w", err))
	}
	s.capMu.Lock()
	c, err := m.startCapture(s, s.cap)
	s.capture = c
	s.capMu.Unlock()
	if err != nil {
		s.Close()
		return errorMsg(sid, err)
	}
	return SignalMsg{Type: "ok", SID: sid}
}

// startCapture launches ffmpeg, which sends RTP to a local UDP port; every
// packet received there is forwarded to the viewer's video track.
// Callers hold s.capMu.
func (m *SessionManager) startCapture(s *Session, cfg CaptureConfig) (*capture, error) {
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		return nil, err
	}
	_ = conn.SetReadBuffer(4 << 20)
	port := conn.LocalAddr().(*net.UDPAddr).Port
	rtpURL := fmt.Sprintf("rtp://127.0.0.1:%d?pkt_size=1200", port)

	ctx, cancel := context.WithCancel(s.ctx)
	cmd := exec.CommandContext(ctx, cfg.FFmpeg, buildArgs(cfg, m.encoder, rtpURL)...)
	cmd.Stderr = os.Stderr
	hideWindow(cmd)
	if err := cmd.Start(); err != nil {
		cancel()
		conn.Close()
		return nil, fmt.Errorf("start ffmpeg: %w", err)
	}
	log.Printf("capture started (encoder %s, monitor %d, %d fps, %d kbps)", m.encoder, cfg.Monitor, cfg.FPS, cfg.BitrateKbps)

	c := &capture{cancel: cancel, done: make(chan struct{})}
	forwarded := make(chan struct{})
	go func() {
		defer close(forwarded)
		buf := make([]byte, 1600)
		var pkt rtp.Packet
		for {
			n, _, err := conn.ReadFrom(buf)
			if err != nil {
				return
			}
			if err := pkt.Unmarshal(buf[:n]); err != nil {
				continue
			}
			s.rw.Rewrite(&pkt)
			c.packets.Add(1)
			if err := s.track.WriteRTP(&pkt); err != nil && !errors.Is(err, net.ErrClosed) {
				return
			}
		}
	}()
	go func() {
		err := cmd.Wait()
		conn.Close()
		<-forwarded
		cancel()
		close(c.done)
		if !c.stopping.Load() && s.ctx.Err() == nil {
			log.Printf("ffmpeg stopped unexpectedly: %v", err)
			go s.captureFailed(c)
		}
	}()
	return c, nil
}

// Reconfigure restarts capture with new settings on the same video track, so
// the viewer stays connected. If ffmpeg can't start with them, the previous
// settings are restored.
func (s *Session) Reconfigure(cfg CaptureConfig) error {
	s.capMu.Lock()
	defer s.capMu.Unlock()
	if s.ctx.Err() != nil {
		return errors.New("session closed")
	}
	if cfg == s.cap {
		return nil
	}
	old := s.cap
	if s.capture != nil {
		s.capture.stop()
	}
	s.rw.Restart(uint32(90000 / max(cfg.FPS, 1)))
	c, err := s.m.startCapture(s, cfg)
	if err != nil {
		log.Printf("new capture settings failed: %v", err)
		s.rw.Restart(uint32(90000 / max(old.FPS, 1)))
		c, err2 := s.m.startCapture(s, old)
		s.capture = c
		if err2 != nil {
			go s.Close()
		}
		return err
	}
	s.capture = c
	s.prevCfg = &old
	s.cap = cfg
	if cfg.Monitor != old.Monitor {
		s.m.input.SetMonitor(cfg.Monitor)
	}
	return nil
}

// captureFailed handles ffmpeg exiting on its own. Settings that never
// produced a frame (for example a monitor ffmpeg can't capture) are rolled
// back; otherwise the session ends.
func (s *Session) captureFailed(c *capture) {
	s.capMu.Lock()
	defer s.capMu.Unlock()
	if s.capture != c || s.ctx.Err() != nil {
		return // already replaced or closed
	}
	if c.packets.Load() == 0 && s.prevCfg != nil {
		prev := *s.prevCfg
		s.prevCfg = nil
		s.rw.Restart(uint32(90000 / max(prev.FPS, 1)))
		if nc, err := s.m.startCapture(s, prev); err == nil {
			failed := s.cap
			s.capture, s.cap = nc, prev
			if failed.Monitor != prev.Monitor {
				s.m.input.SetMonitor(prev.Monitor)
			}
			s.sendControl(ControlMsg{T: "error", Message: "Máy tính không dùng được cấu hình này, đã quay lại cấu hình cũ."})
			s.sendInfo()
			return
		}
	}
	go s.Close()
}

// Close stops capture and closes the peer connection. Safe to call many times.
func (s *Session) Close() {
	s.once.Do(func() {
		s.cancel()
		_ = s.pc.Close()
		s.files.Abort()
	})
}
