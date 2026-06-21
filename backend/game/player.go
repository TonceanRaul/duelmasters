package game

// Turn phases enforce a strict action order during a player's turn:
// draw -> charge mana -> summon creatures -> cast spells -> attack. A player can
// only perform actions for the current phase or advance forward, never go back
// (e.g. once you attack you can no longer summon or charge mana).
const (
	PhaseMana   = 0 // may charge mana (and has not summoned/cast/attacked yet)
	PhaseSummon = 1 // may summon creatures
	PhaseSpell  = 2 // may cast spells
	PhaseAttack = 3 // may attack
)

// Player holds all per-player zones and state. Cards live as values inside the
// zone slices; a card exists in exactly one zone at a time.
type Player struct {
	ID   string `json:"id"`
	Name string `json:"name"`

	Deck      []Card `json:"deck"`
	Hand      []Card `json:"hand"`
	Battle    []Card `json:"battle"`
	Mana      []Card `json:"mana"`
	Shields   []Card `json:"shields"`
	Graveyard []Card `json:"graveyard"`

	// Per-turn flags, reset on the owner's turn start.
	HasDrawn   bool `json:"hasDrawn"`
	HasCharged bool `json:"hasCharged"`
	// TurnPhase is the furthest phase reached this turn (see Phase* constants).
	// Actions belonging to an earlier phase are no longer allowed once it has
	// advanced.
	TurnPhase int `json:"turnPhase"`
}

// NewPlayer creates an empty player with the given id/name.
func NewPlayer(id, name string) *Player {
	return &Player{
		ID:        id,
		Name:      name,
		Deck:      []Card{},
		Hand:      []Card{},
		Battle:    []Card{},
		Mana:      []Card{},
		Shields:   []Card{},
		Graveyard: []Card{},
	}
}

// AvailableMana returns the number of untapped cards in the mana zone.
func (p *Player) AvailableMana() int {
	n := 0
	for _, c := range p.Mana {
		if !c.Tapped {
			n++
		}
	}
	return n
}

// zone returns a pointer to the slice backing the given zone.
func (p *Player) zone(z ZoneName) *[]Card {
	switch z {
	case ZoneDeck:
		return &p.Deck
	case ZoneHand:
		return &p.Hand
	case ZoneBattle:
		return &p.Battle
	case ZoneMana:
		return &p.Mana
	case ZoneShield:
		return &p.Shields
	case ZoneGraveyard:
		return &p.Graveyard
	}
	return nil
}
