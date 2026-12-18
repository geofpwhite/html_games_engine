package engine

import (
	"context"

	"github.com/geofpwhite/html_games_engine/chat"
	"github.com/geofpwhite/html_games_engine/conns"
	"github.com/geofpwhite/html_games_engine/gameregistry"
	interfaces "github.com/geofpwhite/html_games_engine/interfaces"
	"github.com/geofpwhite/pq"
)

func OutputLoop(outputChannel *pq.PriorityChannel[interfaces.Output],
	games *gameregistry.Registry,
	playerHashes *conns.Registry,
	ctx context.Context,
) {
	for {
		out, _, err := outputChannel.PopBlocking(ctx)
		if err != nil {
			break
		}
		game, ok := games.Lookup(out.GameID)
		if !ok {
			continue
		}
		// payloadFor gives what to send each player; most games send everyone the same thing.
		var payloadFor func(p *interfaces.Player) any
		switch c, isChatter := game.(chat.Chatter); {
		case out.Kind == interfaces.OutputChat && !isChatter:
			continue
		case out.Kind == interfaces.OutputChat:
			payload := c.ChatRoom().Payload()
			payloadFor = func(*interfaces.Player) any { return payload }
		default:
			if pp, ok := game.(interfaces.PerPlayerJSON); ok {
				payloadFor = func(p *interfaces.Player) any { return pp.JSONFor(p) }
			} else {
				payload := game.JSON()
				payloadFor = func(*interfaces.Player) any { return payload }
			}
		}
		for _, p := range game.Players() {
			conn, ok := playerHashes.Get(p.PlayerID)
			if !ok {
				continue
			}
			if err := conn.WriteJSON(payloadFor(p)); err != nil {
				continue
			}
		}
	}
}
