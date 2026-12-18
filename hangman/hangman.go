package hangman

import (
	"context"
	"database/sql"
	"log"
	"slices"
	"strconv"
	"strings"
	"sync"

	IDGenerator "github.com/geofpwhite/html_games_engine/IDGenerator"
	"github.com/geofpwhite/html_games_engine/chat"
	interfaces "github.com/geofpwhite/html_games_engine/interfaces"

	_ "modernc.org/sqlite" // sqlite driver registration for database/sql
)

const (
	HostWins  = 1
	HostLoses = 2
)

type hangmanClientState struct {
	Players        []string `json:"players"`
	Turn           int      `json:"turn"`
	Host           int      `json:"host"`
	RevealedWord   string   `json:"revealedWord"`
	GuessesLeft    int      `json:"guessesLeft"`
	LettersGuessed string   `json:"lettersGuessed"`
	NeedNewWord    bool     `json:"needNewWord"`
	Warning        string   `json:"warning"`
	PlayerIndex    int      `json:"playerIndex"` // changes for each connection that the update state object is sent to
	Winner         int      `json:"winner"`
	Hash           string   `json:"hash"`
	GameID         string   `json:"gameID"`
}

/*
struct containing necessary fields for game to run
*/
type hangman struct {
	chat.Room
	wordCheck      *sql.DB
	currentWord    string
	revealedWord   string
	guessed        string
	players        []*interfaces.Player
	curHostIndex   int
	turn           int
	guessesLeft    int
	needNewWord    bool
	winner         int
	mut            *sync.RWMutex
	randomlyChosen bool // boolean for methods to check if they need to act differently because the backend randomly chose a word
	gameID         string
	pendingWinners []*interfaces.Player
}

func newGameHangman() *hangman {
	wordCheck, _ := sql.Open("sqlite", "./words.db")
	gState := &hangman{
		wordCheck:    wordCheck,
		currentWord:  "",
		revealedWord: "",
		winner:       -1,
		needNewWord:  true,
		guessesLeft:  6,
		players:      make([]*interfaces.Player, 0),
		mut:          &sync.RWMutex{},
	}
	gameCode := IDGenerator.GenerateID(6)
	gState.gameID = gameCode
	return gState
}

// newPlayer adds p and returns its index. A player without a username is
// named after their position ("Player 2").
func (gState *hangman) newPlayer(p interfaces.Player) int {
	gState.mut.Lock()
	defer gState.mut.Unlock()
	if p.Username == "" {
		p.Username = "Player " + strconv.Itoa(len(gState.players)+1)
	}
	gState.players = append(gState.players, &p)
	if len(gState.players) == 2 && !gState.needNewWord {
		gState.turn = 1
	}
	return len(gState.players) - 1
}

// reattach points an existing player at a new game session after they
// reconnect. It reports false if no player has that PlayerID.
func (gState *hangman) reattach(playerID string, sessionID int32) bool {
	gState.mut.Lock()
	defer gState.mut.Unlock()
	i := slices.IndexFunc(gState.players, func(p *interfaces.Player) bool { return p.PlayerID == playerID })
	if i == -1 {
		return false
	}
	gState.players[i].GameSessionID = sessionID
	return true
}

func (gState *hangman) guess(letter rune, playerIndex int) bool {
	gState.mut.Lock()
	defer gState.mut.Unlock()
	if gState.needNewWord {
		return false
	}
	if !strings.Contains(gState.guessed, string(letter)) {
		good := false
		gState.guessed += string(letter)
		for i, char := range gState.currentWord {
			if char == letter {
				gState.revealedWord = gState.revealedWord[:i] + string(letter) + gState.revealedWord[i+1:]
				good = true
			}
		}
		switch {
		case gState.currentWord == gState.revealedWord:
			gState.needNewWord = true
			gState.turn = (gState.curHostIndex + 2) % len(gState.players)
			gState.curHostIndex = (gState.curHostIndex + 1) % len(gState.players)
			gState.winner = HostLoses
			gState.pendingWinners = append(gState.pendingWinners, gState.players[playerIndex])
		case gState.guessesLeft == 1 && !good:
			gState.needNewWord = true
			gState.turn = (gState.curHostIndex + 2) % len(gState.players)
			gState.winner = HostWins
			winnerIndex := gState.curHostIndex
			gState.curHostIndex = (gState.curHostIndex + 1) % len(gState.players)
			gState.pendingWinners = append(gState.pendingWinners, gState.players[winnerIndex])
		case !good:
			gState.guessesLeft--
			gState.turn = (gState.turn + 1) % len(gState.players)
			if gState.turn == gState.curHostIndex && !gState.randomlyChosen {
				gState.turn = (gState.turn + 1) % len(gState.players)
			}
		}
		return true
	}
	return false
}

// ConsumeWinners returns the players who won a round since the last call, then
// clears the pending list. Only ever called from the GameLoop goroutine.
func (gState *hangman) ConsumeWinners() []*interfaces.Player {
	gState.mut.Lock()
	defer gState.mut.Unlock()
	w := gState.pendingWinners
	gState.pendingWinners = nil
	return w
}

