package game

import (
	"errors"
	"fmt"
	"strings"
)

// Validate is the command handler / rules layer. It checks that a command is
// legal given the current state and translates it into one or more events. It
// MUST NOT mutate state directly; the reducer applies the returned events.
func Validate(g *Game, cmd Command) ([]Event, error) {
	s := g.State
	switch cmd.Type {
	case CmdStartGame:
		return validateStartGame(g, cmd)
	case CmdDrawCard:
		return validateDrawCard(g, cmd)
	case CmdChargeMana:
		return validateChargeMana(g, cmd)
	case CmdPlayCreature:
		return validatePlayCreature(g, cmd)
	case CmdDeclareAttack:
		return validateDeclareAttack(g, cmd)
	case CmdDeclareBlocker:
		return validateDeclareBlocker(g, cmd)
	case CmdResolveBattle:
		return validateResolveBattle(g, cmd)
	case CmdBreakShield:
		return validateBreakShield(g, cmd)
	case CmdEndTurn:
		return validateEndTurn(g, cmd)
	default:
		_ = s
		return nil, fmt.Errorf("unknown command type: %s", cmd.Type)
	}
}

// ---- shared guards ----

func (g *Game) requirePlayer(playerID string) (*Player, error) {
	p, ok := g.State.Players[playerID]
	if !ok {
		return nil, fmt.Errorf("unknown player: %s", playerID)
	}
	return p, nil
}

func (g *Game) requireActive() error {
	if g.State.Status != StatusActive {
		return errors.New("game is not active")
	}
	return nil
}

func (g *Game) requireTurn(playerID string) error {
	if g.State.CurrentTurn != playerID {
		return errors.New("not your turn")
	}
	return nil
}

func (g *Game) requireNoPending() error {
	if g.State.Pending != nil {
		return errors.New("resolve the current attack first")
	}
	return nil
}

// ---- command handlers ----

func validateStartGame(g *Game, cmd Command) ([]Event, error) {
	s := g.State
	if s.Status != StatusWaiting {
		return nil, errors.New("game already started")
	}
	if len(s.PlayerOrder) < 2 {
		return nil, errors.New("need two players to start")
	}

	players := map[string]*Player{}
	for _, id := range s.PlayerOrder {
		existing := s.Players[id]
		p := NewPlayer(id, existing.Name)
		idGen := instanceIDGenerator(id)
		deck := BuildDeck(g.rng, idGen)

		// Deal shields from the top of the deck.
		p.Shields = append(p.Shields, deck[:StartingShields]...)
		deck = deck[StartingShields:]
		// Deal the opening hand.
		p.Hand = append(p.Hand, deck[:OpeningHand]...)
		deck = deck[OpeningHand:]
		p.Deck = deck

		players[id] = p
	}

	starter := s.PlayerOrder[0]
	data := GameStartedData{
		PlayerOrder:    append([]string(nil), s.PlayerOrder...),
		StartingPlayer: starter,
		Players:        players,
		ShieldCount:    StartingShields,
		HandCount:      OpeningHand,
	}
	events := []Event{g.newEvent(EvtGameStarted, starter, data)}

	// The starting player draws for their first turn. Decks are not yet applied
	// to g.State here, so read the freshly dealt deck from the players map.
	starterDeck := players[starter].Deck
	if len(starterDeck) == 0 {
		winner := s.PlayerOrder[1]
		events = append(events, g.newEvent(EvtGameWon, winner, GameWonData{WinnerID: winner, Reason: "deckout"}))
	} else {
		events = append(events, g.newEvent(EvtCardDrawn, starter, CardDrawnData{Card: starterDeck[0]}))
	}
	return events, nil
}

// turnStartDraw produces the draw event for the player whose turn is beginning.
// If their deck is empty they cannot draw and lose the game (deck-out).
func (g *Game) turnStartDraw(playerID string) Event {
	p := g.State.Players[playerID]
	if len(p.Deck) == 0 {
		winner := g.State.Opponent(playerID)
		return g.newEvent(EvtGameWon, winner, GameWonData{WinnerID: winner, Reason: "deckout"})
	}
	return g.newEvent(EvtCardDrawn, playerID, CardDrawnData{Card: p.Deck[0]})
}

func validateDrawCard(g *Game, cmd Command) ([]Event, error) {
	if err := g.requireActive(); err != nil {
		return nil, err
	}
	p, err := g.requirePlayer(cmd.PlayerID)
	if err != nil {
		return nil, err
	}
	if err := g.requireTurn(cmd.PlayerID); err != nil {
		return nil, err
	}
	if err := g.requireNoPending(); err != nil {
		return nil, err
	}
	if p.HasDrawn {
		return nil, errors.New("already drew this turn")
	}
	if len(p.Deck) == 0 {
		// Deck-out: the player who cannot draw loses.
		winner := g.State.Opponent(cmd.PlayerID)
		return []Event{g.newEvent(EvtGameWon, winner, GameWonData{WinnerID: winner, Reason: "deckout"})}, nil
	}
	top := p.Deck[0]
	return []Event{g.newEvent(EvtCardDrawn, cmd.PlayerID, CardDrawnData{Card: top})}, nil
}

