// Package store provides the Store interface for account data access.
package store

import "context"

// User is the public representation of a user, safe to hand back to callers.
type User struct {
	ID       int32
	Username string
}

// UserStats summarizes a user's play history across all games.
type UserStats struct {
	GamesPlayed  int64
	TotalSeconds float64
	GamesWon     int64
}

// Store defines the interface for all account data access operations.
type Store interface {
	UserStore
	SessionStore
}

// UserStore defines data access operations for user accounts.
type UserStore interface {
	// Register creates a new user with the given username and password, returning the new user's ID.
	Register(ctx context.Context, username, password string) (int32, error)
	// Login authenticates a user by username and password, returning the user's ID on success.
	Login(ctx context.Context, username, password string) (int32, error)
	// GetUser retrieves a user by their ID.
	GetUser(ctx context.Context, userID int32) (User, error)
	// GetUserByUsername retrieves a user by their username.
	GetUserByUsername(ctx context.Context, username string) (User, error)
	// UpdateUserPassword updates the password for the given user.
	UpdateUserPassword(ctx context.Context, userID int32, newPassword string) error
	// DeleteUser deletes a user by their ID.
	DeleteUser(ctx context.Context, userID int32) error
	// GetUsernames retrieves all usernames.
	GetUsernames(ctx context.Context) ([]string, error)
}

// SessionStore defines data access operations for game sessions and play history.
type SessionStore interface {
	// StartGameSession records that a user has started playing a game of the given type,
	// returning the new session's ID.
	StartGameSession(ctx context.Context, userID int32, gameType string) (int32, error)
	// EndGameSession records that a game session has ended.
	EndGameSession(ctx context.Context, sessionID int32) error
	// GetUserStats summarizes the given user's play history across all games.
	GetUserStats(ctx context.Context, userID int32) (UserStats, error)
	// IncrementGameSessionWins records that the player behind sessionID won a round.
	IncrementGameSessionWins(ctx context.Context, sessionID int32) error
}
