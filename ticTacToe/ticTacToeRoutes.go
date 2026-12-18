package tictactoe

import (
	"encoding/json"
	"html/template"
	"log/slog"
	"net/http"
	"strconv"

	IDGenerator "github.com/geofpwhite/html_games_engine/IDGenerator"
	"github.com/geofpwhite/html_games_engine/accounts/gamesession"
	"github.com/geofpwhite/html_games_engine/chat"
	"github.com/geofpwhite/html_games_engine/conns"
	"github.com/geofpwhite/html_games_engine/gameregistry"
	interfaces "github.com/geofpwhite/html_games_engine/interfaces"
	"github.com/geofpwhite/html_games_engine/metrics"

	"github.com/geofpwhite/pq"
	"github.com/gorilla/websocket"
)

func Routes(r *http.ServeMux, tmpl *template.Template, upgrader *websocket.Upgrader,
	games *gameregistry.Registry, playerHashes *conns.Registry, inputChannel *pq.PriorityChannel[interfaces.Input],
	sessions *gamesession.Tracker,
) {
	r.HandleFunc("GET /tictactoe", func(w http.ResponseWriter, _ *http.Request) {
		if err := tmpl.ExecuteTemplate(w, "home_screen_tictactoe.go.tmpl", nil); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})
	r.HandleFunc("GET /tictactoe/new_game", func(w http.ResponseWriter, _ *http.Request) {
		gState, hash := NewGameTicTacToe()
		var game interfaces.Game = gState
		games.Set(hash, game)
		metrics.GamesPlayed.WithLabelValues("tictactoe").Inc()
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(struct {
			GameID string `json:"gameID"`
			Team   int    `json:"team"`
		}{GameID: hash, Team: 1}); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})
	r.HandleFunc("GET /tictactoe/ws/{gameID}", func(w http.ResponseWriter, req *http.Request) {
		gameID := req.PathValue("gameID")
		conn, err := upgrader.Upgrade(w, req, nil)
		if err != nil || gameID == "" {
			return
		}
		session, tracked := sessions.Start(req.Context(), req, "tictactoe")
		handleWebSocketTicTacToe(conn, inputChannel, games.Get(gameID), false, playerHashes, gameID, session)
		if tracked {
			sessions.End(req.Context(), session.ID)
		}
	})
	r.HandleFunc("GET /tictactoe/reconnect/{playerHash}/{gameID}", func(_ http.ResponseWriter, _ *http.Request) {})
	r.HandleFunc("GET /tictactoe/{gameID}", func(w http.ResponseWriter, req *http.Request) {
		gameID := req.PathValue("gameID")
		if gameID == "" {
			return
		}
		if err := tmpl.ExecuteTemplate(w, "tictactoe.go.tmpl", map[string]any{"Rows": games.Get(gameID).(*ticTacToe).field}); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})
}

func handleWebSocketTicTacToe(conn *websocket.Conn,
	inputChannel *pq.PriorityChannel[interfaces.Input],
	gameObj interfaces.Game,
	reconnect bool,
	playerHashes *conns.Registry,
	gameID string,
	session gamesession.Session,
) {
	var hash string
	gState, ok := gameObj.(*ticTacToe)
	if !ok {
		return
	}
	var playerIndex int

	if !reconnect {
		if gState.playersSize > 1 {
			return
		}
		playerIndex = gState.playersSize
		hash = IDGenerator.GenerateID(10)
		newPlayer := interfaces.Player{
			Username:      "Player " + strconv.Itoa(playerIndex+1),
			PlayerID:      hash,
			GameSessionID: session.ID,
		}
		if session.Username != "" {
			newPlayer.Username = session.Username
		}
		playerIndex = gState.newPlayer(newPlayer)
		playerHashes.Set(hash, conn)
	}
	defer conn.Close()

	if err := inputChannel.Push(chat.NewSyncInput(gameID), interfaces.PriorityNormal); err != nil {
		slog.Error("Error pushing to inputChannel:", "error", err)
		return
	}

	for {
		_, msg, err := chat.ReadMessage(conn, inputChannel, gameID, hash)
		if err != nil {
			slog.Error("Error reading from WebSocket connection:", "error", err)
			return
		}
		// A fresh moveInput per message: the GameLoop reads it later on
		// another goroutine, so reusing one would race with the next decode.
		ui := &moveInput{gameID: gameID, playerIndex: playerIndex, team: playerIndex + 1}
		if err := json.Unmarshal(msg, ui); err != nil {
			slog.Error("Error decoding JSON from WebSocket connection:", "error", err)
			return
		}
		if err := inputChannel.Push(ui, ui.Priority()); err != nil {
			slog.Error("Error pushing to inputChannel:", "error", err)
			return
		}
	}
}
