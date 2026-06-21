package game

import "time"

// EventType enumerates all events the engine can emit. Events are the only
// thing that mutates game state: commands are validated into events, and events
// are applied by the reducer. The full game state can be rebuilt by replaying
// the ordered list of events through the reducer.
type EventType string

const (
	EvtGameStarted         EventType = "GameStarted"
	EvtCardDrawn           EventType = "CardDrawn"
	EvtManaCharged         EventType = "ManaCharged"
	EvtCreaturePlayed      EventType = "CreaturePlayed"
	EvtAttackDeclared      EventType = "AttackDeclared"
	EvtBlockerDeclared     EventType = "BlockerDeclared"
	EvtBattleResolved      EventType = "BattleResolved"
	EvtShieldBroken        EventType = "ShieldBroken"
	EvtCardMovedToGrave    EventType = "CardMovedToGraveyard"
	EvtTurnEnded           EventType = "TurnEnded"
	EvtGameWon             EventType = "GameWon"
	EvtAbilityGranted      EventType = "AbilityGranted"
)

// Event is the immutable record of something that happened in a game. Every
// event carries a type, payload (Data), gameId, playerId and timestamp.
type Event struct {
	ID        string      `json:"id"`
	Type      EventType   `json:"type"`
	GameID    string      `json:"gameId"`
	PlayerID  string      `json:"playerId"`
	Data      interface{} `json:"data"`
	Timestamp time.Time   `json:"timestamp"`
}

// ---- Typed payloads ----
// Each payload struct corresponds to one EventType and is stored in Event.Data.

// GameStartedData describes the complete initial setup of a game. It carries
// each player's fully dealt zones (deck order, opening hand, shields) so that
// the entire game state can be rebuilt by replaying events from this point.
type GameStartedData struct {
	PlayerOrder    []string           `json:"playerOrder"`
	StartingPlayer string             `json:"startingPlayer"`
	Players        map[string]*Player `json:"players"`
	ShieldCount    int                `json:"shieldCount"`
	HandCount      int                `json:"handCount"`
}

// CardDrawnData records a card moving from deck to hand.
type CardDrawnData struct {
	Card Card `json:"card"`
}

// ManaChargedData records a card moving from hand to the mana zone.
type ManaChargedData struct {
	Card Card `json:"card"`
}

// CreaturePlayedData records a creature being summoned to the battle zone and
// which mana instance ids were tapped to pay for it.
type CreaturePlayedData struct {
	Card       Card     `json:"card"`
	TappedMana []string `json:"tappedMana"`
}

// AttackDeclaredData records an attack. TargetID is empty when attacking the
// opponent player directly, or the instance id of an opponent creature when
// attacking a creature.
type AttackDeclaredData struct {
	AttackerID string `json:"attackerId"`
	DefenderID string `json:"defenderId"`
	TargetID   string `json:"targetId"`
}

// AbilityGrantedData records a temporary ability being granted to a creature
// (e.g. by a spell). UntilTurn controls expiry (see GrantedAbility).
type AbilityGrantedData struct {
	OwnerID   string  `json:"ownerId"`
	TargetID  string  `json:"targetId"`
	Ability   Ability `json:"ability"`
	UntilTurn int     `json:"untilTurn"`
	Source    string  `json:"source"`
}

// BlockerDeclaredData records a defender blocking with a creature.
type BlockerDeclaredData struct {
	BlockerID  string `json:"blockerId"`
	AttackerID string `json:"attackerId"`
}

// BattleResolvedData records the outcome of attacker vs blocker combat.
type BattleResolvedData struct {
	AttackerID      string   `json:"attackerId"`
	BlockerID       string   `json:"blockerId"`
	DestroyedIDs    []string `json:"destroyedIds"`
	AttackerSurvive bool     `json:"attackerSurvived"`
	BlockerSurvive  bool     `json:"blockerSurvived"`
}

// ShieldBrokenData records a shield being broken and sent to its owner's hand.
type ShieldBrokenData struct {
	OwnerID  string `json:"ownerId"`
	Card     Card   `json:"card"`
	Attacker string `json:"attackerId"`
}

// CardMovedToGraveyardData records a card moving to a graveyard.
type CardMovedToGraveyardData struct {
	OwnerID string `json:"ownerId"`
	Card    Card   `json:"card"`
	From    ZoneName `json:"from"`
}

// TurnEndedData records the end of a turn and who plays next.
type TurnEndedData struct {
	EndedBy    string `json:"endedBy"`
	NextPlayer string `json:"nextPlayer"`
	TurnNumber int    `json:"turnNumber"`
}

// GameWonData records the winner of the game.
type GameWonData struct {
	WinnerID string `json:"winnerId"`
	Reason   string `json:"reason"`
}
