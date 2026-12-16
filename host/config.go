package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"math/big"
	"os"
	"path/filepath"

	"github.com/pion/webrtc/v4"
)

// Config is saved between runs so the computer keeps the same ID and password.
type Config struct {
	ID         string             `json:"id"`
	Password   string             `json:"password"`
	Broker     string             `json:"broker"`
	ICEServers []webrtc.ICEServer `json:"iceServers"`
}

const defaultBroker = "wss://broker.emqx.io:8084/mqtt"

var defaultICEServers = []webrtc.ICEServer{
	{URLs: []string{"stun:stun.l.google.com:19302", "stun:stun.cloudflare.com:3478"}},
}

func defaultConfigPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "RemoteDesktopApp", "config.json")
}

// loadConfig reads the config file, filling in and saving any missing values.
func loadConfig(path string) (*Config, error) {
	cfg := &Config{}
	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		if err := json.Unmarshal(data, cfg); err != nil {
			return nil, err
		}
	case !errors.Is(err, os.ErrNotExist):
		return nil, err
	}

	changed := false
	if cfg.ID == "" {
		cfg.ID = randomString("0123456789", 9)
		changed = true
	}
	if cfg.Password == "" {
		// No look-alike characters (0/O, 1/l/I), about 50 bits of entropy.
		cfg.Password = randomString("abcdefghjkmnpqrstuvwxyz23456789", 10)
		changed = true
	}
	if cfg.Broker == "" {
		cfg.Broker = defaultBroker
		changed = true
	}
	if len(cfg.ICEServers) == 0 {
		cfg.ICEServers = defaultICEServers
		changed = true
	}
	if changed {
		if err := saveConfig(path, cfg); err != nil {
			return nil, err
		}
	}
	return cfg, nil
}

func saveConfig(path string, cfg *Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, _ := json.MarshalIndent(cfg, "", "  ")
	return os.WriteFile(path, data, 0o600)
}

func randomString(alphabet string, n int) string {
	b := make([]byte, n)
	for i := range b {
		k, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			panic(err)
		}
		b[i] = alphabet[k.Int64()]
	}
	return string(b)
}
