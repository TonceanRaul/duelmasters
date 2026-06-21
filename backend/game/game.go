package game

import (
	"errors"
	"fmt"
	"math/rand"
	"time"
)

// GameStatus is the lifecycle phase of a game.
type GameStatus string

const (
	StatusWaiting  GameStatus = "waiting"  // waiting for a second player
	StatusActive   GameStatus = "active"   // in progress
	StatusFinished GameStatus = "finished" // a winner has been decided
)

// Default setup constants.
const (
	StartingShields = 5
	OpeningHand     = 5
)

// PendingAttack tracks an in-progress attack awaiting a blocker decision. It is
// only set when the defender actually has an available blocker to choose from;
// otherwise the attack resolves immediately. It is nil when no attack is in
// flight.
type PendingAttack struct {
	AttackerID string `json:"attackerId"` // attacking creature instance id
	AttackerPl string `json:"attackerPlayer"`
	DefenderPl string `json:"defenderPlayer"`
	TargetID   string `json:"targetId"` // "" = player, else opponent creature instance id
	BlockerID  string `json:"blockerId"` // set once a blocker is declared
	Blocked    bool   `json:"blocked"`   // true once a blocker is declared
}

// GameState is the full, serializable state of a game. It is derived entirely
// from the ordered event log via the reducer.
type GameState struct {
	ID          string             `json:"id"`
	Status      GameStatus         `json:"status"`
	Players     map[string]*Player `json:"players"`
	PlayerOrder []string           `json:"playerOrder"`
	CurrentTurn string             `json:"currentTurn"`
	TurnNumber  int                `json:"turnNumber"`
	Pending     *PendingAttack     `json:"pendingAttack"`
	WinnerID    string             `json:"winnerId"`
}

// Opponent returns the id of the other player relative to playerID.
func (s *GameState) Opponent(playerID string) string {
	for _, id := range s.PlayerOrder {
		if id != playerID {
			return id
		}
	}
	return ""
}

// findCreatureOwner returns the player who owns the battle-zone creature with
// the given instance id, plus a pointer to that creature.
func (s *GameState) findCreatureOwner(instanceID string) (*Player, *Card) {
	for _, id := range s.PlayerOrder {
		p := s.Players[id]
		if c := findCard(p.Battle, instanceID); c != nil {
			return p, c
		}
	}
	return nil, nil
}

// Game wraps a GameState together with its event log and the metadata needed to
// keep building it (rng, sequence counter). The event log is the source of
// truth; State is the materialized view produced by the reducer.
type Game struct {
	ID    string
	State *GameState
	Log   []Event

	rng *rand.Rand
	seq int
}

// NewGame creates a game in the waiting state with its creator as player1.
func NewGame(id string, creatorID, creatorName string) *Game {
	st := &GameState{
		ID:          id,
		Status:      StatusWaiting,
		Players:     map[string]*Player{},
		PlayerOrder: []string{},
	}
	p := NewPlayer(creatorID, creatorName)
	st.Players[creatorID] = p
	st.PlayerOrder = append(st.PlayerOrder, creatorID)

	return &Game{
		ID:    id,
		State: st,
		Log:   []Event{},
		rng:   rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

// AddPlayer joins a second player to a waiting game.
func (g *Game) AddPlayer(playerID, name string) error {
	if g.State.Status != StatusWaiting {
		return errors.New("game is not accepting new players")
	}
	if len(g.State.PlayerOrder) >= 2 {
		return errors.New("game is full")
	}
	if _, ok := g.State.Players[playerID]; ok {
		return errors.New("player already joined")
	}
	g.State.Players[playerID] = NewPlayer(playerID, name)
	g.State.PlayerOrder = append(g.State.PlayerOrder, playerID)
	return nil
}

// nextEventID returns a unique, ordered event id for this game.
func (g *Game) nextEventID() string {
	g.seq++
	return fmt.Sprintf("%s-e%d", g.ID, g.seq)
}

// newEvent builds an event with metadata filled in.
func (g *Game) newEvent(t EventType, playerID string, data interface{}) Event {
	return Event{
		ID:        g.nextEventID(),
		Type:      t,
		GameID:    g.ID,
		PlayerID:  playerID,
		Data:      data,
		Timestamp: time.Now().UTC(),
	}
}

// Execute validates a command against the current state, then applies the
// resulting events to mutate state and append them to the log. This is the only
// public entry point for advancing a game.
func (g *Game) Execute(cmd Command) ([]Event, error) {
	events, err := Validate(g, cmd)
	if err != nil {
		return nil, err
	}
	for _, ev := range events {
		g.State = Apply(g.State, ev)
		g.Log = append(g.Log, ev)
	}
	return events, nil
}

// RebuildState reconstructs a GameState purely from an ordered event log,
// demonstrating that state is fully derived from events. The first event must
// be a GameStarted event carrying the player order.
func RebuildState(gameID string, log []Event) *GameState {
	st := &GameState{
		ID:      gameID,
		Status:  StatusWaiting,
		Players: map[string]*Player{},
	}
	for _, ev := range log {
		st = Apply(st, ev)
	}
	return st
}
