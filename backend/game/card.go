package game

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math/rand"
	"strings"
)

// CardType enumerates the kinds of cards. Only Creature is fully playable in the
// MVP, but Spell and Cross Gear exist in the data model so they can be added.
type CardType string

const (
	TypeCreature CardType = "Creature"
	TypeSpell    CardType = "Spell"
	TypeCrossGear CardType = "Cross Gear"
)

// Ability is a simple keyword ability. For the MVP only "Blocker" has mechanical
// effect; other abilities are carried as rules text for display.
type Ability string

const (
	// AbilityBlocker: may tap to stop an attack and battle the attacker.
	AbilityBlocker Ability = "Blocker"
	// AbilityDoubleBreaker / AbilityTripleBreaker: breaks 2 / 3 shields on a hit.
	AbilityDoubleBreaker Ability = "DoubleBreaker"
	AbilityTripleBreaker Ability = "TripleBreaker"
	// AbilitySlayer: when it battles, the other creature is destroyed too.
	AbilitySlayer Ability = "Slayer"
	// AbilityShieldTrigger: may be played for free when broken from the shields.
	AbilityShieldTrigger Ability = "ShieldTrigger"
	// AbilityAttackUntapped lets a creature attack opponent creatures even while
	// they are untapped. Normally only tapped creatures can be attacked. No card
	// grants this yet; it is a hook for future cards/effects and works with the
	// granted-ability system.
	AbilityAttackUntapped Ability = "AttackUntapped"
)

// GrantedAbility is an ability given to a creature at runtime by a spell or
// another creature's effect, as opposed to the innate abilities printed on the
// card. UntilTurn controls expiry: the ability is active while the game's turn
// number is <= UntilTurn; a value of 0 means it never expires on its own. This
// lets effects like "this creature becomes a Blocker until your next turn" be
// modelled cleanly and pruned automatically as turns advance.
type GrantedAbility struct {
	Ability   Ability `json:"ability"`
	UntilTurn int     `json:"untilTurn"`
	Source    string  `json:"source,omitempty"`
}

// CardDef is the static definition of a card (the "blueprint"). It is loaded
// from the embedded cards.json database and carries no per-game runtime state.
type CardDef struct {
	DefID         string    `json:"defId"`
	Name          string    `json:"name"`
	Type          CardType  `json:"type"`
	Cost          int       `json:"cost"`
	Civilizations []string  `json:"civilizations"`
	Power         int       `json:"power"`
	Races         []string  `json:"races"`
	Abilities     []Ability `json:"abilities"`
	Text          string    `json:"text"`
	ImageURL      string    `json:"imageUrl"`
}

// HasAbility reports whether the definition includes the given innate ability.
func (d CardDef) HasAbility(a Ability) bool {
	for _, x := range d.Abilities {
		if x == a {
			return true
		}
	}
	return false
}

// Card is a concrete, in-game instance of a CardDef. It carries a unique
// InstanceID and per-instance runtime state (tapped / summoning sickness).
type Card struct {
	InstanceID    string    `json:"instanceId"`
	DefID         string    `json:"defId"`
	Name          string    `json:"name"`
	Type          CardType  `json:"type"`
	Cost          int       `json:"cost"`
	Civilization  string    `json:"civilization"`
	Civilizations []string  `json:"civilizations"`
	Power         int       `json:"power"`
	Races         []string  `json:"races"`
	Abilities     []Ability `json:"abilities"`        // innate, from the card definition
	Granted       []GrantedAbility `json:"granted"`   // temporary, from spells/effects
	Text          string    `json:"text"`
	ImageURL      string    `json:"imageUrl"`
	Tapped        bool      `json:"tapped"`
	SummoningSick bool      `json:"summoningSick"`
}

// HasAbility reports whether the card currently has the given ability, taking
// into account both innate abilities and any granted (temporary) abilities.
func (c Card) HasAbility(a Ability) bool {
	for _, x := range c.Abilities {
		if x == a {
			return true
		}
	}
	for _, g := range c.Granted {
		if g.Ability == a {
			return true
		}
	}
	return false
}

// GrantAbility adds a temporary ability to the card if it is not already present
// (innate or granted with an equal-or-later expiry).
func (c *Card) GrantAbility(a Ability, untilTurn int, source string) {
	for i, g := range c.Granted {
		if g.Ability == a {
			if untilTurn == 0 || untilTurn > g.UntilTurn {
				c.Granted[i].UntilTurn = untilTurn
			}
			return
		}
	}
	c.Granted = append(c.Granted, GrantedAbility{Ability: a, UntilTurn: untilTurn, Source: source})
}

// pruneGranted removes granted abilities that have expired as of currentTurn.
func (c *Card) pruneGranted(currentTurn int) {
	if len(c.Granted) == 0 {
		return
	}
	kept := c.Granted[:0]
	for _, g := range c.Granted {
		if g.UntilTurn == 0 || g.UntilTurn >= currentTurn {
			kept = append(kept, g)
		}
	}
	c.Granted = kept
}

