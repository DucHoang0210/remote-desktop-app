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

	"github.com/pion/rtp"
	"github.com/pion/webrtc/v4"
)

// iceServers lets both sides discover their public address. On a LAN it is
// not needed; it is here so the same code works over the Internet later.
var iceServers = []webrtc.ICEServer{{URLs: []string{"stun:stun.l.google.com:19302"}}}

var h264Codec = webrtc.RTPCodecCapability{
	MimeType:    webrtc.MimeTypeH264,
	ClockRate:   90000,
	SDPFmtpLine: "level-asymmetry-allowed=1;packetization-mode=1;profile-level-id=42e01f",
}

// Session is one connected viewer: a WebRTC peer connection fed by one ffmpeg process.
type Session struct {
	pc     *webrtc.PeerConnection
	cancel context.CancelFunc
	once   sync.Once
}

// SessionManager allows one viewer at a time. A new viewer replaces the old one.
type SessionManager struct {
	cfg     CaptureConfig
	encoder string

	mu      sync.Mutex
	current *Session
}

func NewSessionManager(cfg CaptureConfig, encoder string) *SessionManager {
	return &SessionManager{cfg: cfg, encoder: encoder}
}

// Answer takes the viewer's SDP offer, starts capture and returns the SDP answer.
func (m *SessionManager) Answer(offer webrtc.SessionDescription) (*webrtc.SessionDescription, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.current != nil {
		log.Printf("new viewer connected, closing previous session")
		m.current.Close()
		m.current = nil
	}

	pc, err := webrtc.NewPeerConnection(webrtc.Configuration{ICEServers: iceServers})
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &Session{pc: pc, cancel: cancel}

	fail := func(err error) (*webrtc.SessionDescription, error) {
		s.Close()
		return nil, err
	}

	track, err := webrtc.NewTrackLocalStaticRTP(h264Codec, "video", "screen")
	if err != nil {
		return fail(err)
	}
	sender, err := pc.AddTrack(track)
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

	pc.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		log.Printf("viewer connection: %s", state)
		switch state {
		case webrtc.PeerConnectionStateFailed, webrtc.PeerConnectionStateClosed:
			go s.Close()
		}
	})

	if err := pc.SetRemoteDescription(offer); err != nil {
		return fail(fmt.Errorf("bad offer: %w", err))
	}
	answer, err := pc.CreateAnswer(nil)
	if err != nil {
		return fail(err)
	}
	gathered := webrtc.GatheringCompletePromise(pc)
	if err := pc.SetLocalDescription(answer); err != nil {
		return fail(err)
	}
	<-gathered

	if err := m.startCapture(ctx, s, track); err != nil {
		return fail(err)
	}

	m.current = s
	return pc.LocalDescription(), nil
}

// startCapture launches ffmpeg, which sends RTP to a local UDP port; every
// packet received there is forwarded to the viewer's video track.
func (m *SessionManager) startCapture(ctx context.Context, s *Session, track *webrtc.TrackLocalStaticRTP) error {
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		return err
	}
	_ = conn.SetReadBuffer(4 << 20)
	port := conn.LocalAddr().(*net.UDPAddr).Port
	rtpURL := fmt.Sprintf("rtp://127.0.0.1:%d?pkt_size=1200", port)

	cmd := exec.CommandContext(ctx, m.cfg.FFmpeg, buildArgs(m.cfg, m.encoder, rtpURL)...)
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		conn.Close()
		return fmt.Errorf("start ffmpeg: %w", err)
	}
	log.Printf("capture started (encoder %s, %d fps, %d kbps)", m.encoder, m.cfg.FPS, m.cfg.BitrateKbps)

	go func() {
		err := cmd.Wait()
		if ctx.Err() == nil {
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
			if err := track.WriteRTP(&pkt); err != nil && !errors.Is(err, net.ErrClosed) {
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
