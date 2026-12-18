package interfaces

type InputType string

// Priority values for the input/output priority channels. Higher values are
// popped first, so closing inputs/outputs jump ahead of normal game traffic.
const (
	PriorityNormal = 0
	PriorityClose  = 100
)

/*
Game interface for each game state struct to implement
*/
type Game interface {
	Players() []*Player
	JSON() ClientState
	// ConsumeWinners returns the players who won a round since the last call, then
	// clears the pending list. Only ever called from the GameLoop goroutine.
	ConsumeWinners() []*Player
}

// PerPlayerJSON is optionally implemented by a Game whose client state differs
// per player (e.g. which player "you" are). The OutputLoop then sends each
// player JSONFor(p) instead of the shared JSON().
type PerPlayerJSON interface {
	JSONFor(p *Player) ClientState
}

/*
Input interface for each game type's user input object to implement
*/
type Input interface {
	GameID() string
	PlayerIndex() int
	ChangeState(g Game)
	// Priority reports this input's queue priority (see PriorityNormal/PriorityClose).
	Priority() int
}

type Player struct {
	PlayerID    string
	GameID      string
	PlayerIndex int
	Username    string
	// GameSessionID is the GameSessions row tracking this player's current
	// connection, or 0 if the player isn't logged in / isn't being tracked.
	GameSessionID int32
}

// OutputKind says what the OutputLoop should send for a processed input.
type OutputKind int

const (
	// OutputState sends the game's JSON() state to every player (the default).
	OutputState OutputKind = iota
	// OutputChat sends the game's chat history to every player.
	OutputChat
)

// Output is what the GameLoop hands the OutputLoop after processing an input.
type Output struct {
	GameID string
	Kind   OutputKind
}

// OutputKinder is optionally implemented by an Input whose result isn't a
// game-state change (e.g. chat). Inputs that don't implement it produce OutputState.
type OutputKinder interface {
	OutputKind() OutputKind
}

/*
ClientState interface for each game type's json-sendable object to implement
*/
type ClientState any
