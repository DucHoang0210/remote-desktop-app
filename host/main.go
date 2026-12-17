// Command host lets a phone view and control this computer over WebRTC.
package main

import (
	"crypto/subtle"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

//go:embed web
var webFiles embed.FS

// lanRequest is a signaling message sent directly over the local network.
type lanRequest struct {
	Password string    `json:"password"`
	Msg      SignalMsg `json:"msg"`
}

func main() {
	var cap CaptureConfig
	addr := flag.String("addr", ":8080", "address of the local web server")
	configPath := flag.String("config", defaultConfigPath(), "settings file")
	password := flag.String("password", "", "set a new password and save it")
	broker := flag.String("broker", "", "MQTT relay used to connect over the Internet (wss://...)")
	filesDir := flag.String("files-dir", defaultFilesDir(), "folder for files sent from the phone")
	noRemote := flag.Bool("no-remote", false, "only allow connections from the local network")
	flag.StringVar(&cap.FFmpeg, "ffmpeg", "ffmpeg", "path to ffmpeg")
	flag.StringVar(&cap.Source, "source", "screen", "capture source: screen or test")
	flag.StringVar(&cap.Encoder, "encoder", "auto", "H.264 encoder: auto, nvenc, qsv, amf or x264")
	flag.IntVar(&cap.FPS, "fps", 60, "frames per second")
	flag.IntVar(&cap.BitrateKbps, "bitrate", 8000, "video bitrate in kbps")
	flag.IntVar(&cap.Monitor, "monitor", 0, "monitor index to capture")
	flag.Parse()

	cap.FFmpeg = findFFmpeg(cap.FFmpeg)
	cfg, err := loadConfig(*configPath)
	if err != nil {
		log.Fatalf("settings file %s: %v", *configPath, err)
	}
	if *password != "" || *broker != "" {
		if *password != "" {
			if len(*password) < 8 {
				log.Fatal("password must be at least 8 characters")
			}
			cfg.Password = *password
		}
		if *broker != "" {
			cfg.Broker = *broker
		}
		if err := saveConfig(*configPath, cfg); err != nil {
			log.Fatal(err)
		}
	}

	encoder, err := resolveEncoder(cap)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("using encoder: %s", encoder)

	backend, err := newInputBackend(cap.Monitor)
	if err != nil {
		log.Fatal(err)
	}
	sessions := NewSessionManager(cap, encoder, cfg.ICEServers, NewInputInjector(backend))
	sessions.FilesDir = *filesDir

	if !*noRemote {
		if _, err := StartRemoteSignaling(cfg, sessions); err != nil {
			log.Fatal(err)
		}
	}

	fmt.Println()
	fmt.Println("  ==============================================")
	fmt.Printf("   ID máy tính:  %s\n", formatID(cfg.ID))
	fmt.Printf("   Mật khẩu:     %s\n", cfg.Password)
	fmt.Println("  ==============================================")
	fmt.Println("   Nhập ID và mật khẩu trong app trên điện thoại.")
	fmt.Println("   Hoặc, trong cùng mạng Wi-Fi, mở trình duyệt điện thoại vào:")
	for _, ip := range lanIPs() {
		fmt.Printf("     http://%s%s\n", ip, portOf(*addr))
	}
	fmt.Printf("   File gửi từ điện thoại lưu tại: %s\n", *filesDir)
	fmt.Printf("   Cài đặt lưu tại: %s\n\n", *configPath)

	log.Fatal(http.ListenAndServe(*addr, newServer(sessions, cfg.Password)))
}

func newServer(sessions *SessionManager, password string) http.Handler {
	mux := http.NewServeMux()
	static, _ := fs.Sub(webFiles, "web")
	mux.Handle("/", http.FileServer(http.FS(static)))

	// The phone app loads its pages from its own origin, so allow cross-origin calls.
	mux.HandleFunc("OPTIONS /api/", func(w http.ResponseWriter, r *http.Request) {
		allowCORS(w)
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /api/signal", func(w http.ResponseWriter, r *http.Request) {
		allowCORS(w)
		var req lanRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if subtle.ConstantTimeCompare([]byte(req.Password), []byte(password)) != 1 {
			time.Sleep(time.Second) // slow down guessing
			http.Error(w, "wrong password", http.StatusUnauthorized)
			return
		}
		if !sidPattern.MatchString(req.Msg.SID) {
			http.Error(w, "bad session id", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(sessions.Handle(req.Msg))
	})
	return mux
}

// findFFmpeg prefers an ffmpeg.exe placed next to this program, then the PATH.
func findFFmpeg(name string) string {
	if name != "ffmpeg" {
		return name
	}
	if exe, err := os.Executable(); err == nil {
		for _, n := range []string{"ffmpeg.exe", "ffmpeg"} {
			p := filepath.Join(filepath.Dir(exe), n)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p
			}
		}
	}
	return name
}

func allowCORS(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Access-Control-Allow-Origin", "*")
	h.Set("Access-Control-Allow-Methods", "POST, OPTIONS")
	h.Set("Access-Control-Allow-Headers", "Content-Type")
	h.Set("Access-Control-Allow-Private-Network", "true")
}

func formatID(id string) string {
	if len(id) != 9 {
		return id
	}
	return id[:3] + " " + id[3:6] + " " + id[6:]
}

// lanIPs lists the addresses a phone on the same network can use. Link-local
// 169.254.x.x addresses (adapters with no real network) are skipped, and
// private home/office ranges are listed first.
func lanIPs() []string {
	var private, other []string
	ifaces, _ := net.Interfaces()
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		name := strings.ToLower(iface.Name)
		if strings.Contains(name, "vethernet") || strings.Contains(name, "virtualbox") || strings.Contains(name, "vmware") {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipnet.IP.To4()
			if ip == nil || ip.IsLinkLocalUnicast() || ip.IsLoopback() {
				continue
			}
			if ip.IsPrivate() {
				private = append(private, ip.String())
			} else {
				other = append(other, ip.String())
			}
		}
	}
	ips := append(private, other...)
	if len(ips) == 0 {
		ips = []string{"(không tìm thấy mạng Wi-Fi/LAN, hãy kiểm tra kết nối mạng)"}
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
