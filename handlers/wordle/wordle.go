// Package wordle implements a group, turnless, unlimited-guess wordle game.
package wordle

import (
	"log"
	"math/rand/v2"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"goirc/internal/responder"
)

// dictPath is the system word list (the wbritish package in the docker image).
const dictPath = "/usr/share/dict/words"

const (
	defaultLength = 5
	minLength     = 1
	maxLength     = 10
)

var (
	words    = map[int][]string{}        // answers by length
	validSet = map[int]map[string]bool{} // accepted guesses by length

	mu    sync.Mutex
	games = map[string]*game{} // keyed by target (channel)

	// randIntN picks the answer index. Tests replace it for determinism.
	randIntN = rand.IntN
)

type game struct {
	answer  string
	guesses int
	keys    *Keys // letters guessed so far, for the keyboard
}

// wordRe keeps plain lowercase words, skipping proper nouns, possessives and
// accented letters.
var wordRe = regexp.MustCompile(`^[a-z]+$`)

func init() {
	data, err := os.ReadFile(dictPath)
	if err != nil {
		log.Printf("wordle: no word list: %v", err)
		return
	}
	for w := range strings.FieldsSeq(string(data)) {
		n := len(w)
		if n < minLength || n > maxLength || !wordRe.MatchString(w) {
			continue
		}
		if validSet[n] == nil {
			validSet[n] = map[string]bool{}
		}
		if !validSet[n][w] {
			validSet[n][w] = true
			words[n] = append(words[n], w)
		}
	}
}

// Start handles !wordle [length]. A length of 0 quits the running game.
func Start(params responder.Responder) error {
	length := defaultLength
	if arg := params.Match(1); arg != "" {
		n, err := strconv.Atoi(arg)
		if err == nil && n == 0 {
			return quit(params)
		}
		if err != nil || n < minLength || n > maxLength {
			params.Privmsgf(params.Target(), "word length must be between %d and %d", minLength, maxLength)
			return nil
		}
		length = n
	}

	mu.Lock()
	defer mu.Unlock()

	if g, ok := games[params.Target()]; ok {
		params.Privmsgf(params.Target(), "wordle already running (%d guesses so far), guess a %d letter word!", g.guesses, len(g.answer))
		return nil
	}

	candidates := words[length]
	if len(candidates) == 0 {
		params.Privmsgf(params.Target(), "no %d letter words in my dictionary, try another length", length)
		return nil
	}

	g := &game{answer: candidates[randIntN(len(candidates))], keys: NewKeys()}
	games[params.Target()] = g
	params.Privmsgf(params.Target(), "wordle started! guess a %d letter word", length)
	log.Printf("wordle answer for %s: %s", params.Target(), g.answer)
	return nil
}

// quit ends the running game and reveals the answer.
func quit(params responder.Responder) error {
	mu.Lock()
	defer mu.Unlock()

	g, ok := games[params.Target()]
	if !ok {
		params.Privmsgf(params.Target(), "no wordle running")
		return nil
	}
	delete(games, params.Target())
	params.Privmsgf(params.Target(), "wordle quit after %d guesses, the word was %s", g.guesses, strings.ToUpper(g.answer))
	return nil
}

// Active reports whether a game is running for target.
func Active(target string) bool {
	mu.Lock()
	defer mu.Unlock()
	_, ok := games[target]
	return ok
}

// Guess handles a bare word. It is silent unless a game is running and the
// word is a dictionary word of the answer's length.
func Guess(params responder.Responder) error {
	guess := strings.ToLower(params.Match(1))

	mu.Lock()
	defer mu.Unlock()

	g, ok := games[params.Target()]
	if !ok || len(guess) != len(g.answer) || !validSet[len(guess)][guess] {
		return nil
	}

	g.guesses++
	score := Score(guess, g.answer)
	UpdateKeys(g.keys, guess, score)
	params.Privmsgf(params.Target(), "%s (%s)", Render(guess, score), Keyboard(g.keys))

	if guess == g.answer {
		params.Privmsgf(params.Target(), "%s wins! the word was %s (%d guesses)", params.Nick(), strings.ToUpper(g.answer), g.guesses)
		delete(games, params.Target())
	}
	return nil
}

// mIRC color codes ("\x03FG,BG") for each tile, wordle style. Gray ('-')
// letters are left uncolored, since gray backgrounds are hard to read.
var tileColors = map[byte]string{
	'g': "\x0301,09", // black on light green
	'y': "\x0301,08", // black on yellow
}

// colorize wraps s in the color for mark. Each letter is opened with its
// color code and closed with a bare \x03, since some clients treat color
// codes as on/off toggles rather than switches. Unknown marks are left plain.
func colorize(s string, mark byte) string {
	color, ok := tileColors[mark]
	if !ok {
		return s
	}
	return color + s + "\x03"
}

// Render returns the guess as colored mIRC letter tiles.
func Render(guess, score string) string {
	var b strings.Builder
	for i := range len(guess) {
		b.WriteString(colorize(strings.ToUpper(guess[i:i+1]), score[i]))
	}
	return b.String()
}

var markRank = map[byte]int{'-': 1, 'y': 2, 'g': 3}

// Keys tracks guessed letters for the keyboard: the best mark seen for each
// letter, and the order letters were first guessed in.
type Keys struct {
	marks map[byte]byte
	order []byte
}

func NewKeys() *Keys {
	return &Keys{marks: map[byte]byte{}}
}

// UpdateKeys records the best mark seen for each guessed letter, like the
// wordle keyboard: green beats yellow beats gray. Letters guessed for the
// first time are appended to the guess order.
func UpdateKeys(keys *Keys, guess, score string) {
	for i := range len(guess) {
		c := guess[i]
		if _, seen := keys.marks[c]; !seen {
			keys.order = append(keys.order, c)
		}
		if markRank[score[i]] > markRank[keys.marks[c]] {
			keys.marks[c] = score[i]
		}
	}
}

// Keyboard returns the alphabet as "unguessed | guessed": letters not yet
// guessed come first, uncolored and alphabetical; guessed letters follow in
// the order they were first tried, colored green or yellow when they are in
// the answer and plain when they are not.
func Keyboard(keys *Keys) string {
	var unguessed, guessed strings.Builder
	for c := byte('a'); c <= 'z'; c++ {
		if _, seen := keys.marks[c]; !seen {
			unguessed.WriteByte(c)
		}
	}
	for _, c := range keys.order {
		guessed.WriteString(colorize(string(c), keys.marks[c]))
	}
	return unguessed.String() + " | " + guessed.String()
}

// Score returns a pattern the length of guess against an answer of the same
// length: 'g' green, 'y' yellow, '-' gray. Repeated letters follow standard
// wordle rules: greens first, then yellows consume remaining unmatched answer
// letters left to right.
func Score(guess, answer string) string {
	result := []byte(strings.Repeat("-", len(guess)))
	remaining := map[byte]int{}

	for i := range len(guess) {
		if guess[i] == answer[i] {
			result[i] = 'g'
		} else {
			remaining[answer[i]]++
		}
	}
	for i := range len(guess) {
		if result[i] != 'g' && remaining[guess[i]] > 0 {
			result[i] = 'y'
			remaining[guess[i]]--
		}
	}
	return string(result)
}