func validateChargeMana(g *Game, cmd Command) ([]Event, error) {
	if err := g.requireActive(); err != nil {
		return nil, err
	}
	p, err := g.requirePlayer(cmd.PlayerID)
	if err != nil {
		return nil, err
	}
	if err := g.requireTurn(cmd.PlayerID); err != nil {
		return nil, err
	}
	if err := g.requireNoPending(); err != nil {
		return nil, err
	}
	if p.HasCharged {
		return nil, errors.New("already charged mana this turn")
	}
	if p.TurnPhase > PhaseMana {
		return nil, errors.New("too late to charge mana: you must charge before summoning, casting, or attacking")
	}
	var pl ChargeManaPayload
	if err := cmd.decode(&pl); err != nil {
		return nil, err
	}
	card := findCard(p.Hand, pl.CardID)
	if card == nil {
		return nil, errors.New("card not in hand")
	}
	return []Event{g.newEvent(EvtManaCharged, cmd.PlayerID, ManaChargedData{Card: *card})}, nil
}

func validatePlayCreature(g *Game, cmd Command) ([]Event, error) {
	if err := g.requireActive(); err != nil {
		return nil, err
	}
	p, err := g.requirePlayer(cmd.PlayerID)
	if err != nil {
		return nil, err
	}
	if err := g.requireTurn(cmd.PlayerID); err != nil {
		return nil, err
	}
	if err := g.requireNoPending(); err != nil {
		return nil, err
	}
	var pl PlayCreaturePayload
	if err := cmd.decode(&pl); err != nil {
		return nil, err
	}
	card := findCard(p.Hand, pl.CardID)
	if card == nil {
		return nil, errors.New("card not in hand")
	}
	if card.Type != TypeCreature {
		return nil, errors.New("only creatures can be played in the MVP")
	}
	if p.TurnPhase > PhaseSummon {
		return nil, errors.New("too late to summon: you have already moved on to spells or attacks this turn")
	}

	// Choose which untapped mana to tap, honouring the creature's civilization
	// requirements (e.g. a Fire creature needs at least one untapped Fire mana).
	tapped, err := selectManaPayment(p, card)
	if err != nil {
		return nil, err
	}
	return []Event{g.newEvent(EvtCreaturePlayed, cmd.PlayerID, CreaturePlayedData{Card: *card, TappedMana: tapped})}, nil
}

// selectManaPayment picks untapped mana instance ids to pay for card. It first
// reserves one mana for each civilization the card requires (a multicolor mana
// can satisfy one of its civilizations), then fills the remaining cost with any
// untapped mana. It returns an error describing what is missing if the cost or
// civilization requirements cannot be met.
func selectManaPayment(p *Player, card *Card) ([]string, error) {
	untapped := make([]*Card, 0, len(p.Mana))
	for i := range p.Mana {
		if !p.Mana[i].Tapped {
			untapped = append(untapped, &p.Mana[i])
		}
	}
	if len(untapped) < card.Cost {
		return nil, fmt.Errorf("not enough mana: need %d, have %d", card.Cost, len(untapped))
	}

	chosen := make(map[string]bool, card.Cost)

	// Reserve one mana per required civilization.
	for _, civ := range distinctCivs(card.Civilizations) {
		if manaCoversCiv(untapped, chosen, civ) {
			continue // already covered by a multicolor mana we picked
		}
		picked := false
		for _, m := range untapped {
			if chosen[m.InstanceID] {
				continue
			}
			if cardHasCiv(m, civ) {
				chosen[m.InstanceID] = true
				picked = true
				break
			}
		}
		if !picked {
			return nil, fmt.Errorf("need at least one untapped %s mana to summon %s", civ, card.Name)
		}
	}

	if len(chosen) > card.Cost {
		return nil, fmt.Errorf("not enough mana: %s needs %d mana covering %s", card.Name, card.Cost, strings.Join(distinctCivs(card.Civilizations), "/"))
	}

	// Fill the remaining cost with any untapped mana (stable order).
	tapped := make([]string, 0, card.Cost)
	for _, m := range untapped {
		if chosen[m.InstanceID] {
			tapped = append(tapped, m.InstanceID)
		}
	}
	for _, m := range untapped {
		if len(tapped) == card.Cost {
			break
		}
		if !chosen[m.InstanceID] {
			tapped = append(tapped, m.InstanceID)
		}
	}
	return tapped, nil
}

