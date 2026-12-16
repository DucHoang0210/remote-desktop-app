package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"
)

// TestStreamEndToEnd starts the host with ffmpeg's synthetic test pattern,
// connects a WebRTC viewer to it and checks that H.264 video arrives.
func TestStreamEndToEnd(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	cfg := CaptureConfig{FFmpeg: "ffmpeg", Source: "test", Encoder: "auto", FPS: 30, BitrateKbps: 2000}
	encoder, err := resolveEncoder(cfg)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(newServer(NewSessionManager(cfg, encoder), "123456"))
	defer srv.Close()

	// Wrong PIN is rejected.
	if code := postOffer(t, srv.URL, "000000", "x"); code != http.StatusUnauthorized {
		t.Fatalf("wrong PIN: got status %d, want 401", code)
	}

	pc, err := webrtc.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	if _, err := pc.AddTransceiverFromKind(webrtc.RTPCodecTypeVideo,
		webrtc.RTPTransceiverInit{Direction: webrtc.RTPTransceiverDirectionRecvonly}); err != nil {
		t.Fatal(err)
	}

	got := make(chan string, 1)
	pc.OnTrack(func(track *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		packets := 0
		for packets < 100 {
			if _, _, err := track.ReadRTP(); err != nil {
				return
			}
			packets++
		}
		got <- track.Codec().MimeType
	})

	offer, err := pc.CreateOffer(nil)
	if err != nil {
		t.Fatal(err)
	}
	gathered := webrtc.GatheringCompletePromise(pc)
	if err := pc.SetLocalDescription(offer); err != nil {
		t.Fatal(err)
	}
	<-gathered

	body, _ := json.Marshal(offerRequest{PIN: "123456", SDP: pc.LocalDescription().SDP})
	res, err := http.Post(srv.URL+"/api/offer", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("offer: status %d", res.StatusCode)
	}
	var answer struct{ SDP string }
	if err := json.NewDecoder(res.Body).Decode(&answer); err != nil {
		t.Fatal(err)
	}
	if err := pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: answer.SDP}); err != nil {
		t.Fatal(err)
	}

	select {
	case mime := <-got:
		if mime != webrtc.MimeTypeH264 {
			t.Fatalf("codec %s, want H264", mime)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("no video received within 20s")
	}
}

func postOffer(t *testing.T, url, pin, sdp string) int {
	t.Helper()
	body, _ := json.Marshal(offerRequest{PIN: pin, SDP: sdp})
	res, err := http.Post(url+"/api/offer", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	return res.StatusCode
}