func (gState *hangman) randomNewWord() {
	gState.mut.Lock()
	defer gState.mut.Unlock()
	x, err := gState.wordCheck.QueryContext(context.Background(),
		"SELECT word FROM words WHERE LENGTH(word)>5 and word not like '%-%' ORDER BY RANDOM() LIMIT 1;")
	if err != nil {
		return
	}
	defer x.Close()
	result := ""
	if !x.Next() {
		if err := x.Err(); err != nil {
			return
		}
		return
	}
	if err := x.Scan(&result); err != nil {
		return
	}
	if result == "" {
		return
	}
	gState.currentWord = result
	gState.revealedWord = ""
	gState.needNewWord = false
	gState.guessed = ""
	gState.guessesLeft = 6
	gState.winner = -1
	gState.randomlyChosen = true
	for range result {
		gState.revealedWord += "_"
	}
	gState.turn = (gState.curHostIndex + 1) % len(gState.players)
}

func (gState *hangman) newWord(word string) {
	gState.mut.Lock()
	defer gState.mut.Unlock()
	abc := "abcdefghijklmnopqrstuvwxyz"
	for _, c := range word {
		if !strings.Contains(abc, string(c)) {
			return
		}
	}
	x, err := gState.wordCheck.QueryContext(context.Background(), "select word from words where word = ?", word)
	if err != nil {
		return
	}
	defer x.Close()
	result := ""
	if !x.Next() {
		if err := x.Err(); err != nil {
			return
		}
		return
	}
	if err := x.Scan(&result); err != nil {
		return
	}
	if result == "" {
		return
	}
	gState.currentWord = word
	gState.revealedWord = ""
	gState.needNewWord = false
	gState.guessed = ""
	gState.guessesLeft = 6
	gState.winner = -1
	gState.randomlyChosen = false
	for range word {
		gState.revealedWord += "_"
	}
	gState.turn = (gState.curHostIndex + 1) % len(gState.players)
}

func (gState *hangman) closeGame() {
	gState.mut.Lock()
	defer gState.mut.Unlock()
	// for _, p := range gState.players {
	// 	delete(hashes, p.hash)
	// }
	// delete(gameIDes, gState.gameID)
}

func (gState *hangman) removePlayer(playerIndex int) {
	if len(gState.players) == 0 {
		return
	}
	gState.mut.Lock()
	defer gState.mut.Unlock()
	gState.players = slices.Delete(gState.players, playerIndex, playerIndex+1)
	if len(gState.players) == 0 {
		gState.closeGame()
		return
	}
	gState.turn %= len(gState.players)
	gState.curHostIndex %= len(gState.players)
	if gState.needNewWord && gState.curHostIndex != gState.turn {
		gState.turn = gState.curHostIndex
	} else if !gState.needNewWord && gState.curHostIndex == gState.turn {
		gState.turn = (gState.turn + 1) % len(gState.players)
	}
}

func (gState *hangman) changeUsername(playerIndex int, newUsername string) {
	log.Println("change username")
	gState.mut.Lock()
	defer gState.mut.Unlock()
	if slices.IndexFunc(gState.players, func(p *interfaces.Player) bool {
		return p.Username == newUsername
	}) == -1 {
		gState.players[playerIndex].Username = newUsername
	}
}

func (gState *hangman) JSON() interfaces.ClientState {
	gState.mut.RLock()
	defer gState.mut.RUnlock()
	return gState.clientState()
}

// JSONFor is the state as player p sees it: their own index (so the page
// knows whose turn is "yours") and their reconnect hash.
func (gState *hangman) JSONFor(p *interfaces.Player) interfaces.ClientState {
	gState.mut.RLock()
	defer gState.mut.RUnlock()
	state := gState.clientState()
	state.PlayerIndex = slices.Index(gState.players, p)
	state.Hash = p.PlayerID
	return state
}

// clientState builds the shared client state. The caller must hold gState.mut.
func (gState *hangman) clientState() hangmanClientState {
	usernames := make([]string, 0, len(gState.players))
	for _, p := range gState.players {
		usernames = append(usernames, p.Username)
	}

	newState := hangmanClientState{
		Players:        usernames,
		Turn:           gState.turn,
		Host:           gState.curHostIndex,
		RevealedWord:   gState.revealedWord,
		GuessesLeft:    gState.guessesLeft,
		LettersGuessed: gState.guessed,
		NeedNewWord:    gState.needNewWord,
		GameID:         gState.gameID,
		Warning:        "",
		Winner:         gState.winner,
	}
	return newState
}

func (gState *hangman) Players() []*interfaces.Player {
	gState.mut.RLock()
	defer gState.mut.RUnlock()
	return slices.Clone(gState.players)
}

// func (gState *hangman) HandleInput(i Input) {
// 	hi := i.(*hangmanInput)
// 	i.
// }