// distinctCivs returns the unique, non-empty civilizations in order.
func distinctCivs(civs []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(civs))
	for _, c := range civs {
		if c == "" || seen[c] {
			continue
		}
		seen[c] = true
		out = append(out, c)
	}
	return out
}

func cardHasCiv(c *Card, civ string) bool {
	for _, x := range c.Civilizations {
		if strings.EqualFold(x, civ) {
			return true
		}
	}
	return false
}

// manaCoversCiv reports whether an already-chosen mana card covers civ.
func manaCoversCiv(untapped []*Card, chosen map[string]bool, civ string) bool {
	for _, m := range untapped {
		if chosen[m.InstanceID] && cardHasCiv(m, civ) {
			return true
		}
	}
	return false
}

func validateDeclareAttack(g *Game, cmd Command) ([]Event, error) {
	if err := g.requireActive(); err != nil {
		return nil, err
	}
	p, err := g.requirePlayer(cmd.PlayerID)
	if err != nil {
		return nil, err
	}
	if err := g.requireTurn(cmd.PlayerID); err != nil {
		return nil, err
	}
	if err := g.requireNoPending(); err != nil {
		return nil, err
	}
	var pl DeclareAttackPayload
	if err := cmd.decode(&pl); err != nil {
		return nil, err
	}
	attacker := findCard(p.Battle, pl.AttackerID)
	if attacker == nil {
		return nil, errors.New("attacker not in your battle zone")
	}
	if attacker.Tapped {
		return nil, errors.New("creature is tapped and cannot attack")
	}
	if attacker.SummoningSick {
		return nil, errors.New("creature has summoning sickness")
	}

	defenderID := g.State.Opponent(cmd.PlayerID)
	defender := g.State.Players[defenderID]

	// Validate the target: empty = the opponent player, otherwise an opponent
	// creature. Creatures can only attack tapped creatures, unless the attacker
	// has the AttackUntapped ability.
	if pl.TargetID != "" {
		target := findCard(defender.Battle, pl.TargetID)
		if target == nil {
			return nil, errors.New("target creature not in opponent's battle zone")
		}
		if !target.Tapped && !attacker.HasAbility(AbilityAttackUntapped) {
			return nil, errors.New("you can only attack tapped creatures")
		}
	}

	pend := &PendingAttack{
		AttackerID: pl.AttackerID,
		AttackerPl: cmd.PlayerID,
		DefenderPl: defenderID,
		TargetID:   pl.TargetID,
	}

	events := []Event{g.newEvent(EvtAttackDeclared, cmd.PlayerID, AttackDeclaredData{
		AttackerID: pl.AttackerID,
		DefenderID: defenderID,
		TargetID:   pl.TargetID,
	})}

	// If the defender has no untapped blocker, the attack resolves immediately:
	// a shield breaks (or the attacker wins), or creature combat happens.
	if len(availableBlockers(defender)) == 0 {
		events = append(events, g.resolveOnTarget(pend)...)
	}
	// Otherwise the pending attack waits for the defender to block or decline.
	return events, nil
}

func validateDeclareBlocker(g *Game, cmd Command) ([]Event, error) {
	if err := g.requireActive(); err != nil {
		return nil, err
	}
	pend := g.State.Pending
	if pend == nil {
		return nil, errors.New("no attack to block")
	}
	if pend.Blocked {
		return nil, errors.New("a blocker was already declared")
	}
	if cmd.PlayerID != pend.DefenderPl {
		return nil, errors.New("only the defending player can respond to the attack")
	}
	def, err := g.requirePlayer(cmd.PlayerID)
	if err != nil {
		return nil, err
	}
	var pl DeclareBlockerPayload
	if err := cmd.decode(&pl); err != nil {
		return nil, err
	}

	// Empty blocker id means "do not block": the attack hits its target.
	if pl.BlockerID == "" {
		return g.resolveOnTarget(pend), nil
	}

	blocker := findCard(def.Battle, pl.BlockerID)
	if blocker == nil {
		return nil, errors.New("blocker not in your battle zone")
	}
	if !blocker.HasAbility(AbilityBlocker) {
		return nil, errors.New("creature does not have Blocker")
	}
	if blocker.Tapped {
		return nil, errors.New("blocker is tapped")
	}

	// The blocker intercepts the attack: it taps and fights the attacker
	// regardless of the original target.
	events := []Event{g.newEvent(EvtBlockerDeclared, cmd.PlayerID, BlockerDeclaredData{
		BlockerID:  pl.BlockerID,
		AttackerID: pend.AttackerID,
	})}
	events = append(events, g.combatEvents(pend.AttackerPl, pend.AttackerID, pend.DefenderPl, pl.BlockerID)...)
	return events, nil
}

