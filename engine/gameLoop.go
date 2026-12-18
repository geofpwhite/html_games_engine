package engine

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/geofpwhite/html_games_engine/accounts/gamesession"
	"github.com/geofpwhite/html_games_engine/gameregistry"
	interfaces "github.com/geofpwhite/html_games_engine/interfaces"
	"github.com/geofpwhite/pq"
)

func GameLoop(
	inputChannel *pq.PriorityChannel[interfaces.Input],
	outputChannel *pq.PriorityChannel[interfaces.Output],
	games *gameregistry.Registry,
	sessions *gamesession.Tracker,
	ctx context.Context,
) {
	lastModified := map[interfaces.Game]time.Time{}
	var mu sync.Mutex
	cleanupFunction := func() {
		ticker := time.NewTicker(20 * time.Minute)
		defer ticker.Stop()
		lastTick := time.Now()
		for interval := range ticker.C {
			mu.Lock()
			games.DeleteFunc(func(_ string, game interfaces.Game) bool {
				if lastTick.Compare(lastModified[game]) > 0 {
					// close the game
					// hmm
					delete(lastModified, game) // stop tracking it too, so the map doesn't grow forever
					return true
				}
				return false
			})
			mu.Unlock()
			lastTick = interval
		}
	}
	go cleanupFunction()
	for {
		userInput, priority, err := inputChannel.PopBlocking(ctx)
		if err != nil {
			break
		}
		mu.Lock() // noop unless we are cleaning up
		gameID := userInput.GameID()
		game, ok := games.Lookup(gameID)
		if !ok {
			mu.Unlock()
			continue
		}
		userInput.ChangeState(game)
		for _, winner := range game.ConsumeWinners() {
			if winner.GameSessionID != 0 {
				go func(sessionID int32, ctx context.Context) {
					recordCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
					defer cancel()
					if err := sessions.RecordWin(recordCtx, sessionID); err != nil {
						slog.Error("gameLoop: RecordWin failed", "error", err, "sessionID", sessionID)
					}
				}(winner.GameSessionID, ctx)
			}
		}
		lastModified[game] = time.Now()
		kind := interfaces.OutputState
		if k, ok := userInput.(interfaces.OutputKinder); ok {
			kind = k.OutputKind()
		}
		if err := outputChannel.Push(interfaces.Output{GameID: gameID, Kind: kind}, priority); err != nil {
			slog.Error("gameLoop: output channel push failed", "error", err)
			mu.Unlock()
			break
		}
		mu.Unlock()
	}
}