// NewInstance builds a fresh Card instance from a definition with a unique id.
func (d CardDef) NewInstance(instanceID string) Card {
	return Card{
		InstanceID:    instanceID,
		DefID:         d.DefID,
		Name:          d.Name,
		Type:          d.Type,
		Cost:          d.Cost,
		Civilization:  strings.Join(d.Civilizations, "/"),
		Civilizations: append([]string(nil), d.Civilizations...),
		Power:         d.Power,
		Races:         append([]string(nil), d.Races...),
		Abilities:     append([]Ability(nil), d.Abilities...),
		Granted:       []GrantedAbility{},
		Text:          d.Text,
		ImageURL:      d.ImageURL,
	}
}

// cardsJSON is the merged card database produced by tools/buildcards.
//
//go:embed cards.json
var cardsJSON []byte

// abilityOverridesJSON holds hand-authored ability tweaks applied on top of the
// abilities detected from card text. See ability_overrides.json.
//
//go:embed ability_overrides.json
var abilityOverridesJSON []byte

// DefaultCards is the full card catalog loaded from the embedded database.
var DefaultCards []CardDef

// cardDefByID indexes the catalog for quick lookup.
var cardDefByID map[string]CardDef

func init() {
	if err := json.Unmarshal(cardsJSON, &DefaultCards); err != nil {
		panic("failed to load cards.json: " + err.Error())
	}
	applyAbilityOverrides(DefaultCards)
	cardDefByID = make(map[string]CardDef, len(DefaultCards))
	for _, d := range DefaultCards {
		cardDefByID[d.DefID] = d
	}
}

// abilityOverrides lets card abilities be set by hand. Each map is keyed by a
// card name or its defId (whichever you put in the file):
//   - Set replaces the card's entire ability list.
//   - Add unions the listed abilities in.
//   - Remove takes the listed abilities out.
// They are applied in that order, on top of the text-detected abilities.
type abilityOverrides struct {
	Set    map[string][]Ability `json:"set"`
	Add    map[string][]Ability `json:"add"`
	Remove map[string][]Ability `json:"remove"`
}

func applyAbilityOverrides(defs []CardDef) {
	var ov abilityOverrides
	if len(abilityOverridesJSON) > 0 {
		if err := json.Unmarshal(abilityOverridesJSON, &ov); err != nil {
			panic("failed to load ability_overrides.json: " + err.Error())
		}
	}
	applyOverrides(defs, ov)
}

func applyOverrides(defs []CardDef, ov abilityOverrides) {
	lookup := func(d CardDef, m map[string][]Ability) ([]Ability, bool) {
		if m == nil {
			return nil, false
		}
		if v, ok := m[d.DefID]; ok {
			return v, true
		}
		if v, ok := m[d.Name]; ok {
			return v, true
		}
		return nil, false
	}
	for i := range defs {
		d := &defs[i]
		if v, ok := lookup(*d, ov.Set); ok {
			d.Abilities = dedupeAbilities(v)
		}
		if v, ok := lookup(*d, ov.Add); ok {
			d.Abilities = dedupeAbilities(append(append([]Ability(nil), d.Abilities...), v...))
		}
		if v, ok := lookup(*d, ov.Remove); ok {
			d.Abilities = removeAbilities(d.Abilities, v)
		}
	}
}

func dedupeAbilities(in []Ability) []Ability {
	seen := map[Ability]bool{}
	out := make([]Ability, 0, len(in))
	for _, a := range in {
		if a == "" || seen[a] {
			continue
		}
		seen[a] = true
		out = append(out, a)
	}
	return out
}

func removeAbilities(in, drop []Ability) []Ability {
	skip := map[Ability]bool{}
	for _, a := range drop {
		skip[a] = true
	}
	out := make([]Ability, 0, len(in))
	for _, a := range in {
		if !skip[a] {
			out = append(out, a)
		}
	}
	return out
}

// CardDefByID returns the definition for a given DefID, if present.
func CardDefByID(defID string) (CardDef, bool) {
	d, ok := cardDefByID[defID]
	return d, ok
}

// CreatureDefs returns all creature definitions from the catalog.
func CreatureDefs() []CardDef {
	out := make([]CardDef, 0, len(DefaultCards))
	for _, d := range DefaultCards {
		if d.Type == TypeCreature && d.Power > 0 {
			out = append(out, d)
		}
	}
	return out
}

// BuildDeck creates a shuffled deck of real creature cards for a player. Only
// creatures are used since they are the playable card type in the MVP. idFn
// produces unique instance ids for the cards.
func BuildDeck(rng *rand.Rand, idFn func() string) []Card {
	creatures := CreatureDefs()
	const deckSize = 30

	deck := make([]Card, 0, deckSize)
	for i := 0; i < deckSize; i++ {
		def := creatures[rng.Intn(len(creatures))]
		deck = append(deck, def.NewInstance(idFn()))
	}

	rng.Shuffle(len(deck), func(i, j int) {
		deck[i], deck[j] = deck[j], deck[i]
	})
	return deck
}

// instanceIDGenerator returns a closure producing sequential unique ids using
// the provided prefix, e.g. "p1-c0", "p1-c1", ...
func instanceIDGenerator(prefix string) func() string {
	n := 0
	return func() string {
		id := fmt.Sprintf("%s-c%d", prefix, n)
		n++
		return id
	}
}
