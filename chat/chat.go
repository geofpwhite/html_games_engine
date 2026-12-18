// Package chat provides an in-game chat room that any engine game can embed.
//
// To add chat to a game:
//   - embed chat.Room in the game struct (this makes *game satisfy Chatter),
//   - in the websocket read loop, call chat.ReadMessage instead of
//     conn.ReadMessage: it queues chat messages itself and only returns the
//     game's own messages,
//   - push chat.NewSyncInput(gameID) once a player joins so they get the history,
//   - include {{template "chat"}} in the page and call GameChat.handle(data)
//     first in socket.onmessage.
//
// Chat inputs flow through the GameLoop like any other input, and the engine
// sends {"type":"chat","messages":[...]} via the OutputLoop, so the
// websocket keeps its single writer.
package chat

import (
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	interfaces "github.com/geofpwhite/html_games_engine/interfaces"
	"github.com/geofpwhite/pq"
	"github.com/gorilla/websocket"
)

const (
	// Prefix marks a websocket text message as chat, for every game.
	Prefix = "chat:"
	// MaxMessages is how many messages a Room keeps (and sends) at most.
	MaxMessages = 100
	// MaxRunes is the longest a single message may be; longer text is truncated.
	MaxRunes = 500
	// MinInterval is the shortest time allowed between two messages from one player.
	MinInterval = 300 * time.Millisecond
)

// Message is one chat line as sent to clients.
type Message struct {
	Sender string    `json:"sender"`
	Text   string    `json:"text"`
	At     time.Time `json:"at"`
}

// Payload is the websocket message clients receive for chat updates.
type Payload struct {
	Type     string    `json:"type"`
	Messages []Message `json:"messages"`
}

// Room holds a game's chat history. Its zero value is ready to use; embed it
// (by value) in a game struct to make the game a Chatter.
type Room struct {
	mu       sync.Mutex
	msgs     []Message
	lastSent map[string]time.Time
	now      func() time.Time // overridable in tests
}

// Chatter is implemented by any game that embeds Room.
type Chatter interface {
	ChatRoom() *Room
}

// ChatRoom returns r; promoted onto any struct that embeds Room.
func (r *Room) ChatRoom() *Room { return r }

// Add appends a message from playerID, shown as sender. It reports whether the
// message was accepted: empty messages and messages sent faster than
// MinInterval are dropped, and long messages are truncated to MaxRunes.
func (r *Room) Add(playerID, sender, text string) bool {
	text = strings.TrimSpace(text)
	if text == "" {
		return false
	}
	if utf8.RuneCountInString(text) > MaxRunes {
		text = string([]rune(text)[:MaxRunes])
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now
	if r.now != nil {
		now = r.now
	}
	t := now()
	if r.lastSent == nil {
		r.lastSent = map[string]time.Time{}
	}
	if last, ok := r.lastSent[playerID]; ok && t.Sub(last) < MinInterval {
		return false
	}
	r.lastSent[playerID] = t

	r.msgs = append(r.msgs, Message{Sender: sender, Text: text, At: t})
	if over := len(r.msgs) - MaxMessages; over > 0 {
		r.msgs = append(r.msgs[:0:0], r.msgs[over:]...)
	}
	return true
}

// Payload returns a snapshot of the history, ready to send as JSON.
func (r *Room) Payload() Payload {
	r.mu.Lock()
	defer r.mu.Unlock()
	msgs := make([]Message, len(r.msgs))
	copy(msgs, r.msgs)
	return Payload{Type: "chat", Messages: msgs}
}

// Parse reports whether msg is a chat message and, if so, returns its text.
func Parse(msg []byte) (string, bool) {
	s := string(msg)
	if !strings.HasPrefix(s, Prefix) {
		return "", false
	}
	return s[len(Prefix):], true
}

// ReadMessage reads from conn like conn.ReadMessage, but handles chat itself:
// each chat message is pushed onto inputs as an Input from playerID, and the
// first non-chat message is returned for the game to parse. A failed push is
// returned as an error, so the caller's read loop ends just as it would on a
// failed read.
func ReadMessage(
	conn *websocket.Conn,
	inputs *pq.PriorityChannel[interfaces.Input],
	gameID, playerID string,
) (int, []byte, error) {
	for {
		messageType, msg, err := conn.ReadMessage()
		if err != nil {
			return messageType, msg, err
		}
		text, ok := Parse(msg)
		if messageType != websocket.TextMessage || !ok {
			return messageType, msg, nil
		}
		in := NewInput(gameID, playerID, text)
		if err := inputs.Push(in, in.Priority()); err != nil {
			return messageType, nil, err
		}
	}
}

// Input is the interfaces.Input for chat. It works for any game that is a Chatter.
type Input struct {
	gameID   string
	playerID string
	text     string
	sync     bool
}

// NewInput builds a chat message from the player with the given PlayerID.
func NewInput(gameID, playerID, text string) *Input {
	return &Input{gameID: gameID, playerID: playerID, text: text}
}

// NewSyncInput builds an input that changes nothing but makes the engine send
// the chat history to every player in the game (e.g. after someone joins).
func NewSyncInput(gameID string) *Input {
	return &Input{gameID: gameID, sync: true}
}

func (i *Input) GameID() string { return i.gameID }

// PlayerIndex is unused for chat; players are identified by PlayerID instead
// because indexes can shift when a player leaves.
func (i *Input) PlayerIndex() int { return -1 }

func (i *Input) Priority() int { return interfaces.PriorityNormal }

func (i *Input) OutputKind() interfaces.OutputKind { return interfaces.OutputChat }

func (i *Input) ChangeState(g interfaces.Game) {
	if i.sync {
		return
	}
	c, ok := g.(Chatter)
	if !ok {
		return
	}
	c.ChatRoom().Add(i.playerID, senderName(g.Players(), i.playerID), i.text)
}

// senderName is the player's Username, or "Player N" (1-based) if they have none.
func senderName(players []*interfaces.Player, playerID string) string {
	for idx, p := range players {
		if p == nil || p.PlayerID != playerID {
			continue
		}
		if p.Username != "" {
			return p.Username
		}
		return "Player " + strconv.Itoa(idx+1)
	}
	return "Spectator"
}
