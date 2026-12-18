package connect4

import (
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"

	IDGenerator "github.com/geofpwhite/html_games_engine/IDGenerator"
	"github.com/geofpwhite/html_games_engine/chat"
	"github.com/geofpwhite/html_games_engine/conns"
	"github.com/geofpwhite/html_games_engine/gameregistry"

	"github.com/geofpwhite/html_games_engine/accounts/gamesession"
	interfaces "github.com/geofpwhite/html_games_engine/interfaces"
	"github.com/geofpwhite/html_games_engine/metrics"

	"github.com/geofpwhite/pq"
	"github.com/gorilla/websocket"
)

func Routes(r *http.ServeMux, tmpl *template.Template, upgrader *websocket.Upgrader,
	games *gameregistry.Registry, playerHashes *conns.Registry, inputChannel *pq.PriorityChannel[interfaces.Input],
	sessions *gamesession.Tracker,
) {
	r.HandleFunc("GET /connect4", func(w http.ResponseWriter, _ *http.Request) {
		if err := tmpl.ExecuteTemplate(w, "home_screen_connect4.go.tmpl", nil); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})

	r.HandleFunc("GET /connect4/new_game", func(w http.ResponseWriter, _ *http.Request) {
		c4, hash := newGameConnect4()
		var g interfaces.Game = c4
		games.Set(hash, g)
		metrics.GamesPlayed.WithLabelValues("connect4").Inc()
		w.Header().Set("Content-Type", "application/json")
		err := json.NewEncoder(w).Encode(hash)
		if err != nil {
			http.Error(w, "can't send hash", http.StatusExpectationFailed)
		}
	})

	r.HandleFunc("GET /connect4/ws/{gameID}", func(w http.ResponseWriter, req *http.Request) {
		gameID := req.PathValue("gameID")
		conn, err := upgrader.Upgrade(w, req, nil)
		if err != nil || gameID == "" {
			http.Error(w, "error connecting", http.StatusInternalServerError)
			return
		}
		gameObj := games.Get(gameID)
		game := gameObj.(*connect4)
		playerHash := IDGenerator.GenerateID(10)
		playerHashes.Set(playerHash, conn)
		// Checked before starting a session so a rejected third player doesn't
		// leave an empty GameSessions row; addPlayer re-checks under the lock.
		if game.full() {
			return
		}
		session, tracked := sessions.Start(req.Context(), req, "connect4")
		defer func(ctx context.Context) {
			conn.Close()
			if tracked {
				sessions.End(ctx, session.ID)
			}
		}(req.Context())
		if !game.addPlayer(&interfaces.Player{
			PlayerID:      playerHash,
			GameID:        gameID,
			GameSessionID: session.ID,
			Username:      session.Username,
		}) {
			return
		}

		if err := inputChannel.Push(chat.NewSyncInput(gameID), interfaces.PriorityNormal); err != nil {
			slog.Error("connect4: input channel push failed", "error", err)
			return
		}

		for {
			x, msg, err := chat.ReadMessage(conn, inputChannel, gameID, playerHash)
			if err != nil {
				return
			}
			if x == websocket.TextMessage {
				switch string(msg) {
				case "r":
					c4i := &connect4RotateInput{gameID: gameID, playerIndex: -1}
					if err = inputChannel.Push(c4i, c4i.Priority()); err != nil {
						slog.Error("connect4: input channel push failed", "error", err)
						return
					}
				default:
					msgStrings := strings.Split(string(msg), ",")
					team, _ := strconv.Atoi(msgStrings[0])
					column, _ := strconv.Atoi(msgStrings[1])
					c4i := &connect4InsertInput{gameID: gameID, team: team, column: column}
					if err = inputChannel.Push(c4i, c4i.Priority()); err != nil {
						slog.Error("connect4: input channel push failed", "error", err)
						return
					}
				}
				continue
			}
			obj := make(map[string]any)
			err = json.Unmarshal(msg, &obj)
			if err != nil {
				http.Error(w, "can't unmarshall json", http.StatusInternalServerError)
			}
		}
	})

	r.HandleFunc("GET /connect4/{gameID}", func(w http.ResponseWriter, req *http.Request) {
		gameID := req.PathValue("gameID")
		colors := map[string]string{
			"1": "blue",
			"2": "red",
		}
		if gameID == "" {
			return
		}
		game := games.Get(gameID).(*connect4)
		slog.Log(req.Context(), slog.LevelInfo, "gameid: "+gameID, "value", fmt.Sprintf("%v", game))
		rows := make([][]string, 8)
		for i := range rows {
			rows[i] = make([]string, 8)
		}

		for i := range game.field {
			for j := range game.field[i] {
				rows[i][j] = strconv.Itoa(game.field[i][j])
			}
		}
		slices.Reverse(rows)
		if err := tmpl.ExecuteTemplate(w, "connect4.go.tmpl", map[string]any{
			"Rows":   rows,
			"Colors": colors,
		}); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})
}
