package transport

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"sync"

	"github.com/gorilla/websocket"
	ptyPkg "github.com/user/miniterminal/pty"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
}

// resizeMsg is the JSON payload for terminal resize events.
type resizeMsg struct {
	Type string `json:"type"`
	Cols uint16 `json:"cols"`
	Rows uint16 `json:"rows"`
}

// connectMsg is the JSON payload for the initial connect message.
type connectMsg struct {
	Type    string `json:"type"`
	Cols    uint16 `json:"cols"`
	Rows    uint16 `json:"rows"`
	Mode    string `json:"mode"`
	SSHUser string `json:"sshUser"`
	SSHHost string `json:"sshHost"`
}

// statusMsg is sent back to the client after connect.
type statusMsg struct {
	Type    string `json:"type"`
	Message string `json:"message,omitempty"`
}

// Tracker keeps track of all active PTY sessions for graceful shutdown.
type Tracker struct {
	mu       sync.Mutex
	sessions map[*ptyPkg.Session]struct{}
}

// NewTracker creates a new session tracker.
func NewTracker() *Tracker {
	return &Tracker{sessions: make(map[*ptyPkg.Session]struct{})}
}

func (t *Tracker) add(s *ptyPkg.Session) {
	t.mu.Lock()
	t.sessions[s] = struct{}{}
	t.mu.Unlock()
}

func (t *Tracker) remove(s *ptyPkg.Session) {
	t.mu.Lock()
	delete(t.sessions, s)
	t.mu.Unlock()
}

// CloseAll terminates every tracked PTY session.
func (t *Tracker) CloseAll() {
	t.mu.Lock()
	defer t.mu.Unlock()
	for s := range t.sessions {
		_ = s.Close()
	}
}

func sendStatus(conn *websocket.Conn, typ string, message string) {
	resp := statusMsg{Type: typ, Message: message}
	data, _ := json.Marshal(resp)
	conn.WriteMessage(websocket.TextMessage, data)
}

// HandleWebSocket returns an http.HandlerFunc that upgrades to WebSocket
// and bridges the connection to a PTY session.
func HandleWebSocket(tracker *Tracker) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Printf("websocket upgrade: %v", err)
			return
		}
		defer conn.Close()

		// First message: either "connect" (new) or "resize" (backward compat).
		msgType, msg, err := conn.ReadMessage()
		if err != nil {
			log.Printf("read initial message: %v", err)
			return
		}

		cfg := ptyPkg.ConnectConfig{
			Mode: "local",
			Rows: 24,
			Cols: 80,
		}

		if msgType == websocket.TextMessage {
			var cm connectMsg
			if json.Unmarshal(msg, &cm) == nil {
				switch cm.Type {
				case "connect":
					cfg.Cols = cm.Cols
					cfg.Rows = cm.Rows
					if cm.Mode != "" {
						cfg.Mode = cm.Mode
					}
					cfg.SSHUser = cm.SSHUser
					cfg.SSHHost = cm.SSHHost
				case "resize":
					// Backward compat: treat resize as local connect
					cfg.Cols = cm.Cols
					cfg.Rows = cm.Rows
				}
			}
		}

		sess, err := ptyPkg.SpawnFromConfig(cfg)
		if err != nil {
			log.Printf("pty spawn: %v", err)
			sendStatus(conn, "error", err.Error())
			return
		}
		tracker.add(sess)
		defer func() {
			tracker.remove(sess)
			sess.Close()
		}()

		sendStatus(conn, "connected", "")

		// PTY → WebSocket (read PTY output, send as binary)
		go func() {
			buf := make([]byte, 4096)
			for {
				n, err := sess.Read(buf)
				if n > 0 {
					if wErr := conn.WriteMessage(websocket.BinaryMessage, buf[:n]); wErr != nil {
						return
					}
				}
				if err != nil {
					if err != io.EOF {
						log.Printf("pty read: %v", err)
					}
					conn.WriteMessage(websocket.CloseMessage,
						websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
					return
				}
			}
		}()

		// WebSocket → PTY (read WS messages, write to PTY or handle resize)
		for {
			msgType, msg, err := conn.ReadMessage()
			if err != nil {
				return
			}

			switch msgType {
			case websocket.BinaryMessage:
				if _, err := sess.Write(msg); err != nil {
					return
				}
			case websocket.TextMessage:
				var rm resizeMsg
				if json.Unmarshal(msg, &rm) == nil && rm.Type == "resize" {
					_ = sess.Resize(rm.Rows, rm.Cols)
				}
			}
		}
	}
}
