package qr

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"wzj_signin/db"
)

var testActivity = activity{12, 34}

func localRegistry(t *testing.T, handler func(*websocket.Conn)) *registry {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		upgrader := websocket.Upgrader{}
		c, err := upgrader.Upgrade(w, req, nil)
		if err != nil {
			t.Errorf("upgrade failed: %v", err)
			return
		}
		defer c.Close()
		c.SetReadDeadline(time.Now().Add(8 * time.Second))
		handler(c)
	}))
	t.Cleanup(srv.Close)
	return &registry{
		url:              "ws" + strings.TrimPrefix(srv.URL, "http"),
		handshakeTimeout: 3 * time.Second,
		lifetime:         10 * time.Second,
		sessions:         make(map[activity]session),
	}
}

func await(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(6 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for listener")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func subscribe(c *websocket.Conn) bool {
	if _, _, err := c.ReadMessage(); err != nil {
		return false
	}
	if err := c.WriteMessage(websocket.TextMessage, []byte(`[{"channel":"/meta/handshake","successful":true,"clientId":"test"}]`)); err != nil {
		return false
	}
	var subscribe []struct{ Subscription string }
	return c.ReadJSON(&subscribe) == nil && len(subscribe) == 1 && subscribe[0].Subscription == "/attendance/12/34/qr"
}

func TestListenerSharedAndRestartable(t *testing.T) {
	t.Setenv("STORE_PATH", filepath.Join(t.TempDir(), "store.json"))
	if err := db.InitStore(); err != nil {
		t.Fatal(err)
	}
	var connections atomic.Int32
	events := make(chan string, 3)
	done := make(chan struct{})
	defer close(done)
	r := localRegistry(t, func(c *websocket.Conn) {
		connections.Add(1)
		if !subscribe(c) {
			return
		}
		for {
			select {
			case msg := <-events:
				if msg == "" || c.WriteMessage(websocket.TextMessage, []byte(msg)) != nil {
					return
				}
			case <-done:
				return
			}
		}
	})

	if r.status(testActivity) != "" {
		t.Fatal("unexpected initial state")
	}
	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r.start(testActivity)
		}()
	}
	wg.Wait()
	await(t, func() bool { return connections.Load() > 0 })
	if r.status(testActivity) != "connecting" {
		t.Fatal("waiting reported before subscription acknowledgement")
	}
	events <- `{"channel":"/meta/subscribe","successful":true}`
	await(t, func() bool { return r.status(testActivity) == "waiting" })
	events <- `[{"channel":"/attendance/12/34/qr","data":{"qrUrl":"first"}}]`
	await(t, func() bool { return r.status(testActivity) == "received" })
	if value, _ := db.Get("wzj:qr:34"); value != "first" {
		t.Fatal("first update was not saved")
	}
	events <- `{"channel":"/attendance/12/34/qr","data":{"qrUrl":"second"}}`
	await(t, func() bool {
		value, _ := db.Get("wzj:qr:34")
		return value == "second"
	})
	r.start(testActivity)
	events <- ""
	await(t, func() bool { return r.status(testActivity) == "failed" })
	if connections.Load() != 1 {
		t.Fatalf("got %d connections, want one", connections.Load())
	}
	r.start(testActivity)
	events <- `[{"data":{"qrUrl":"early"}},{"channel":"/meta/subscribe","successful":true}]`
	await(t, func() bool { return r.status(testActivity) == "received" })
	if connections.Load() != 2 {
		t.Fatal("listener did not reconnect")
	}
	events <- ""
	await(t, func() bool { return r.status(testActivity) == "failed" })
}

func TestListenerFailures(t *testing.T) {
	for _, mode := range []string{"handshake timeout", "rejected", "lifetime"} {
		t.Run(mode, func(t *testing.T) {
			closed := make(chan struct{})
			r := localRegistry(t, func(c *websocket.Conn) {
				defer close(closed)
				if mode == "handshake timeout" {
					c.ReadMessage() // Leave the handshake unanswered.
				} else {
					if !subscribe(c) {
						t.Error("missing subscription request")
						return
					}
					c.WriteJSON(map[string]any{"channel": "/meta/subscribe", "successful": mode != "rejected"})
				}
				// Keep the server open until the client terminates the stream.
				for {
					if _, _, err := c.ReadMessage(); err != nil {
						return
					}
				}
			})
			if mode == "handshake timeout" {
				r.handshakeTimeout = 100 * time.Millisecond
			}
			if mode == "lifetime" {
				r.lifetime = time.Second
			}
			r.start(testActivity)
			if mode == "lifetime" {
				await(t, func() bool { return r.status(testActivity) == "waiting" })
			}
			await(t, func() bool { return r.status(testActivity) == "failed" })
			select {
			case <-closed:
			case <-time.After(time.Second):
				t.Fatal("socket was not closed")
			}
		})
	}
}
