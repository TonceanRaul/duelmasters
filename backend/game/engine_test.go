package game

import (
	"encoding/json"
	"testing"
)

// helper to run a command and fail the test on error.
func exec(t *testing.T, g *Game, cmd Command) []Event {
	t.Helper()
	evs, err := g.Execute(cmd)
	if err != nil {
		t.Fatalf("command %s failed: %v", cmd.Type, err)
	}
	return evs
}

func payload(t *testing.T, v interface{}) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func setupGame(t *testing.T) *Game {
	t.Helper()
	g := NewGame("game-test", "player1", "Alice")
	if err := g.AddPlayer("player2", "Bob"); err != nil {
		t.Fatal(err)
	}
	exec(t, g, Command{Type: CmdStartGame, PlayerID: "player2"})
	return g
}

func TestGameSetup(t *testing.T) {
	g := setupGame(t)
	if g.State.Status != StatusActive {
		t.Fatalf("expected active, got %s", g.State.Status)
	}
	starter := g.State.CurrentTurn
	for _, id := range g.State.PlayerOrder {
		p := g.State.Players[id]
		if len(p.Shields) != StartingShields {
			t.Errorf("%s: expected %d shields, got %d", id, StartingShields, len(p.Shields))
		}
		// The starting player auto-draws for turn 1, so has one extra card and
		// one fewer in the deck.
		// Deck of 30 minus 5 shields and 5 opening hand = 20; the starter draws
		// one more for turn 1.
		wantHand, wantDeck := OpeningHand, 20
		if id == starter {
			wantHand, wantDeck = OpeningHand+1, 19
		}
		if len(p.Hand) != wantHand {
			t.Errorf("%s: expected %d hand, got %d", id, wantHand, len(p.Hand))
		}
		if len(p.Deck) != wantDeck {
			t.Errorf("%s: expected %d deck, got %d", id, wantDeck, len(p.Deck))
		}
	}
}

func TestSummoningSicknessPreventsAttack(t *testing.T) {
	g := setupGame(t)
	p := g.State.Players["player1"]

	// Charge enough mana by playing several turns is complex; instead charge one
	// card and put a cheap creature in hand by force for the test.
	// Charge mana from hand.
	manaCard := p.Hand[0]
	exec(t, g, Command{Type: CmdChargeMana, PlayerID: "player1", Payload: payload(t, ChargeManaPayload{CardID: manaCard.InstanceID})})

	// Find a creature in hand costing <= available mana isn't guaranteed; just
	// force a 1-mana scenario by injecting a creature we control.
	// (Engine test focuses on rules, so we directly craft a playable creature.)
	cheap := CardDef{DefID: "x", Name: "Cheap", Type: TypeCreature, Cost: 1, Power: 1000, ImageURL: "x"}.NewInstance("p1-test")
	p.Hand = append(p.Hand, cheap)

	exec(t, g, Command{Type: CmdPlayCreature, PlayerID: "player1", Payload: payload(t, PlayCreaturePayload{CardID: "p1-test"})})

	// Attacking with a summoning-sick creature must fail.
	if _, err := g.Execute(Command{Type: CmdDeclareAttack, PlayerID: "player1", Payload: payload(t, DeclareAttackPayload{AttackerID: "p1-test"})}); err == nil {
		t.Fatal("expected summoning sickness to block the attack")
	}
}

