// Package wordle implements a group, turnless, unlimited-guess wordle game.
package wordle

import (
	_ "embed"
	"math/rand/v2"
	"strings"
	"sync"

	"goirc/internal/responder"
)

//go:embed words.txt
var wordsFile string

var (
	words    []string
	validSet = map[string]bool{}

	mu    sync.Mutex
	games = map[string]*game{} // keyed by target (channel)
)

type game struct {
	answer  string
	guesses int
}

func init() {
	for w := range strings.FieldsSeq(wordsFile) {
		words = append(words, w)
		validSet[w] = true
	}
}

// Start handles !wordle
func Start(params responder.Responder) error {
	mu.Lock()
	defer mu.Unlock()

	if g, ok := games[params.Target()]; ok {
		params.Privmsgf(params.Target(), "wordle already running (%d guesses so far), guess a 5 letter word!", g.guesses)
		return nil
	}

	games[params.Target()] = &game{answer: words[rand.IntN(len(words))]}
	params.Privmsgf(params.Target(), "wordle started! guess a 5 letter word")
	return nil
}

// Active reports whether a game is running for target.
func Active(target string) bool {
	mu.Lock()
	defer mu.Unlock()
	_, ok := games[target]
	return ok
}

// Guess handles a bare 5 letter word. It is silent unless a game is running
// and the word is in the dictionary.
func Guess(params responder.Responder) error {
	guess := strings.ToLower(params.Match(1))

	mu.Lock()
	defer mu.Unlock()

	g, ok := games[params.Target()]
	if !ok || !validSet[guess] {
		return nil
	}

	g.guesses++
	params.Privmsgf(params.Target(), "%s: %s %s", params.Nick(), guess, Score(guess, g.answer))

	if guess == g.answer {
		params.Privmsgf(params.Target(), "%s wins! the word was %s (%d guesses)", params.Nick(), strings.ToUpper(g.answer), g.guesses)
		delete(games, params.Target())
	}
	return nil
}

const (
	green  = "🟩"
	yellow = "🟨"
	gray   = "⬛"
)

// Score returns the emoji row for guess against answer, handling repeated
// letters per standard wordle rules: greens first, then yellows consume
// remaining unmatched answer letters left to right.
func Score(guess, answer string) string {
	result := [5]string{gray, gray, gray, gray, gray}
	remaining := map[byte]int{}

	for i := range 5 {
		if guess[i] == answer[i] {
			result[i] = green
		} else {
			remaining[answer[i]]++
		}
	}
	for i := range 5 {
		if result[i] != green && remaining[guess[i]] > 0 {
			result[i] = yellow
			remaining[guess[i]]--
		}
	}
	return strings.Join(result[:], "")
}
