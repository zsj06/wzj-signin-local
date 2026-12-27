package qr

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"wzj_signin/db"
)

const (
	maxSessions = 128
	retention   = 15 * time.Minute
)

type activity struct{ courseID, signID int }

type session struct {
	state    string
	failedAt time.Time
}

type registry struct {
	url              string
	handshakeTimeout time.Duration
	lifetime         time.Duration
	mu               sync.Mutex
	sessions         map[activity]session
}

var listeners = registry{
	url:              "wss://www.teachermate.com.cn/faye",
	handshakeTimeout: 6 * time.Second,
	lifetime:         15 * time.Minute,
	sessions:         make(map[activity]session),
}

// InitQrSign starts one listener per activity. Opening a second page shares
// the listener. After a disconnect a later call can start a fresh session.
func InitQrSign(courseID, signID int) {
	listeners.start(activity{courseID, signID})
}

// Status returns "", "connecting", "waiting", "received" or "failed".
// A cached image may outlive its connection; it does not determine status.
func Status(courseID, signID int) string {
	return listeners.status(activity{courseID, signID})
}

func (r *registry) status(a activity) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.sessions[a]
	if s.state == "failed" && time.Since(s.failedAt) >= retention {
		delete(r.sessions, a)
		return ""
	}
	return s.state
}

func (r *registry) start(a activity) {
	if a.courseID <= 0 || a.signID <= 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if s, ok := r.sessions[a]; ok {
		if s.state != "failed" {
			return
		}
	} else if len(r.sessions) >= maxSessions {
		// Evict only finished sessions, never an active listener.
		var oldest activity
		var ended time.Time
		for id, s := range r.sessions {
			if s.state == "failed" && (ended.IsZero() || s.failedAt.Before(ended)) {
				oldest, ended = id, s.failedAt
			}
		}
		if ended.IsZero() {
			log.Println("QR listener limit reached")
			return
		}
		delete(r.sessions, oldest)
	}

	r.sessions[a] = session{state: "connecting"}
	go func() {
		stage := r.listen(a)
		// Do not print upstream errors: they may contain URLs or client IDs.
		log.Printf("QR listener stopped (course %d, sign %d): %s", a.courseID, a.signID, stage)
		r.mu.Lock()
		r.sessions[a] = session{state: "failed", failedAt: time.Now()}
		r.mu.Unlock()
	}()
}

// Faye sends either one object or a batch. Only read the fields we need.
type message struct {
	Channel    string `json:"channel"`
	Successful *bool  `json:"successful"`
	ClientID   string `json:"clientId"`
	Data       struct {
		QrURL string `json:"qrUrl"`
	} `json:"data"`
}

func readMessages(conn *websocket.Conn) ([]message, error) {
	_, raw, err := conn.ReadMessage()
	if err != nil {
		return nil, err
	}
	raw = bytes.TrimSpace(raw)
	if len(raw) > 0 && raw[0] == '{' {
		var m message
		err := json.Unmarshal(raw, &m)
		return []message{m}, err
	}
	var batch []message
	err = json.Unmarshal(raw, &batch)
	return batch, err
}

func waitForClientID(conn *websocket.Conn, timeout time.Duration) (string, error) {
	// A Gorilla read timeout permanently corrupts the read stream. Use one
	// deadline for the entire handshake and never retry a failed read.
	if err := conn.SetReadDeadline(time.Now().Add(timeout)); err != nil {
		return "", err
	}
	for {
		messages, err := readMessages(conn)
		if err != nil {
			return "", err
		}
		for _, m := range messages {
			if m.Channel != "/meta/handshake" {
				continue
			}
			if m.Successful == nil || !*m.Successful || strings.TrimSpace(m.ClientID) == "" {
				return "", errors.New("handshake rejected")
			}
			return strings.TrimSpace(m.ClientID), nil
		}
	}
}

func send(conn *websocket.Conn, msg map[string]any) error {
	if err := conn.SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil {
		return err
	}
	return conn.WriteJSON([]map[string]any{msg})
}

func keepConnected(conn *websocket.Conn, client string, stop <-chan struct{}) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for id := 4; ; id++ {
		select {
		case <-stop:
			return
		case <-ticker.C:
			if err := send(conn, map[string]any{
				"channel": "/meta/connect", "connectionType": "websocket",
				"clientId": client, "id": fmt.Sprint(id),
			}); err != nil {
				// Wake the single reader. Only the reader updates session state.
				conn.Close()
				return
			}
		}
	}
}

func (r *registry) listen(a activity) string {
	ctx, cancel := context.WithTimeout(context.Background(), r.lifetime)
	defer cancel()
	conn, _, err := websocket.DefaultDialer.DialContext(ctx, r.url, nil)
	if err != nil {
		return "dial failed"
	}
	defer conn.Close()
	conn.SetReadLimit(1 << 20)
	end, _ := ctx.Deadline()
	deadline := time.AfterFunc(time.Until(end), func() { conn.Close() })
	defer deadline.Stop()

	if err := send(conn, map[string]any{
		"channel": "/meta/handshake", "version": "1.0",
		"supportedConnectionTypes": []string{"websocket"}, "id": "1",
	}); err != nil {
		return "handshake write failed"
	}
	client, err := waitForClientID(conn, r.handshakeTimeout)
	if err != nil {
		return "handshake failed"
	}

	channel := fmt.Sprintf("/attendance/%d/%d/qr", a.courseID, a.signID)
	if err := send(conn, map[string]any{
		"channel": "/meta/subscribe", "clientId": client, "subscription": channel, "id": "2",
	}); err != nil {
		return "subscription write failed"
	}
	stop := make(chan struct{})
	defer close(stop)
	go keepConnected(conn, client, stop)

	// A code can arrive before the subscription acknowledgement. Accept
	// either, but never report waiting merely because the write succeeded.
	if err := conn.SetReadDeadline(time.Now().Add(12 * time.Second)); err != nil {
		return "subscription deadline failed"
	}
	confirmed, received := false, false
	for {
		batch, err := readMessages(conn)
		if err != nil {
			return "connection closed or read failed"
		}
		for _, m := range batch {
			if m.Channel == "/meta/subscribe" || m.Channel == "/meta/connect" {
				if m.Successful != nil && !*m.Successful {
					return "subscription or connection rejected"
				}
				if confirmed || m.Channel != "/meta/subscribe" || m.Successful == nil {
					continue
				}
			} else {
				url := strings.TrimSpace(m.Data.QrURL)
				if url == "" || (m.Channel != "" && m.Channel != channel) {
					continue
				}
				if err := db.Set("wzj:qr:"+fmt.Sprint(a.signID), url, retention); err != nil {
					return "cache write failed"
				}
				received = true
			}
			if !confirmed {
				if err := conn.SetReadDeadline(end); err != nil {
					return "read deadline failed"
				}
				confirmed = true
			}
			state := "waiting"
			if received {
				state = "received"
			}
			r.mu.Lock()
			r.sessions[a] = session{state: state}
			r.mu.Unlock()
		}
	}
}