func TestBlockerCombatAndShieldBreak(t *testing.T) {
	g := setupGame(t)
	p1 := g.State.Players["player1"]
	p2 := g.State.Players["player2"]

	// Give player1 a strong creature already in the battle zone (not sick).
	atk := CardDef{DefID: "atk", Name: "Big", Type: TypeCreature, Cost: 1, Power: 5000, ImageURL: "x"}.NewInstance("p1-atk")
	p1.Battle = append(p1.Battle, atk)
	// Give player2 a weaker blocker.
	blk := CardDef{DefID: "blk", Name: "Wall", Type: TypeCreature, Cost: 1, Power: 3000, Abilities: []Ability{AbilityBlocker}, ImageURL: "x"}.NewInstance("p2-blk")
	p2.Battle = append(p2.Battle, blk)

	// Attack; defender has a blocker so the attack waits. Block resolves combat.
	exec(t, g, Command{Type: CmdDeclareAttack, PlayerID: "player1", Payload: payload(t, DeclareAttackPayload{AttackerID: "p1-atk"})})
	if g.State.Pending == nil {
		t.Fatal("attack should be pending a block decision (defender has a blocker)")
	}
	exec(t, g, Command{Type: CmdDeclareBlocker, PlayerID: "player2", Payload: payload(t, DeclareBlockerPayload{BlockerID: "p2-blk"})})

	if findCard(g.State.Players["player2"].Battle, "p2-blk") != nil {
		t.Error("blocker should have been destroyed")
	}
	if len(g.State.Players["player2"].Graveyard) != 1 {
		t.Error("blocker should be in graveyard")
	}
	if findCard(g.State.Players["player1"].Battle, "p1-atk") == nil {
		t.Error("attacker should have survived")
	}
}

func TestUnblockedAttackBreaksShield(t *testing.T) {
	g := setupGame(t)
	p1 := g.State.Players["player1"]
	atk := CardDef{DefID: "atk", Name: "Big", Type: TypeCreature, Cost: 1, Power: 5000, ImageURL: "x"}.NewInstance("p1-atk")
	p1.Battle = append(p1.Battle, atk)

	beforeShields := len(g.State.Players["player2"].Shields)
	beforeHand := len(g.State.Players["player2"].Hand)

	// Defender has no blocker, so the attack breaks a shield automatically.
	exec(t, g, Command{Type: CmdDeclareAttack, PlayerID: "player1", Payload: payload(t, DeclareAttackPayload{AttackerID: "p1-atk"})})
	if g.State.Pending != nil {
		t.Fatal("attack should resolve immediately with no blocker available")
	}

	p2 := g.State.Players["player2"]
	if len(p2.Shields) != beforeShields-1 {
		t.Errorf("expected one less shield: %d -> %d", beforeShields, len(p2.Shields))
	}
	if len(p2.Hand) != beforeHand+1 {
		t.Errorf("broken shield should move to hand")
	}
}

func TestWinByDirectAttack(t *testing.T) {
	g := setupGame(t)
	p1 := g.State.Players["player1"]
	p2 := g.State.Players["player2"]
	p2.Shields = nil // no shields left

	atk := CardDef{DefID: "atk", Name: "Big", Type: TypeCreature, Cost: 1, Power: 5000, ImageURL: "x"}.NewInstance("p1-atk")
	p1.Battle = append(p1.Battle, atk)

	exec(t, g, Command{Type: CmdDeclareAttack, PlayerID: "player1", Payload: payload(t, DeclareAttackPayload{AttackerID: "p1-atk"})})

	if g.State.Status != StatusFinished {
		t.Fatal("game should be finished")
	}
	if g.State.WinnerID != "player1" {
		t.Fatalf("player1 should win, got %s", g.State.WinnerID)
	}
}

