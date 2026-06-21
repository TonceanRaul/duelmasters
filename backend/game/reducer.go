package game

// Apply is the reducer: it takes a state and an event and returns the new
// state. Events are the only mechanism that mutates game state. Apply must be
// deterministic so that replaying a log reproduces the same state.
//
// For simplicity the reducer mutates the passed-in state in place and returns
// it; callers that need immutability can clone beforehand.
func Apply(s *GameState, ev Event) *GameState {
	switch ev.Type {
	case EvtGameStarted:
		d := ev.Data.(GameStartedData)
		s.PlayerOrder = append([]string(nil), d.PlayerOrder...)
		s.Players = map[string]*Player{}
		for id, p := range d.Players {
			cp := *p
			s.Players[id] = &cp
		}
		s.Status = StatusActive
		s.CurrentTurn = d.StartingPlayer
		s.TurnNumber = 1
		s.Pending = nil

	case EvtCardDrawn:
		d := ev.Data.(CardDrawnData)
		p := s.Players[ev.PlayerID]
		// Remove from top of deck (by instance id to be replay-safe).
		if _, rest, ok := removeCardByInstance(p.Deck, d.Card.InstanceID); ok {
			p.Deck = rest
		}
		p.Hand = append(p.Hand, d.Card)
		p.HasDrawn = true

	case EvtManaCharged:
		d := ev.Data.(ManaChargedData)
		p := s.Players[ev.PlayerID]
		if card, rest, ok := removeCardByInstance(p.Hand, d.Card.InstanceID); ok {
			p.Hand = rest
			card.Tapped = false
			p.Mana = append(p.Mana, card)
		}
		p.HasCharged = true

	case EvtCreaturePlayed:
		d := ev.Data.(CreaturePlayedData)
		p := s.Players[ev.PlayerID]
		// Tap the mana used to pay for it.
		for _, mid := range d.TappedMana {
			if mc := findCard(p.Mana, mid); mc != nil {
				mc.Tapped = true
			}
		}
		if card, rest, ok := removeCardByInstance(p.Hand, d.Card.InstanceID); ok {
			p.Hand = rest
			card.Tapped = false
			card.SummoningSick = true // cannot attack the turn it is played
			p.Battle = append(p.Battle, card)
		}
		// Summoning advances the turn into the summon phase: mana can no longer
		// be charged afterwards.
		if p.TurnPhase < PhaseSummon {
			p.TurnPhase = PhaseSummon
		}

	case EvtAttackDeclared:
		d := ev.Data.(AttackDeclaredData)
		atk := s.Players[ev.PlayerID]
		if c := findCard(atk.Battle, d.AttackerID); c != nil {
			c.Tapped = true
		}
		// Attacking advances into the attack phase: no more charging or summoning.
		if atk.TurnPhase < PhaseAttack {
			atk.TurnPhase = PhaseAttack
		}
		s.Pending = &PendingAttack{
			AttackerID: d.AttackerID,
			AttackerPl: ev.PlayerID,
			DefenderPl: d.DefenderID,
			TargetID:   d.TargetID,
		}

	case EvtBlockerDeclared:
		d := ev.Data.(BlockerDeclaredData)
		if s.Pending != nil {
			s.Pending.BlockerID = d.BlockerID
			s.Pending.Blocked = true
		}
		// Tap the blocker.
		if def := s.Players[ev.PlayerID]; def != nil {
			if c := findCard(def.Battle, d.BlockerID); c != nil {
				c.Tapped = true
			}
		}

	case EvtBattleResolved:
		// Destruction is recorded by separate CardMovedToGraveyard events; the
		// battle simply clears the pending attack.
		s.Pending = nil

	case EvtShieldBroken:
		d := ev.Data.(ShieldBrokenData)
		owner := s.Players[d.OwnerID]
		if card, rest, ok := removeCardByInstance(owner.Shields, d.Card.InstanceID); ok {
			owner.Shields = rest
			p := card
			p.Tapped = false
			owner.Hand = append(owner.Hand, p) // broken shields go to hand
		}
		s.Pending = nil

	case EvtCardMovedToGrave:
		d := ev.Data.(CardMovedToGraveyardData)
		owner := s.Players[d.OwnerID]
		src := owner.zone(d.From)
		if src != nil {
			if card, rest, ok := removeCardByInstance(*src, d.Card.InstanceID); ok {
				*src = rest
				card.Tapped = false
				card.SummoningSick = false
				owner.Graveyard = append(owner.Graveyard, card)
			}
		}

	case EvtAbilityGranted:
		d := ev.Data.(AbilityGrantedData)
		if owner := s.Players[d.OwnerID]; owner != nil {
			if c := findCard(owner.Battle, d.TargetID); c != nil {
				c.GrantAbility(d.Ability, d.UntilTurn, d.Source)
			}
		}

	case EvtTurnEnded:
		d := ev.Data.(TurnEndedData)
		s.CurrentTurn = d.NextPlayer
		s.TurnNumber = d.TurnNumber
		s.Pending = nil
		// Expire any temporary abilities that have run out across both players.
		for _, id := range s.PlayerOrder {
			p := s.Players[id]
			for i := range p.Battle {
				p.Battle[i].pruneGranted(d.TurnNumber)
			}
		}
		// Untap the new active player's cards and clear summoning sickness.
		np := s.Players[d.NextPlayer]
		if np != nil {
			for i := range np.Battle {
				np.Battle[i].Tapped = false
				np.Battle[i].SummoningSick = false
			}
			for i := range np.Mana {
				np.Mana[i].Tapped = false
			}
			np.HasDrawn = false
			np.HasCharged = false
			np.TurnPhase = PhaseMana
		}

	case EvtGameWon:
		d := ev.Data.(GameWonData)
		s.Status = StatusFinished
		s.WinnerID = d.WinnerID
		s.Pending = nil
	}

	return s
}
