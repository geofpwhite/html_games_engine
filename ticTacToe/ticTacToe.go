package tictactoe

import (
	"sync"

	IDGenerator "github.com/geofpwhite/html_games_engine/IDGenerator"
	"github.com/geofpwhite/html_games_engine/chat"
	interfaces "github.com/geofpwhite/html_games_engine/interfaces"
)

const (
	X = 1
	O = 2
)

type ticTacToe struct {
	chat.Room
	mut            *sync.RWMutex
	field          [3][3]int
	turn           int
	players        [2]*interfaces.Player
	scores         [2]int
	playersSize    int
	pendingWinners []*interfaces.Player
}

type ticTacToeClientState struct {
	Field  [3][3]int `json:"Field"`
	Turn   int       `json:"Turn"`
	Scores [2]int    `json:"Scores"`
}

func NewGameTicTacToe() (*ticTacToe, string) {
	gState := &ticTacToe{
		field:  [3][3]int{},
		turn:   1,
		mut:    &sync.RWMutex{},
		scores: [2]int{},
	}
	return gState, IDGenerator.GenerateID(6)
}

// reset will only be called by the move() function, so we shan't Lock the mutex
func (gState *ticTacToe) reset() {
	gState.field = [3][3]int{}
	gState.turn = X
}

func (gState *ticTacToe) move(x, y, team int) {
	gState.mut.Lock()
	defer gState.mut.Unlock()
	if gState.turn != team || gState.field[x][y] != 0 {
		return
	}
	gState.field[x][y] = team
	if gState.scan() {
		if idx := team - 1; idx >= 0 && idx < len(gState.players) && gState.players[idx] != nil {
			gState.pendingWinners = append(gState.pendingWinners, gState.players[idx])
		}
		gState.reset()
		gState.scores[team]++
	} else {
		gState.turn = (gState.turn % 2) + 1
	}
}

// ConsumeWinners returns the players who won a round since the last call, then
// clears the pending list. Only ever called from the GameLoop goroutine.
func (gState *ticTacToe) ConsumeWinners() []*interfaces.Player {
	gState.mut.Lock()
	defer gState.mut.Unlock()
	w := gState.pendingWinners
	gState.pendingWinners = nil
	return w
}

var possibleTicTacToes = [8][3][2]int{
	{
		{0, 0}, {0, 1}, {0, 2},
	}, {
		{1, 0}, {1, 1}, {1, 2},
	}, {
		{2, 0}, {2, 1}, {2, 2},
	}, {
		{0, 0}, {1, 0}, {2, 0},
	}, {
		{0, 1}, {1, 1}, {2, 1},
	}, {
		{0, 2}, {1, 2}, {2, 2},
	}, {
		{0, 0}, {1, 1}, {2, 2},
	}, {
		{0, 2}, {1, 1}, {2, 0},
	},
}

// scan will only be called by move(), so no mut.Lock
func (gState *ticTacToe) scan() bool {
	for _, streak := range possibleTicTacToes {
		if gState.field[streak[0][0]][streak[0][1]] != 0 &&
			gState.field[streak[0][0]][streak[0][1]] == gState.field[streak[1][0]][streak[1][1]] &&
			gState.field[streak[1][0]][streak[1][1]] == gState.field[streak[2][0]][streak[2][1]] {
			return true
		}
	}
	return false
}

func (gState *ticTacToe) JSON() interfaces.ClientState {
	gState.mut.RLock()
	defer gState.mut.RUnlock()
	cState := ticTacToeClientState{
		Field: gState.field,
		Turn:  gState.turn,
	}
	return cState
}

func (gState *ticTacToe) Players() []*interfaces.Player {
	gState.mut.RLock()
	defer gState.mut.RUnlock()
	players := []*interfaces.Player{}
	if gState.players[0] != nil {
		players = append(players, gState.players[0])
	}
	if gState.players[1] != nil {
		players = append(players, gState.players[1])
	}
	return players
}

func (gState *ticTacToe) newPlayer(p interfaces.Player) int {
	gState.mut.Lock()
	defer gState.mut.Unlock()
	if gState.playersSize < 2 {
		gState.players[gState.playersSize] = &p
		gState.playersSize++
		return gState.playersSize - 1
	}
	return -1
}