func TestCivilizationManaRequirement(t *testing.T) {
	g := setupGame(t)
	p1 := g.State.Players["player1"]

	fire := CardDef{DefID: "fc", Name: "Fire Bird", Type: TypeCreature, Cost: 2, Power: 2000, Civilizations: []string{"Fire"}, ImageURL: "x"}
	p1.Hand = []Card{fire.NewInstance("p1-fire")}

	water := CardDef{DefID: "w", Name: "Aqua", Type: TypeCreature, Cost: 1, Civilizations: []string{"Water"}, ImageURL: "x"}
	nature := CardDef{DefID: "n", Name: "Tree", Type: TypeCreature, Cost: 1, Civilizations: []string{"Nature"}, ImageURL: "x"}
	p1.Mana = []Card{water.NewInstance("m-w"), nature.NewInstance("m-n")}

	// Enough total mana (2) but no Fire mana: must fail.
	if _, err := g.Execute(Command{Type: CmdPlayCreature, PlayerID: "player1", Payload: payload(t, PlayCreaturePayload{CardID: "p1-fire"})}); err == nil {
		t.Fatal("expected failure summoning a Fire creature with no Fire mana")
	}

	// Add a Fire mana; now it can be summoned.
	fireMana := CardDef{DefID: "fm", Name: "Flame", Type: TypeCreature, Cost: 1, Civilizations: []string{"Fire"}, ImageURL: "x"}
	p1.Mana = append(p1.Mana, fireMana.NewInstance("m-f"))

	exec(t, g, Command{Type: CmdPlayCreature, PlayerID: "player1", Payload: payload(t, PlayCreaturePayload{CardID: "p1-fire"})})

	if findCard(g.State.Players["player1"].Battle, "p1-fire") == nil {
		t.Fatal("creature should have been summoned once Fire mana was available")
	}
	fm := findCard(g.State.Players["player1"].Mana, "m-f")
	if fm == nil || !fm.Tapped {
		t.Error("the Fire mana must be tapped to satisfy the civilization requirement")
	}
	tapped := 0
	for _, m := range g.State.Players["player1"].Mana {
		if m.Tapped {
			tapped++
		}
	}
	if tapped != 2 {
		t.Errorf("expected exactly 2 mana tapped for a cost-2 creature, got %d", tapped)
	}
}

func TestAbilityOverrides(t *testing.T) {
	defs := []CardDef{
		{DefID: "u1", Name: "Wrongly Flagged", Abilities: []Ability{AbilityBlocker}},
		{DefID: "u2", Name: "Needs Slayer", Abilities: []Ability{}},
		{DefID: "u3", Name: "Full Reset", Abilities: []Ability{AbilityBlocker}},
	}
	ov := abilityOverrides{
		Set:    map[string][]Ability{"u3": {AbilityDoubleBreaker, AbilityDoubleBreaker}},
		Add:    map[string][]Ability{"Needs Slayer": {AbilitySlayer}},
		Remove: map[string][]Ability{"Wrongly Flagged": {AbilityBlocker}},
	}
	applyOverrides(defs, ov)

	if defs[0].HasAbility(AbilityBlocker) {
		t.Error("remove override should have stripped Blocker")
	}
	if !defs[1].HasAbility(AbilitySlayer) {
		t.Error("add override should have granted Slayer")
	}
	if defs[2].HasAbility(AbilityBlocker) || !defs[2].HasAbility(AbilityDoubleBreaker) {
		t.Error("set override should have replaced abilities")
	}
	if len(defs[2].Abilities) != 1 {
		t.Errorf("set override should dedupe, got %v", defs[2].Abilities)
	}
}

