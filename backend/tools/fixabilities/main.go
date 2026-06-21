// Command fixabilities recomputes the abilities array for every card in
// game/cards.json directly from each card's rules text, using the strict
// detection rule (see buildcards.detectAbilities). It runs fully offline so the
// card database can be corrected without re-downloading the source datasets.
//
// Usage (from the backend/ directory):
//
//	go run ./tools/fixabilities
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type card struct {
	DefID         string   `json:"defId"`
	Name          string   `json:"name"`
	Type          string   `json:"type"`
	Cost          int      `json:"cost"`
	Civilizations []string `json:"civilizations"`
	Power         int      `json:"power"`
	Races         []string `json:"races"`
	Abilities     []string `json:"abilities"`
	Text          string   `json:"text"`
	ImageURL      string   `json:"imageUrl"`
}

func detectAbilities(text string) []string {
	abilities := []string{}
	lower := strings.ToLower(text)
	// Each keyword is matched against its reminder text "Keyword (..." so we only
	// pick up the actual ability, not incidental mentions of the word.
	if strings.Contains(lower, "blocker (when") {
		// Covers both "Blocker (When..." and "Blocker (Whenever...".
		abilities = append(abilities, "Blocker")
	}
	if strings.Contains(lower, "triple breaker (") {
		abilities = append(abilities, "TripleBreaker")
	} else if strings.Contains(lower, "double breaker (") {
		abilities = append(abilities, "DoubleBreaker")
	}
	if strings.Contains(lower, "slayer (") {
		abilities = append(abilities, "Slayer")
	}
	if strings.Contains(lower, "shield trigger (") {
		abilities = append(abilities, "ShieldTrigger")
	}
	return abilities
}

func main() {
	path := filepath.Join("game", "cards.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		panic(err)
	}
	var cards []card
	if err := json.Unmarshal(raw, &cards); err != nil {
		panic(err)
	}

	before, after := 0, 0
	var added, removed []string
	for i := range cards {
		hadBlocker := contains(cards[i].Abilities, "Blocker")
		if hadBlocker {
			before++
		}
		cards[i].Abilities = detectAbilities(cards[i].Text)
		hasBlocker := contains(cards[i].Abilities, "Blocker")
		if hasBlocker {
			after++
		}
		if hadBlocker && !hasBlocker {
			removed = append(removed, cards[i].Name)
		}
		if !hadBlocker && hasBlocker {
			added = append(added, cards[i].Name)
		}
	}

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(cards); err != nil {
		panic(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		panic(err)
	}

	fmt.Printf("blockers: %d -> %d (removed %d, added %d)\n", before, after, len(removed), len(added))
	if len(removed) > 0 {
		fmt.Println("removed Blocker from:")
		for _, n := range removed {
			fmt.Printf("  - %s\n", n)
		}
	}
	if len(added) > 0 {
		fmt.Println("added Blocker to:")
		for _, n := range added {
			fmt.Printf("  + %s\n", n)
		}
	}
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}
