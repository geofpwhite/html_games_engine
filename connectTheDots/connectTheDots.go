package connectthedots

import (
	"slices"
	"sync"

	IDGenerator "github.com/geofpwhite/html_games_engine/IDGenerator"
	"github.com/geofpwhite/html_games_engine/chat"
	interfaces "github.com/geofpwhite/html_games_engine/interfaces"
)

const (
	EMPTY = 0
	BLUE  = 1
	RED   = 2
	POINT = 3
)

type connectTheDots struct {
	chat.Room
	mut              *sync.RWMutex
	size             int     // number of dots in a row
	field            [][]int //
	turn             int
	players          []*interfaces.Player
	playersConnected int
	pendingWinners   []*interfaces.Player
}

type connectTheDotsClientState struct {
	Size      int     `json:"Size"`
	Field     [][]int `json:"Field"`
	Turn      int     `json:"Turn"`
	RedScore  int     `json:"RedScore"`
	BlueScore int     `json:"BlueScore"`
}

func NewGameConnectTheDots(size int) (*connectTheDots, string) {
	field := make([][]int, size+size-1)
	for i := range field {
		field[i] = make([]int, size+size-1)
	}
	for i := range field {
		for j := range field {
			if i%2 == 0 && j%2 == 0 {
				field[i][j] = POINT
			}
		}
	}
	ctd := &connectTheDots{size: size, field: field, turn: BLUE, mut: &sync.RWMutex{}}
	hash := IDGenerator.GenerateID(6)
	return ctd, hash
}

func (ctd *connectTheDots) addEdge(coord [2]int, team int) {
	ctd.mut.Lock()
	defer ctd.mut.Unlock()
	if team != ctd.turn {
		println("not your turn")
		return
	}
	if coord[0] >= ctd.size*2 ||
		coord[1] >= ctd.size*2 ||
		coord[0] < 0 ||
		coord[1] < 0 {
		println("out of bounds")
		return
	}
	if coord[0]%2 == coord[1]%2 {
		println("not an edge")
		return
	}

	if ctd.field[coord[0]][coord[1]] == EMPTY {
		ctd.field[coord[0]][coord[1]] = team
	}
	affectedCells := [][2]int{}
	appendIfValid := func(valid bool, cell [2]int) {
		if valid {
			affectedCells = append(affectedCells, cell)
		}
	}
	if coord[0]%2 == 0 {
		appendIfValid(coord[0] > 0, [2]int{coord[0] - 1, coord[1]})
		appendIfValid(coord[0] < ctd.size+ctd.size-2, [2]int{coord[0] + 1, coord[1]})
	} else {
		appendIfValid(coord[1] > 0, [2]int{coord[0], coord[1] - 1})
		appendIfValid(coord[1] < ctd.size+ctd.size-2, [2]int{coord[0], coord[1] + 1})
	}
	advanceTurn := true
	for _, coords := range affectedCells {
		if ctd.field[coords[0]][coords[1]] != EMPTY {
			continue
		}

		shouldContinue := false
		edgesToCheck := [4][2]int{
			{coords[0] + 1, coords[1]},
			{coords[0] - 1, coords[1]},
			{coords[0], coords[1] + 1},
			{coords[0], coords[1] - 1},
		}
		for i := range edgesToCheck {
			if ctd.field[edgesToCheck[i][0]][edgesToCheck[i][1]] == EMPTY {
				shouldContinue = true
				break
			}
		}
		if shouldContinue {
			continue
		}
		ctd.field[coords[0]][coords[1]] = team
		advanceTurn = false
		if idx := team - 1; idx >= 0 && idx < len(ctd.players) {
			ctd.pendingWinners = append(ctd.pendingWinners, ctd.players[idx])
		}
	}
	if advanceTurn {
		ctd.turn = (ctd.turn % 2) + 1
	}
}

// ConsumeWinners returns the players who won a round (claimed a box) since the
// last call, then clears the pending list. Only ever called from the GameLoop goroutine.
func (ctd *connectTheDots) ConsumeWinners() []*interfaces.Player {
	ctd.mut.Lock()
	defer ctd.mut.Unlock()
	w := ctd.pendingWinners
	ctd.pendingWinners = nil
	return w
}

func (ctd *connectTheDots) JSON() interfaces.ClientState {
	ctd.mut.RLock()
	defer ctd.mut.RUnlock()
	// Deep copy: the OutputLoop encodes this after the lock is released.
	field := make([][]int, len(ctd.field))
	for i, row := range ctd.field {
		field[i] = slices.Clone(row)
	}
	return connectTheDotsClientState{
		Field: field,
		Size:  ctd.size,
		Turn:  ctd.turn,
	}
}

func (ctd *connectTheDots) Players() []*interfaces.Player {
	ctd.mut.RLock()
	defer ctd.mut.RUnlock()
	return slices.Clone(ctd.players)
}

// full reports whether both player slots are taken.
func (ctd *connectTheDots) full() bool {
	ctd.mut.RLock()
	defer ctd.mut.RUnlock()
	return ctd.playersConnected >= 2
}

// addPlayer gives p the next free slot, reporting false if the game is full.
func (ctd *connectTheDots) addPlayer(p *interfaces.Player) bool {
	ctd.mut.Lock()
	defer ctd.mut.Unlock()
	if ctd.playersConnected >= 2 {
		return false
	}
	p.PlayerIndex = ctd.playersConnected
	ctd.players = append(ctd.players, p)
	ctd.playersConnected++
	return true
}