func TestStrictTurnPhases(t *testing.T) {
	g := setupGame(t)
	p1 := g.State.Players["player1"]

	atk := CardDef{DefID: "a", Name: "Attacker", Type: TypeCreature, Cost: 1, Power: 5000, Civilizations: []string{"Fire"}, ImageURL: "x"}.NewInstance("p1-atk")
	p1.Battle = []Card{atk}
	fireMana := CardDef{DefID: "fm", Name: "Flame", Type: TypeCreature, Cost: 1, Civilizations: []string{"Fire"}, ImageURL: "x"}
	p1.Mana = []Card{fireMana.NewInstance("m1"), fireMana.NewInstance("m2")}
	fire := CardDef{DefID: "f", Name: "Fire Bug", Type: TypeCreature, Cost: 1, Power: 1000, Civilizations: []string{"Fire"}, ImageURL: "x"}
	p1.Hand = []Card{fire.NewInstance("p1-fire"), fire.NewInstance("p1-fire2")}

	// Summon a creature: advances into the summon phase.
	exec(t, g, Command{Type: CmdPlayCreature, PlayerID: "player1", Payload: payload(t, PlayCreaturePayload{CardID: "p1-fire"})})
	if g.State.Players["player1"].TurnPhase != PhaseSummon {
		t.Fatalf("expected summon phase, got %d", g.State.Players["player1"].TurnPhase)
	}

	// Charging mana after summoning is no longer allowed.
	if _, err := g.Execute(Command{Type: CmdChargeMana, PlayerID: "player1", Payload: payload(t, ChargeManaPayload{CardID: "p1-fire2"})}); err == nil {
		t.Fatal("charging mana after summoning should be rejected")
	}

	// Attack: advances into the attack phase (no blocker, breaks a shield).
	exec(t, g, Command{Type: CmdDeclareAttack, PlayerID: "player1", Payload: payload(t, DeclareAttackPayload{AttackerID: "p1-atk"})})
	if g.State.Players["player1"].TurnPhase != PhaseAttack {
		t.Fatalf("expected attack phase, got %d", g.State.Players["player1"].TurnPhase)
	}

	// Summoning after attacking is no longer allowed (mana is still available).
	if _, err := g.Execute(Command{Type: CmdPlayCreature, PlayerID: "player1", Payload: payload(t, PlayCreaturePayload{CardID: "p1-fire2"})}); err == nil {
		t.Fatal("summoning after attacking should be rejected")
	}

	// After ending the turn and coming back, the phase resets so mana can be
	// charged again.
	exec(t, g, Command{Type: CmdEndTurn, PlayerID: "player1"})
	exec(t, g, Command{Type: CmdEndTurn, PlayerID: "player2"})
	if g.State.Players["player1"].TurnPhase != PhaseMana {
		t.Errorf("turn phase should reset to mana at turn start, got %d", g.State.Players["player1"].TurnPhase)
	}
}

func TestAttackCreatureCombat(t *testing.T) {
	g := setupGame(t)
	p1 := g.State.Players["player1"]
	p2 := g.State.Players["player2"]

	atk := CardDef{DefID: "atk", Name: "Big", Type: TypeCreature, Cost: 1, Power: 5000, ImageURL: "x"}.NewInstance("p1-atk")
	p1.Battle = append(p1.Battle, atk)
	// A non-blocker target creature so the attack resolves without a block step.
	// It must be tapped to be a legal attack target.
	tgt := CardDef{DefID: "tgt", Name: "Weak", Type: TypeCreature, Cost: 1, Power: 3000, ImageURL: "x"}.NewInstance("p2-tgt")
	tgt.Tapped = true
	p2.Battle = append(p2.Battle, tgt)

	// Attacking an untapped creature is illegal.
	untapped := CardDef{DefID: "u", Name: "Fresh", Type: TypeCreature, Cost: 1, Power: 1000, ImageURL: "x"}.NewInstance("p2-untapped")
	p2.Battle = append(p2.Battle, untapped)
	if _, err := g.Execute(Command{Type: CmdDeclareAttack, PlayerID: "player1", Payload: payload(t, DeclareAttackPayload{AttackerID: "p1-atk", TargetID: "p2-untapped"})}); err == nil {
		t.Fatal("attacking an untapped creature should be rejected")
	}

	exec(t, g, Command{Type: CmdDeclareAttack, PlayerID: "player1", Payload: payload(t, DeclareAttackPayload{AttackerID: "p1-atk", TargetID: "p2-tgt"})})

	if g.State.Pending != nil {
		t.Fatal("creature attack should resolve immediately (no blocker)")
	}
	if findCard(g.State.Players["player2"].Battle, "p2-tgt") != nil {
		t.Error("weaker targeted creature should be destroyed")
	}
	if findCard(g.State.Players["player1"].Battle, "p1-atk") == nil {
		t.Error("stronger attacker should survive")
	}
	// Shields untouched when attacking a creature.
	if len(g.State.Players["player2"].Shields) != StartingShields {
		t.Error("attacking a creature must not break shields")
	}
}

