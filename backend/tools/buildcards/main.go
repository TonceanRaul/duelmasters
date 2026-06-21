// Command buildcards merges the shobu.io card list (which provides the live
// scan uid -> card mapping) with the duel-masters-json dataset (which provides
// creature power) into a single cards.json consumed by the game engine. It can
// also download the card scans referenced by each card.
//
// Run from the backend directory:
//
//	go run ./tools/buildcards            # build game/cards.json only
//	go run ./tools/buildcards -download  # also download scans into the frontend
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// shobuCard mirrors the shobu.io /api/cards entries.
type shobuCard struct {
	UID          string   `json:"uid"`
	Name         string   `json:"name"`
	Civilization string   `json:"civilization"`
	Family       []string `json:"family"`
	ManaCost     int      `json:"manaCost"`
	Set          string   `json:"set"`
	Type         string   `json:"type"`
	Text         string   `json:"text"`
}

// dmjFile mirrors the duel-masters-json dataset (only the fields we use).
type dmjFile struct {
	Cards []struct {
		Name          string   `json:"name"`
		Power         string   `json:"power"`
		Civilizations []string `json:"civilizations"`
		Cost          int      `json:"cost"`
		Subtypes      []string `json:"subtypes"`
		Type          string   `json:"type"`
	} `json:"cards"`
}

// OutCard is the merged card definition written to cards.json.
type OutCard struct {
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

// powerOverrides fixes the handful of cards whose power cannot be resolved from
// the dataset (name typos or intentionally dynamic power).
var powerOverrides = map[string]int{
	"Uberdragon Jabaha": 11000,
}

var nonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

func normalize(s string) string {
	return nonAlnum.ReplaceAllString(strings.ToLower(strings.TrimSpace(s)), "")
}

func titleCase(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func main() {
	download := flag.Bool("download", false, "download card scans into the frontend public dir")
	workers := flag.Int("workers", 16, "concurrent image downloads")
	flag.Parse()

	dataDir := filepath.Join("tools", "carddata")
	shobu := loadShobu(filepath.Join(dataDir, "shobu_cards.json"))
	powerByName := loadPower(filepath.Join(dataDir, "DuelMastersCards.json"))

	out := make([]OutCard, 0, len(shobu))
	matched := 0
	for _, c := range shobu {
		civ := []string{titleCase(c.Civilization)}
		power := 0
		if p, ok := powerByName[normalize(c.Name)]; ok {
			power = p
			if c.Type == "Creature" && p > 0 {
				matched++
			}
		}
		if p, ok := powerOverrides[c.Name]; ok {
			power = p
		}
		// Creatures whose printed power is dynamic (e.g. the "0000+" Vhal
		// dragons) or otherwise unmatched get a playable cost-based baseline,
		// since the MVP engine does not model dynamic power.
		if c.Type == "Creature" && power <= 0 {
			power = c.ManaCost * 1000
			if power < 1000 {
				power = 1000
			}
		}
		abilities := detectAbilities(c.Text)
		races := c.Family
		if races == nil {
			races = []string{}
		}
		out = append(out, OutCard{
			DefID:         c.UID,
			Name:          c.Name,
			Type:          c.Type,
			Cost:          c.ManaCost,
			Civilizations: civ,
			Power:         power,
			Races:         races,
			Abilities:     abilities,
			Text:          c.Text,
			ImageURL:      "/images/cards/scans/" + c.UID + ".jpg",
		})
	}

	outPath := filepath.Join("game", "cards.json")
	writeJSON(outPath, out)

	creatures := 0
	for _, c := range out {
		if c.Type == "Creature" {
			creatures++
		}
	}
	fmt.Printf("wrote %d cards to %s (%d creatures)\n", len(out), outPath, creatures)
	fmt.Printf("creature power matched from dataset: %d\n", matched)

	if *download {
		downloadScans(out, *workers)
	}
}

// detectAbilities extracts keyword abilities from a card's rules text. It is
// deliberately strict to avoid false positives: a creature only has Blocker if
// its text carries the actual Blocker reminder ("Blocker (When[ever] an
// opponent's creature attacks, you may tap this creature...)"). Matching
// "blocker (when" covers both the "When" and "Whenever" wordings while
// excluding cards that merely mention "blocker" as a restriction (e.g. "can
// attack only creatures that have 'blocker'") or that grant blocker to OTHER
// creatures (those read 'has "blocker." (When ...you may tap a creature...)').
func detectAbilities(text string) []string {
	abilities := []string{}
	lower := strings.ToLower(text)
	// Each keyword is matched against its reminder text "Keyword (..." so we only
	// pick up the actual ability, not incidental mentions of the word.
	if strings.Contains(lower, "blocker (when") {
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

func loadShobu(path string) []shobuCard {
	b, err := os.ReadFile(path)
	must(err)
	var cards []shobuCard
	must(json.Unmarshal(b, &cards))
	return cards
}

func loadPower(path string) map[string]int {
	b, err := os.ReadFile(path)
	must(err)
	var f dmjFile
	must(json.Unmarshal(b, &f))
	m := map[string]int{}
	for _, c := range f.Cards {
		p := parsePower(c.Power)
		if p > 0 {
			m[normalize(c.Name)] = p
		}
	}
	return m
}

func parsePower(s string) int {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "+", "")
	s = strings.ReplaceAll(s, ",", "")
	if s == "" {
		return 0
	}
	// Some powers look like "4000" or "infinite"; take the leading integer.
	digits := ""
	for _, r := range s {
		if r >= '0' && r <= '9' {
			digits += string(r)
		} else {
			break
		}
	}
	if digits == "" {
		return 0
	}
	n, err := strconv.Atoi(digits)
	if err != nil {
		return 0
	}
	return n
}

func downloadScans(cards []OutCard, workers int) {
	outDir := filepath.Join("..", "frontend", "public", "images", "cards", "scans")
	must(os.MkdirAll(outDir, 0o755))

	jobs := make(chan OutCard)
	var wg sync.WaitGroup
	var done, skipped, failed int64

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for c := range jobs {
				dst := filepath.Join(outDir, c.DefID+".jpg")
				if fi, err := os.Stat(dst); err == nil && fi.Size() > 0 {
					atomic.AddInt64(&skipped, 1)
					continue
				}
				if err := fetch("https://scans.shobu.io/"+c.DefID+".jpg", dst); err != nil {
					atomic.AddInt64(&failed, 1)
					fmt.Printf("FAIL %s: %v\n", c.Name, err)
					continue
				}
				n := atomic.AddInt64(&done, 1)
				if n%50 == 0 {
					fmt.Printf("downloaded %d...\n", n)
				}
			}
		}()
	}
	for _, c := range cards {
		jobs <- c
	}
	close(jobs)
	wg.Wait()
	fmt.Printf("images: downloaded=%d skipped=%d failed=%d\n", done, skipped, failed)
}

func fetch(url, dst string) error {
	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	tmp := dst + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		return err
	}
	f.Close()
	return os.Rename(tmp, dst)
}

func writeJSON(path string, v interface{}) {
	b, err := json.MarshalIndent(v, "", "  ")
	must(err)
	must(os.WriteFile(path, b, 0o644))
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
