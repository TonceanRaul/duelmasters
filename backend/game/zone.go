package game

// ZoneName identifies one of the player's zones.
type ZoneName string

const (
	ZoneDeck      ZoneName = "deck"
	ZoneHand      ZoneName = "hand"
	ZoneBattle    ZoneName = "battle"
	ZoneMana      ZoneName = "mana"
	ZoneShield    ZoneName = "shield"
	ZoneGraveyard ZoneName = "graveyard"
)

// removeCardByInstance removes the card with the given instance id from the
// slice and returns the removed card plus the new slice. found is false if the
// card was not present.
func removeCardByInstance(cards []Card, instanceID string) (Card, []Card, bool) {
	for i, c := range cards {
		if c.InstanceID == instanceID {
			out := make([]Card, 0, len(cards)-1)
			out = append(out, cards[:i]...)
			out = append(out, cards[i+1:]...)
			return c, out, true
		}
	}
	return Card{}, cards, false
}

// findCard returns a pointer to the card with the given instance id in the
// slice, or nil if not found. The pointer is valid as long as the slice is not
// reallocated.
func findCard(cards []Card, instanceID string) *Card {
	for i := range cards {
		if cards[i].InstanceID == instanceID {
			return &cards[i]
		}
	}
	return nil
}
