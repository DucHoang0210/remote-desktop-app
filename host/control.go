package main

import (
	"encoding/json"
	"log"
	"time"

	"github.com/pion/webrtc/v4"
)

// ControlMsg is a message on the "control" data channel. See
// specs/001-v2-upgrade/contracts/datachannels.md.
type ControlMsg struct {
	T        string        `json:"t"`
	FPS      int           `json:"fps,omitempty"`
	Kbps     int           `json:"kbps,omitempty"`
	I        int           `json:"i"`
	Monitor  int           `json:"monitor"`
	Monitors []MonitorInfo `json:"monitors,omitempty"`
	Encoder  string        `json:"encoder,omitempty"`
	S        string        `json:"s,omitempty"`
	Message  string        `json:"message,omitempty"`
}

// setupControl creates the "control" channel: capture settings and clipboard.
func (s *Session) setupControl() error {
	dc, err := s.pc.CreateDataChannel("control", nil)
	if err != nil {
		return err
	}
	s.control = dc
	s.clip = newClipboardSync(systemClipboard, func(text string) {
		s.sendControl(ControlMsg{T: "clip", S: text})
	})
	dc.OnOpen(func() {
		s.capMu.Lock()
		s.sendInfo()
		s.capMu.Unlock()
		go s.clip.Watch(s.ctx, 300*time.Millisecond)
	})
	dc.OnMessage(func(msg webrtc.DataChannelMessage) {
		var m ControlMsg
		if !msg.IsString || json.Unmarshal(msg.Data, &m) != nil {
			log.Printf("control: bad message")
			return
		}
		// Restarting capture takes a moment: don't hold up the channel.
		go s.handleControl(m)
	})
	return nil
}

func (s *Session) handleControl(m ControlMsg) {
	switch m.T {
	case "clip":
		if err := s.clip.Write(m.S); err != nil {
			s.sendControl(ControlMsg{T: "error", Message: "Không ghi được clipboard máy tính."})
		}
	case "quality", "monitor":
		s.capMu.Lock()
		cfg := s.cap
		s.capMu.Unlock()
		if m.T == "quality" {
			cfg.FPS = clampInt(m.FPS, 5, 120)
			cfg.BitrateKbps = clampInt(m.Kbps, 300, 50000)
		} else {
			if s.m.cfg.Source == "test" || m.I < 0 || m.I >= len(listMonitors()) {
				s.sendControl(ControlMsg{T: "error", Message: "Không có màn hình này."})
				return
			}
			cfg.Monitor = m.I
		}
		if err := s.Reconfigure(cfg); err != nil {
			s.sendControl(ControlMsg{T: "error", Message: "Không đổi được cấu hình: " + err.Error()})
		}
		s.capMu.Lock()
		s.sendInfo()
		s.capMu.Unlock()
	default:
		log.Printf("control: unknown message %q", m.T)
	}
}

// sendInfo tells the viewer the current settings. Callers hold s.capMu.
func (s *Session) sendInfo() {
	s.sendControl(ControlMsg{
		T: "info", FPS: s.cap.FPS, Kbps: s.cap.BitrateKbps, Monitor: s.cap.Monitor,
		Monitors: listMonitors(), Encoder: s.m.encoder,
	})
}

// sendControl sends a message to the viewer and reports whether it went out.
func (s *Session) sendControl(m ControlMsg) bool {
	if s.control == nil || s.control.ReadyState() != webrtc.DataChannelStateOpen {
		return false
	}
	data, _ := json.Marshal(m)
	if err := s.control.SendText(string(data)); err != nil {
		log.Printf("control: %v", err)
		return false
	}
	return true
}

// setupFiles creates the "file" channel that receives files from the viewer.
func (s *Session) setupFiles() error {
	dc, err := s.pc.CreateDataChannel("file", nil)
	if err != nil {
		return err
	}
	dc.OnMessage(func(msg webrtc.DataChannelMessage) {
		var reply *FileMsg
		if msg.IsString {
			reply = s.files.HandleText(msg.Data)
		} else {
			reply = s.files.HandleChunk(msg.Data)
		}
		if reply == nil {
			return
		}
		if reply.T == "ok" {
			log.Printf("file received: %s", reply.Path)
		}
		data, _ := json.Marshal(reply)
		_ = dc.SendText(string(data))
	})
	dc.OnClose(s.files.Abort)
	return nil
}
