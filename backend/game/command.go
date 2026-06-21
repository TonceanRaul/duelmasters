package game

import "encoding/json"

// CommandType enumerates all player intents. Commands are validated against the
// rules and turned into events; they never mutate state directly.
type CommandType string

const (
	CmdStartGame      CommandType = "StartGame"
	CmdDrawCard       CommandType = "DrawCard"
	CmdChargeMana     CommandType = "ChargeMana"
	CmdPlayCreature   CommandType = "PlayCreature"
	CmdDeclareAttack  CommandType = "DeclareAttack"
	CmdDeclareBlocker CommandType = "DeclareBlocker"
	CmdResolveBattle  CommandType = "ResolveBattle"
	CmdBreakShield    CommandType = "BreakShield"
	CmdEndTurn        CommandType = "EndTurn"
)

// Command is a single intent issued by a player. Payload holds command-specific
// fields and is decoded on demand via the typed accessors below.
type Command struct {
	Type     CommandType     `json:"type"`
	PlayerID string          `json:"playerId"`
	Payload  json.RawMessage `json:"payload"`
}

// ChargeManaPayload selects a card in hand to move to the mana zone.
type ChargeManaPayload struct {
	CardID string `json:"cardId"`
}

// PlayCreaturePayload selects a creature in hand to summon.
type PlayCreaturePayload struct {
	CardID string `json:"cardId"`
}

// DeclareAttackPayload selects an attacking creature and a target. TargetID is
// empty to attack the opponent player directly, or the instance id of an
// opponent creature to attack that creature.
type DeclareAttackPayload struct {
	AttackerID string `json:"attackerId"`
	TargetID   string `json:"targetId"`
}

// DeclareBlockerPayload selects a creature to block with. An empty BlockerID
// means the defender chooses not to block (the attack hits its target).
type DeclareBlockerPayload struct {
	BlockerID string `json:"blockerId"`
}

// decode unmarshals the command payload into v, tolerating an empty payload.
func (c Command) decode(v interface{}) error {
	if len(c.Payload) == 0 {
		return nil
	}
	return json.Unmarshal(c.Payload, v)
}
