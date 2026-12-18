package hangman

import interfaces "github.com/geofpwhite/html_games_engine/interfaces"

type usernameInput struct {
	username    string
	gameID      string
	playerIndex int
}
type newWordInput struct {
	newWord     string
	gameID      string
	playerIndex int
}
type randomlyChooseWordInput struct {
	gameID      string
	playerIndex int
}
type guessInput struct {
	guess       string
	gameID      string
	playerIndex int
}

// refreshInput changes nothing; it makes the engine send every player the
// current state, e.g. after someone joins.
type refreshInput struct {
	gameID string
}

func (ri *refreshInput) GameID() string                { return ri.gameID }
func (ri *refreshInput) PlayerIndex() int              { return -1 }
func (ri *refreshInput) Priority() int                 { return interfaces.PriorityNormal }
func (ri *refreshInput) ChangeState(_ interfaces.Game) {}

type exitGameInput struct {
	gameID      string
	playerIndex int
}

func (ui *usernameInput) GameID() string {
	return ui.gameID
}

func (ui *usernameInput) PlayerIndex() int {
	return ui.playerIndex
}

func (ui *usernameInput) Priority() int { return interfaces.PriorityNormal }

func (ui *usernameInput) ChangeState(gameObj interfaces.Game) {
	if gState, ok := gameObj.(*hangman); ok {
		gState.changeUsername(ui.playerIndex, ui.username)
	}
}

func (nwi *newWordInput) GameID() string {
	return nwi.gameID
}

func (nwi *newWordInput) PlayerIndex() int {
	return nwi.playerIndex
}

func (nwi *newWordInput) Priority() int { return interfaces.PriorityNormal }

func (nwi *newWordInput) ChangeState(gameObj interfaces.Game) {
	gState, ok := gameObj.(*hangman)
	if ok && gState.needNewWord && nwi.playerIndex == gState.curHostIndex {
		gState.newWord(nwi.newWord)
	}
}

func (gi *guessInput) GameID() string {
	return gi.gameID
}

func (gi *guessInput) PlayerIndex() int {
	return gi.playerIndex
}

func (gi *guessInput) Priority() int { return interfaces.PriorityNormal }

func (gi *guessInput) ChangeState(gameObj interfaces.Game) {
	gState, ok := gameObj.(*hangman)
	if ok && gi.playerIndex == gState.turn {
		gState.guess(rune(gi.guess[0]), gi.playerIndex)
	}
}

func (rcwi *randomlyChooseWordInput) GameID() string {
	return rcwi.gameID
}

func (rcwi *randomlyChooseWordInput) PlayerIndex() int {
	return rcwi.playerIndex
}

func (rcwi *randomlyChooseWordInput) Priority() int { return interfaces.PriorityNormal }

func (rcwi *randomlyChooseWordInput) ChangeState(gameObj interfaces.Game) {
	if gState, ok := gameObj.(*hangman); ok {
		gState.randomNewWord()
	}
}

func (egi *exitGameInput) GameID() string {
	return egi.gameID
}

func (egi *exitGameInput) PlayerIndex() int {
	return egi.playerIndex
}

func (egi *exitGameInput) Priority() int { return interfaces.PriorityClose }

func (egi *exitGameInput) ChangeState(gameObj interfaces.Game) {
	if gState, ok := gameObj.(*hangman); ok {
		gState.removePlayer(egi.playerIndex)
	}
}