func TestGrantedBlockerCanBlockThenExpires(t *testing.T) {
	g := setupGame(t)
	p1 := g.State.Players["player1"]
	p2 := g.State.Players["player2"]

	atk := CardDef{DefID: "atk", Name: "Big", Type: TypeCreature, Cost: 1, Power: 5000, ImageURL: "x"}.NewInstance("p1-atk")
	p1.Battle = append(p1.Battle, atk)
	// A plain creature with no innate Blocker.
	grunt := CardDef{DefID: "grunt", Name: "Grunt", Type: TypeCreature, Cost: 1, Power: 6000, ImageURL: "x"}.NewInstance("p2-grunt")
	p2.Battle = append(p2.Battle, grunt)

	// Without Blocker, an attack on the player resolves immediately.
	if availableBlockers(p2) != nil {
		t.Fatal("grunt should not be a blocker yet")
	}

	// Grant Blocker until the current turn ends.
	g.State = Apply(g.State, g.newEvent(EvtAbilityGranted, "player2", AbilityGrantedData{
		OwnerID: "player2", TargetID: "p2-grunt", Ability: AbilityBlocker, UntilTurn: g.State.TurnNumber, Source: "test-spell",
	}))

	if !findCard(g.State.Players["player2"].Battle, "p2-grunt").HasAbility(AbilityBlocker) {
		t.Fatal("granted Blocker should be active")
	}

	// Now the attack waits for a block decision, and the granted blocker can block.
	exec(t, g, Command{Type: CmdDeclareAttack, PlayerID: "player1", Payload: payload(t, DeclareAttackPayload{AttackerID: "p1-atk"})})
	if g.State.Pending == nil {
		t.Fatal("attack should be pending: granted blocker is available")
	}
	exec(t, g, Command{Type: CmdDeclareBlocker, PlayerID: "player2", Payload: payload(t, DeclareBlockerPayload{BlockerID: "p2-grunt"})})
	// 6000 grunt beats 5000 attacker.
	if findCard(g.State.Players["player1"].Battle, "p1-atk") != nil {
		t.Error("attacker should be destroyed by stronger granted blocker")
	}

	// End both turns; the granted ability should have expired by player2's turn.
	exec(t, g, Command{Type: CmdEndTurn, PlayerID: "player1"})
	c := findCard(g.State.Players["player2"].Battle, "p2-grunt")
	if c != nil && c.HasAbility(AbilityBlocker) {
		t.Error("granted Blocker should have expired after the turn ended")
	}
}

func TestRebuildFromEvents(t *testing.T) {
	g := setupGame(t)
	// Play a few actions.
	p1 := g.State.Players["player1"]
	mana := p1.Hand[0]
	exec(t, g, Command{Type: CmdChargeMana, PlayerID: "player1", Payload: payload(t, ChargeManaPayload{CardID: mana.InstanceID})})
	exec(t, g, Command{Type: CmdEndTurn, PlayerID: "player1"})

	rebuilt := RebuildState(g.ID, g.Log)
	if rebuilt.CurrentTurn != g.State.CurrentTurn {
		t.Errorf("turn mismatch: %s vs %s", rebuilt.CurrentTurn, g.State.CurrentTurn)
	}
	if len(rebuilt.Players["player1"].Mana) != len(g.State.Players["player1"].Mana) {
		t.Errorf("mana zone mismatch after rebuild")
	}
	if rebuilt.TurnNumber != g.State.TurnNumber {
		t.Errorf("turn number mismatch: %d vs %d", rebuilt.TurnNumber, g.State.TurnNumber)
	}
}
