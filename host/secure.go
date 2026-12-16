package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"sync"
	"time"
)

// Messages sent through the public MQTT broker are encrypted and authenticated
// with a key derived from the computer's ID and password. Anyone without the
// password can neither read them nor produce a message the host accepts.
// The web client (web/secure.js) implements exactly the same scheme.

const pbkdf2Iterations = 200_000

func deriveKey(id, password string) ([]byte, error) {
	return pbkdf2.Key(sha256.New, password, []byte("rdapp-key:"+id), pbkdf2Iterations, 32)
}

// topicFor hides the computer ID from people browsing the public broker.
func topicFor(id string) string {
	sum := sha256.Sum256([]byte("rdapp-topic:" + id))
	return "rdapp/v1/" + hex.EncodeToString(sum[:16])
}

// seal encrypts plaintext with AES-256-GCM; output is base64(nonce || ciphertext).
func seal(key, plaintext []byte) (string, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(gcm.Seal(nonce, nonce, plaintext, nil)), nil
}

func open(key []byte, message string) ([]byte, error) {
	data, err := base64.StdEncoding.DecodeString(message)
	if err != nil {
		return nil, err
	}
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	if len(data) < gcm.NonceSize() {
		return nil, errors.New("message too short")
	}
	return gcm.Open(nil, data[:gcm.NonceSize()], data[gcm.NonceSize():], nil)
}

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// replayGuard rejects old messages and messages seen before, so a recorded
// message cannot be sent again to open a new session.
type replayGuard struct {
	mu   sync.Mutex
	seen map[string]time.Time
}

const maxMessageAge = 2 * time.Minute

func (g *replayGuard) check(nonce string, ts int64) bool {
	now := time.Now()
	sent := time.UnixMilli(ts)
	if nonce == "" || now.Sub(sent) > maxMessageAge || sent.Sub(now) > maxMessageAge {
		return false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.seen == nil {
		g.seen = map[string]time.Time{}
	}
	for k, t := range g.seen {
		if now.Sub(t) > 2*maxMessageAge {
			delete(g.seen, k)
		}
	}
	if _, dup := g.seen[nonce]; dup {
		return false
	}
	g.seen[nonce] = now
	return true
}
