package transport_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/user/miniterminal/transport"
)

func TestHandleWebSocket(t *testing.T) {
	tracker := transport.NewTracker()
	handler := transport.HandleWebSocket(tracker)
	server := httptest.NewServer(http.HandlerFunc(handler))
	defer server.Close()

	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/ws"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	// Send connect message (new protocol)
	connect, _ := json.Marshal(map[string]interface{}{
		"type": "connect",
		"cols": 80,
		"rows": 24,
		"mode": "local",
	})
	if err := conn.WriteMessage(websocket.TextMessage, connect); err != nil {
		t.Fatalf("write connect: %v", err)
	}

	// Read connected status
	conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, statusMsg, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read status: %v", err)
	}
	if !strings.Contains(string(statusMsg), "connected") {
		t.Fatalf("expected connected status, got: %s", statusMsg)
	}

	// Send a command
	if err := conn.WriteMessage(websocket.BinaryMessage, []byte("echo ws_test_marker\n")); err != nil {
		t.Fatalf("write command: %v", err)
	}

	// Read output until we find our marker
	deadline := time.After(3 * time.Second)
	var output string
	for {
		select {
		case <-deadline:
			t.Fatalf("timed out waiting for output, got: %q", output)
		default:
		}

		conn.SetReadDeadline(time.Now().Add(1 * time.Second))
		_, msg, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		output += string(msg)
		if strings.Contains(output, "ws_test_marker") {
			return // success
		}
	}
}

func TestHandleWebSocketBackwardCompat(t *testing.T) {
	tracker := transport.NewTracker()
	handler := transport.HandleWebSocket(tracker)
	server := httptest.NewServer(http.HandlerFunc(handler))
	defer server.Close()

	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/ws"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	// Send old-style resize message (backward compat)
	resize, _ := json.Marshal(map[string]interface{}{
		"type": "resize",
		"cols": 80,
		"rows": 24,
	})
	if err := conn.WriteMessage(websocket.TextMessage, resize); err != nil {
		t.Fatalf("write resize: %v", err)
	}

	// Should get connected status back
	conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, statusMsg, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read status: %v", err)
	}
	if !strings.Contains(string(statusMsg), "connected") {
		t.Fatalf("expected connected status, got: %s", statusMsg)
	}

	// Send a command to verify PTY works
	if err := conn.WriteMessage(websocket.BinaryMessage, []byte("echo compat_test\n")); err != nil {
		t.Fatalf("write command: %v", err)
	}

	deadline := time.After(3 * time.Second)
	var output string
	for {
		select {
		case <-deadline:
			t.Fatalf("timed out waiting for output, got: %q", output)
		default:
		}

		conn.SetReadDeadline(time.Now().Add(1 * time.Second))
		_, msg, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		output += string(msg)
		if strings.Contains(output, "compat_test") {
			return
		}
	}
}

func TestResizeMessage(t *testing.T) {
	tracker := transport.NewTracker()
	handler := transport.HandleWebSocket(tracker)
	server := httptest.NewServer(http.HandlerFunc(handler))
	defer server.Close()

	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/ws"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	// Send connect
	connect, _ := json.Marshal(map[string]interface{}{
		"type": "connect",
		"cols": 80,
		"rows": 24,
		"mode": "local",
	})
	conn.WriteMessage(websocket.TextMessage, connect)

	// Read connected status
	conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	conn.ReadMessage()

	// Send resize — should not error
	resize, _ := json.Marshal(map[string]interface{}{
		"type": "resize",
		"cols": 120,
		"rows": 48,
	})
	if err := conn.WriteMessage(websocket.TextMessage, resize); err != nil {
		t.Fatalf("write resize: %v", err)
	}

	time.Sleep(100 * time.Millisecond)
}

func TestTrackerCloseAll(t *testing.T) {
	tracker := transport.NewTracker()
	handler := transport.HandleWebSocket(tracker)
	server := httptest.NewServer(http.HandlerFunc(handler))
	defer server.Close()

	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/ws"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	// Send connect to spawn a PTY
	connect, _ := json.Marshal(map[string]interface{}{
		"type": "connect",
		"cols": 80,
		"rows": 24,
		"mode": "local",
	})
	conn.WriteMessage(websocket.TextMessage, connect)
	time.Sleep(200 * time.Millisecond)

	// CloseAll should not panic
	tracker.CloseAll()
}
