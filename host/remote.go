package main

import (
	"encoding/json"
	"log"
	"regexp"
	"sync/atomic"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

// RemoteSignaling lets viewers reach this computer from anywhere on the
// Internet without a server of our own: both sides connect out to a public
// MQTT broker and exchange encrypted messages on a topic derived from the ID.
// Once WebRTC is set up, video and input flow directly between the devices.
//
//	viewer publishes to   <topic>/req             encrypted SignalMsg
//	host replies on       <topic>/resp/<sid>      encrypted SignalMsg
type RemoteSignaling struct {
	key      []byte
	topic    string
	sessions *SessionManager
	guard    replayGuard
	client   mqtt.Client
	rejected atomic.Int64
}

var sidPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{8,64}$`)

func StartRemoteSignaling(cfg *Config, sessions *SessionManager) (*RemoteSignaling, error) {
	key, err := deriveKey(cfg.ID, cfg.Password)
	if err != nil {
		return nil, err
	}
	r := &RemoteSignaling{key: key, topic: topicFor(cfg.ID), sessions: sessions}

	opts := mqtt.NewClientOptions().
		AddBroker(cfg.Broker).
		SetClientID("rdapp-host-" + randomString("abcdefghijklmnopqrstuvwxyz0123456789", 12)).
		SetAutoReconnect(true).
		SetConnectRetry(true).
		SetConnectRetryInterval(5 * time.Second).
		SetMaxReconnectInterval(30 * time.Second).
		SetKeepAlive(30 * time.Second).
		SetOnConnectHandler(func(c mqtt.Client) {
			log.Printf("connected to relay %s, waiting for viewers", cfg.Broker)
			c.Subscribe(r.topic+"/req", 0, r.onRequest)
		}).
		SetConnectionLostHandler(func(_ mqtt.Client, err error) {
			log.Printf("relay connection lost (%v), reconnecting", err)
		})
	r.client = mqtt.NewClient(opts)
	r.client.Connect() // retries in the background until it succeeds
	return r, nil
}

func (r *RemoteSignaling) onRequest(_ mqtt.Client, m mqtt.Message) {
	plain, err := open(r.key, string(m.Payload()))
	if err != nil {
		// Wrong password or someone else's traffic. Log only occasionally.
		if n := r.rejected.Add(1); n == 1 || n%20 == 0 {
			log.Printf("rejected %d connection attempt(s) with a wrong password", n)
		}
		return
	}
	var msg SignalMsg
	if err := json.Unmarshal(plain, &msg); err != nil || !sidPattern.MatchString(msg.SID) {
		return
	}
	if !r.guard.check(msg.Nonce, msg.TS) {
		log.Printf("ignored an old or repeated message (check the clock on both devices)")
		return
	}
	// Setting up a session can take a few seconds; don't block the MQTT client.
	go func() {
		reply := r.sessions.Handle(msg)
		reply.TS = time.Now().UnixMilli()
		reply.Nonce = randomString("abcdefghijklmnopqrstuvwxyz0123456789", 16)
		data, _ := json.Marshal(reply)
		sealed, err := seal(r.key, data)
		if err != nil {
			log.Printf("encrypt reply: %v", err)
			return
		}
		r.client.Publish(r.topic+"/resp/"+msg.SID, 0, false, sealed)
	}()
}

func (r *RemoteSignaling) Close() {
	r.client.Disconnect(250)
}