// validateResolveBattle and validateBreakShield are retained for compatibility
// and scripted use; the normal flow resolves automatically via DeclareAttack /
// DeclareBlocker.
func validateResolveBattle(g *Game, cmd Command) ([]Event, error) {
	if err := g.requireActive(); err != nil {
		return nil, err
	}
	pend := g.State.Pending
	if pend == nil || pend.BlockerID == "" {
		return nil, errors.New("no blocked attack to resolve")
	}
	return g.combatEvents(pend.AttackerPl, pend.AttackerID, pend.DefenderPl, pend.BlockerID), nil
}

func validateBreakShield(g *Game, cmd Command) ([]Event, error) {
	if err := g.requireActive(); err != nil {
		return nil, err
	}
	pend := g.State.Pending
	if pend == nil {
		return nil, errors.New("no attack in progress")
	}
	if cmd.PlayerID != pend.AttackerPl && cmd.PlayerID != pend.DefenderPl {
		return nil, errors.New("not a participant in this attack")
	}
	return g.resolveOnTarget(pend), nil
}

// availableBlockers returns the defender's untapped creatures that currently
// have the Blocker ability (innate or granted).
func availableBlockers(p *Player) []*Card {
	var out []*Card
	for i := range p.Battle {
		c := &p.Battle[i]
		if !c.Tapped && c.HasAbility(AbilityBlocker) {
			out = append(out, c)
		}
	}
	return out
}

// resolveOnTarget produces the events for an unblocked attack hitting its
// original target: breaking a shield / winning against a player, or creature
// combat against a targeted creature.
func (g *Game) resolveOnTarget(pend *PendingAttack) []Event {
	if pend.TargetID == "" {
		def := g.State.Players[pend.DefenderPl]
		if len(def.Shields) == 0 {
			return []Event{g.newEvent(EvtGameWon, pend.AttackerPl, GameWonData{WinnerID: pend.AttackerPl, Reason: "direct attack"})}
		}
		shield := def.Shields[0]
		return []Event{g.newEvent(EvtShieldBroken, pend.AttackerPl, ShieldBrokenData{OwnerID: pend.DefenderPl, Card: shield, Attacker: pend.AttackerID})}
	}
	return g.combatEvents(pend.AttackerPl, pend.AttackerID, pend.DefenderPl, pend.TargetID)
}

// combatEvents resolves a fight between the attacking creature and a defending
// creature (a blocker or a targeted creature): the higher power survives, the
// lower is destroyed, and equal power destroys both.
func (g *Game) combatEvents(atkPl, atkID, defPl, defID string) []Event {
	atk := findCard(g.State.Players[atkPl].Battle, atkID)
	def := findCard(g.State.Players[defPl].Battle, defID)
	if atk == nil || def == nil {
		return []Event{g.newEvent(EvtBattleResolved, atkPl, BattleResolvedData{AttackerID: atkID, BlockerID: defID})}
	}

	attackerSurvive := atk.Power > def.Power
	defenderSurvive := def.Power > atk.Power

	var destroyed []string
	if !attackerSurvive {
		destroyed = append(destroyed, atk.InstanceID)
	}
	if !defenderSurvive {
		destroyed = append(destroyed, def.InstanceID)
	}

	events := []Event{g.newEvent(EvtBattleResolved, atkPl, BattleResolvedData{
		AttackerID:      atk.InstanceID,
		BlockerID:       def.InstanceID,
		DestroyedIDs:    destroyed,
		AttackerSurvive: attackerSurvive,
		BlockerSurvive:  defenderSurvive,
	})}
	if !attackerSurvive {
		events = append(events, g.newEvent(EvtCardMovedToGrave, atkPl, CardMovedToGraveyardData{OwnerID: atkPl, Card: *atk, From: ZoneBattle}))
	}
	if !defenderSurvive {
		events = append(events, g.newEvent(EvtCardMovedToGrave, defPl, CardMovedToGraveyardData{OwnerID: defPl, Card: *def, From: ZoneBattle}))
	}
	return events
}

func validateEndTurn(g *Game, cmd Command) ([]Event, error) {
	if err := g.requireActive(); err != nil {
		return nil, err
	}
	if _, err := g.requirePlayer(cmd.PlayerID); err != nil {
		return nil, err
	}
	if err := g.requireTurn(cmd.PlayerID); err != nil {
		return nil, err
	}
	if err := g.requireNoPending(); err != nil {
		return nil, err
	}
	next := g.State.Opponent(cmd.PlayerID)
	events := []Event{g.newEvent(EvtTurnEnded, cmd.PlayerID, TurnEndedData{
		EndedBy:    cmd.PlayerID,
		NextPlayer: next,
		TurnNumber: g.State.TurnNumber + 1,
	})}
	// The next player automatically draws at the start of their turn (or loses
	// to deck-out if they cannot). The deck is unchanged by TurnEnded, so it is
	// safe to read the next player's deck from the current state here.
	events = append(events, g.turnStartDraw(next))
	return events, nil
}
