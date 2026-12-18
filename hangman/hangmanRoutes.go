package hangman

import (
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"reflect"
	"slices"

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
	r.Handle("GET /hangman_game/", http.StripPrefix("/hangman_game/", http.FileServer(http.Dir("./build_hangman/"))))

	r.HandleFunc("GET /hangman/grateful.jpeg", func(w http.ResponseWriter, req *http.Request) {
		http.ServeFile(w, req, "grateful.jpeg")
	})

	r.HandleFunc("GET /hangman", func(w http.ResponseWriter, _ *http.Request) {
		if err := tmpl.ExecuteTemplate(w, "home_screen_hangman.go.tmpl", nil); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})

	r.HandleFunc("GET /hangman/{gameID}", func(w http.ResponseWriter, req *http.Request) {
		gameID := req.PathValue("gameID")
		if gameID == "" {
			http.NotFound(w, req)
			return
		}
		if err := tmpl.ExecuteTemplate(w, "hangman.go.tmpl", map[string]any{"GameID": gameID}); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})

	r.HandleFunc("GET /hangman/new_game", func(w http.ResponseWriter, _ *http.Request) {
		gState := newGameHangman()
		var game interfaces.Game = gState
		games.Set(gState.gameID, game)
		metrics.GamesPlayed.WithLabelValues("hangman").Inc()
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"gameID":%q}`, gState.gameID)
	})

	r.HandleFunc("GET /hangman/get_games", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "0")
	})

	r.HandleFunc("GET /hangman/valid/{playerHash}", func(w http.ResponseWriter, req *http.Request) {
		hash := req.PathValue("playerHash")
		if hash == "" {
			return
		}
		if _, ok := playerHashes.Get(hash); !ok {
			fmt.Fprint(w, "-1")
			return
		}
		var gameID string
		for i, g := range games.All() {
			if reflect.TypeOf(g) == reflect.TypeFor[*hangman]() {
				for _, p := range g.(*hangman).Players() {
					if p.PlayerID == hash {
						gameID = i
					}
				}
			}
		}
		fmt.Fprint(w, gameID)
	})

	r.HandleFunc("GET /hangman/exit_game/{playerHash}/{gameID}", func(_ http.ResponseWriter, req *http.Request) {
		playerHash := req.PathValue("playerHash")
		gameID := req.PathValue("gameID")
		game, isHangman := games.Get(gameID).(*hangman)
		if _, ok := playerHashes.Get(playerHash); !ok || !isHangman {
			return
		}
		playerIndex := slices.IndexFunc(game.Players(),
			func(p *interfaces.Player) bool { return p.PlayerID == playerHash })

		playerHashes.Delete(playerHash)
		egi := &exitGameInput{gameID, playerIndex}
		if err := inputChannel.Push(egi, egi.Priority()); err != nil {
			slog.Error(err.Error())
		}
	})

	r.HandleFunc("GET /hangman/reconnect/{playerHash}/{gameID}", func(w http.ResponseWriter, req *http.Request) {
		playerHash := req.PathValue("playerHash")
		gameID := req.PathValue("gameID")
		if playerHash == "" || gameID == "" {
			return
		}
		conn, err := upgrader.Upgrade(w, req, nil)
		if err != nil {
			slog.Error(err.Error())
			return
		}

		if game := games.Get(gameID); game != nil {
			session, tracked := sessions.Start(req.Context(), req, "hangman")
			handleWebSocketHangman(conn, inputChannel, game, true, playerHash, playerHashes, session)
			if tracked {
				sessions.End(req.Context(), session.ID)
			}
		} else {
			if err := conn.WriteJSON(hangmanClientState{Hash: "undefined", Warning: "1"}); err != nil {
				slog.Error(err.Error())
			}
			conn.Close()
		}
	})

	r.HandleFunc("GET /hangman/ws/{gameID}", func(w http.ResponseWriter, req *http.Request) {
		gameID := req.PathValue("gameID")
		conn, err := upgrader.Upgrade(w, req, nil)
		if err != nil || gameID == "" {
			panic("/hangman/ws/:gameID gave an error")
		}
		session, tracked := sessions.Start(req.Context(), req, "hangman")
		handleWebSocketHangman(conn, inputChannel, games.Get(gameID), false, "", playerHashes, session)
		if tracked {
			sessions.End(req.Context(), session.ID)
		}
	})
}

// reconnectHangman swaps hash's old connection for conn. It reports false
// (having told the client and closed conn) if hash isn't in the game.
func reconnectHangman(
	conn *websocket.Conn,
	gState *hangman,
	hash string,
	playerHashes *conns.Registry,
	session gamesession.Session,
) bool {
	conn2, ok := playerHashes.Get(hash)
	if !ok {
		return true
	}
	if err := conn2.Close(); err != nil {
		slog.Error(err.Error())
	}
	if !gState.reattach(hash, session.ID) {
		// conn isn't registered yet, so this write can't race the OutputLoop.
		if err := conn.WriteJSON(hangmanClientState{Hash: "undefined", Warning: "2"}); err != nil {
			slog.Error(err.Error())
		}
		conn.Close()
		return false
	}
	playerHashes.Set(hash, conn)
	return true
}

func handleWebSocketHangman(
	conn *websocket.Conn,
	inputChannel *pq.PriorityChannel[interfaces.Input],
	gameObj interfaces.Game,
	reconnect bool,
	hash string,
	playerHashes *conns.Registry,
	session gamesession.Session,
) {
	gState, ok := gameObj.(*hangman)
	if !ok {
		return
	}
	if reconnect {
		if !reconnectHangman(conn, gState, hash, playerHashes, session) {
			return
		}
	} else {
		hash = IDGenerator.GenerateID(32)
		gState.newPlayer(interfaces.Player{
			Username:      session.Username, // "" -> newPlayer names them "Player N"
			PlayerID:      hash,
			GameSessionID: session.ID,
		})
		playerHashes.Set(hash, conn)
	}
	defer conn.Close()

	// push enqueues inp and reports whether it succeeded, logging on failure.
	// A Push only fails once inputChannel has been closed (server shutdown),
	// so there's no point continuing to read from this connection afterward.
	push := func(inp interfaces.Input) bool {
		if err := inputChannel.Push(inp, inp.Priority()); err != nil {
			slog.Error(err.Error())
			return false
		}
		return true
	}

	// Everyone (including this player) gets the new state from the OutputLoop,
	// which is the only goroutine that writes to registered connections.
	if !push(&refreshInput{gameID: gState.gameID}) {
		return
	}
	if !push(chat.NewSyncInput(gState.gameID)) {
		return
	}

	for {
		messageType, p, err := chat.ReadMessage(conn, inputChannel, gState.gameID, hash)
		if err != nil {
			return
		}

		GameID := gState.gameID
		PlayerIndex := slices.IndexFunc(gState.Players(), func(p *interfaces.Player) bool {
			return p.PlayerID == hash
		})
		if messageType == websocket.TextMessage { //nolint:nestif // It's gonna get a little messy
			pString := string(p)
			if len(pString) < 2 {
				continue
			}
			switch pString[:2] {
			case "g:":
				Guess := pString[2:]
				inp := &guessInput{gameID: GameID, playerIndex: PlayerIndex, guess: Guess}
				if !push(inp) {
					return
				}
			case "u:":
				Username := pString[2:]
				inp := &usernameInput{gameID: GameID, playerIndex: PlayerIndex, username: Username}
				if !push(inp) {
					return
				}
			case "w:":
				Word := pString[2:]
				inp := &newWordInput{gameID: GameID, playerIndex: PlayerIndex, newWord: Word}
				if !push(inp) {
					return
				}
			case "r:":
				inp := &randomlyChooseWordInput{gameID: GameID, playerIndex: PlayerIndex}
				if !push(inp) {
					return
				}

			default:
				continue
			}
		}
	}
}
