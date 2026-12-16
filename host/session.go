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
// process, plus a data channel that carries mouse and keyboard input.
type Session struct {
	sid    string
	pc     *webrtc.PeerConnection
	track  *webrtc.TrackLocalStaticRTP
	ctx    context.Context
	cancel context.CancelFunc
	once   sync.Once
}

// SessionManager allows one viewer at a time. A new viewer replaces the old one.
type SessionManager struct {
	cfg        CaptureConfig
	encoder    string
	iceServers []webrtc.ICEServer
	input      *InputInjector

	mu      sync.Mutex
	current *Session
}

func NewSessionManager(cfg CaptureConfig, encoder string, iceServers []webrtc.ICEServer, input *InputInjector) *SessionManager {
	return &SessionManager{cfg: cfg, encoder: encoder, iceServers: iceServers, input: input}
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
		m.current.Close()
		m.current = nil
	}

	pc, err := webrtc.NewPeerConnection(webrtc.Configuration{ICEServers: m.iceServers})
	if err != nil {
		return errorMsg(sid, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &Session{sid: sid, pc: pc, ctx: ctx, cancel: cancel}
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
	if err := m.startCapture(s); err != nil {
		s.Close()
		return errorMsg(sid, err)
	}
	return SignalMsg{Type: "ok", SID: sid}
}

// startCapture launches ffmpeg, which sends RTP to a local UDP port; every
// packet received there is forwarded to the viewer's video track.
func (m *SessionManager) startCapture(s *Session) error {
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		return err
	}
	_ = conn.SetReadBuffer(4 << 20)
	port := conn.LocalAddr().(*net.UDPAddr).Port
	rtpURL := fmt.Sprintf("rtp://127.0.0.1:%d?pkt_size=1200", port)

	cmd := exec.CommandContext(s.ctx, m.cfg.FFmpeg, buildArgs(m.cfg, m.encoder, rtpURL)...)
	cmd.Stderr = os.Stderr
	hideWindow(cmd)
	if err := cmd.Start(); err != nil {
		conn.Close()
		return fmt.Errorf("start ffmpeg: %w", err)
	}
	log.Printf("capture started (encoder %s, %d fps, %d kbps)", m.encoder, m.cfg.FPS, m.cfg.BitrateKbps)

	go func() {
		err := cmd.Wait()
		if s.ctx.Err() == nil {
			log.Printf("ffmpeg stopped unexpectedly: %v", err)
		}
		conn.Close()
		s.Close()
	}()

	go func() {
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
			if err := s.track.WriteRTP(&pkt); err != nil && !errors.Is(err, net.ErrClosed) {
				return
			}
		}
	}()
	return nil
}

// Close stops capture and closes the peer connection. Safe to call many times.
func (s *Session) Close() {
	s.once.Do(func() {
		s.cancel()
		_ = s.pc.Close()
	})
}
