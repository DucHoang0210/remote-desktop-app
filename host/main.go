// Command host streams this computer's screen to a phone or browser over WebRTC.
package main

import (
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"math/big"
	"net"
	"net/http"
	"time"

	"github.com/pion/webrtc/v4"
)

//go:embed web
var webFiles embed.FS

type offerRequest struct {
	PIN string `json:"pin"`
	SDP string `json:"sdp"`
}

func main() {
	var cfg CaptureConfig
	addr := flag.String("addr", ":8080", "address the web server listens on")
	pin := flag.String("pin", "", "PIN viewers must enter (random 6 digits if empty)")
	flag.StringVar(&cfg.FFmpeg, "ffmpeg", "ffmpeg", "path to ffmpeg")
	flag.StringVar(&cfg.Source, "source", "screen", "capture source: screen or test")
	flag.StringVar(&cfg.Encoder, "encoder", "auto", "H.264 encoder: auto, nvenc, qsv, amf or x264")
	flag.IntVar(&cfg.FPS, "fps", 60, "frames per second")
	flag.IntVar(&cfg.BitrateKbps, "bitrate", 8000, "video bitrate in kbps")
	flag.IntVar(&cfg.Monitor, "monitor", 0, "monitor index to capture")
	flag.Parse()

	if *pin == "" {
		*pin = randomPIN()
	}

	encoder, err := resolveEncoder(cfg)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("using encoder: %s", encoder)

	handler := newServer(NewSessionManager(cfg, encoder), *pin)

	fmt.Println()
	fmt.Println("  Mo trinh duyet tren dien thoai (cung mang Wi-Fi) va vao:")
	for _, ip := range lanIPs() {
		fmt.Printf("    http://%s%s\n", ip, portOf(*addr))
	}
	fmt.Printf("  Ma PIN: %s\n\n", *pin)

	log.Fatal(http.ListenAndServe(*addr, handler))
}

func newServer(sessions *SessionManager, pin string) http.Handler {
	mux := http.NewServeMux()
	static, _ := fs.Sub(webFiles, "web")
	mux.Handle("/", http.FileServer(http.FS(static)))

	mux.HandleFunc("POST /api/offer", func(w http.ResponseWriter, r *http.Request) {
		var req offerRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if subtle.ConstantTimeCompare([]byte(req.PIN), []byte(pin)) != 1 {
			time.Sleep(time.Second) // slow down guessing
			http.Error(w, "wrong PIN", http.StatusUnauthorized)
			return
		}
		answer, err := sessions.Answer(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: req.SDP})
		if err != nil {
			log.Printf("offer failed: %v", err)
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"sdp": answer.SDP})
	})
	return mux
}

func randomPIN() string {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		log.Fatal(err)
	}
	return fmt.Sprintf("%06d", n.Int64())
}

func lanIPs() []string {
	var ips []string
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if ipnet, ok := a.(*net.IPNet); ok && !ipnet.IP.IsLoopback() && ipnet.IP.To4() != nil {
			ips = append(ips, ipnet.IP.String())
		}
	}
	if len(ips) == 0 {
		ips = append(ips, "localhost")
	}
	return ips
}

func portOf(addr string) string {
	_, port, err := net.SplitHostPort(addr)
	if err != nil || port == "80" {
		return ""
	}
	return ":" + port
}
