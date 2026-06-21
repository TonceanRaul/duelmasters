package main

import (
	"net/http"
	"sync"

	"github.com/gorilla/websocket"
)

// upgrader upgrades HTTP connections to websockets. The MVP allows any origin
// so the Vite dev server can connect during development.
var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

// hub keeps track of the websocket clients connected to a single game and
// pushes state snapshots to all of them.
type hub struct {
	mu      sync.Mutex
	clients map[*websocket.Conn]bool
}

func newHub() *hub {
	return &hub{clients: map[*websocket.Conn]bool{}}
}

func (h *hub) add(c *websocket.Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.clients[c] = true
}

func (h *hub) remove(c *websocket.Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.clients[c] {
		delete(h.clients, c)
		_ = c.Close()
	}
}

// broadcast sends a state snapshot to every connected client.
func (h *hub) broadcast(resp StateResponse) {
	h.mu.Lock()
	conns := make([]*websocket.Conn, 0, len(h.clients))
	for c := range h.clients {
		conns = append(conns, c)
	}
	h.mu.Unlock()

	msg := map[string]interface{}{"type": "state", "state": resp.State, "log": resp.Log}
	for _, c := range conns {
		if err := c.WriteJSON(msg); err != nil {
			h.remove(c)
		}
	}
}

// handleWS upgrades the connection, registers it with the game's hub, pushes the
// current state, and keeps the socket open until the client disconnects.
func (m *Manager) handleWS(w http.ResponseWriter, r *http.Request, mg *managedGame) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	mg.hub.add(conn)

	// Send the current snapshot immediately on connect.
	mg.mu.Lock()
	resp := snapshot(mg.game)
	mg.mu.Unlock()
	_ = conn.WriteJSON(map[string]interface{}{"type": "state", "state": resp.State, "log": resp.Log})

	// Read loop: we don't process inbound messages (commands go over HTTP), but
	// reading lets us detect disconnects.
	go func() {
		defer mg.hub.remove(conn)
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()
}
