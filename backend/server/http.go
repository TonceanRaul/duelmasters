package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"

	"duelmasters/game"
)

// managedGame couples a game with concurrency control and its set of connected
// websocket clients.
type managedGame struct {
	mu   sync.Mutex
	game *game.Game
	hub  *hub
}

// Manager is the in-memory store of all active games. It is safe for concurrent
// use.
type Manager struct {
	mu    sync.RWMutex
	games map[string]*managedGame
	seq   int
}

// NewManager creates an empty game manager.
func NewManager() *Manager {
	return &Manager{games: map[string]*managedGame{}}
}

func (m *Manager) get(id string) (*managedGame, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	mg, ok := m.games[id]
	return mg, ok
}

// nextGameID returns a unique, human-friendly game id.
func (m *Manager) nextGameID() string {
	m.seq++
	return fmt.Sprintf("game-%d", m.seq)
}

// StateResponse is the JSON payload returned to clients describing a game.
type StateResponse struct {
	State *game.GameState `json:"state"`
	Log   []game.Event    `json:"log"`
}

func snapshot(g *game.Game) StateResponse {
	return StateResponse{State: g.State, Log: g.Log}
}

// Routes registers all HTTP handlers on a new mux.
func (m *Manager) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/games", m.handleGames)        // POST: create
	mux.HandleFunc("/games/", m.handleGameByID)    // /games/{id}[/join|/commands|/ws]
	return withCORS(mux)
}

func (m *Manager) handleGames(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "use POST to create a game")
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if body.Name == "" {
		body.Name = "Player 1"
	}

	m.mu.Lock()
	id := m.nextGameID()
	const creatorID = "player1"
	g := game.NewGame(id, creatorID, body.Name)
	m.games[id] = &managedGame{game: g, hub: newHub()}
	m.mu.Unlock()

	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"gameId":   id,
		"playerId": creatorID,
		"state":    snapshot(g),
	})
}

// handleGameByID dispatches /games/{id} and its sub-resources.
func (m *Manager) handleGameByID(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/games/")
	parts := strings.Split(rest, "/")
	if len(parts) == 0 || parts[0] == "" {
		writeError(w, http.StatusNotFound, "game id required")
		return
	}
	id := parts[0]
	mg, ok := m.get(id)
	if !ok {
		writeError(w, http.StatusNotFound, "game not found")
		return
	}

	switch {
	case len(parts) == 1: // GET /games/{id}
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "use GET")
			return
		}
		mg.mu.Lock()
		resp := snapshot(mg.game)
		mg.mu.Unlock()
		writeJSON(w, http.StatusOK, resp)

	case parts[1] == "join":
		m.handleJoin(w, r, mg)

	case parts[1] == "commands":
		m.handleCommand(w, r, mg)

	case parts[1] == "ws":
		m.handleWS(w, r, mg)

	default:
		writeError(w, http.StatusNotFound, "unknown resource")
	}
}

func (m *Manager) handleJoin(w http.ResponseWriter, r *http.Request, mg *managedGame) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "use POST")
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if body.Name == "" {
		body.Name = "Player 2"
	}

	mg.mu.Lock()
	defer mg.mu.Unlock()

	const joinerID = "player2"
	if err := mg.game.AddPlayer(joinerID, body.Name); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	// Auto-start the game once both players are present.
	if _, err := mg.game.Execute(game.Command{Type: game.CmdStartGame, PlayerID: joinerID}); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to start game: "+err.Error())
		return
	}

	resp := snapshot(mg.game)
	go mg.hub.broadcast(resp)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"gameId":   mg.game.ID,
		"playerId": joinerID,
		"state":    resp,
	})
}

func (m *Manager) handleCommand(w http.ResponseWriter, r *http.Request, mg *managedGame) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "use POST")
		return
	}
	var cmd game.Command
	if err := json.NewDecoder(r.Body).Decode(&cmd); err != nil {
		writeError(w, http.StatusBadRequest, "invalid command body: "+err.Error())
		return
	}

	mg.mu.Lock()
	events, err := mg.game.Execute(cmd)
	resp := snapshot(mg.game)
	mg.mu.Unlock()

	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	go mg.hub.broadcast(resp)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"events": events,
		"state":  resp,
	})
}

// ---- helpers ----

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
