// Package conns holds every engine player's websocket connection, keyed by
// PlayerID. Route handlers add and remove connections while the OutputLoop
// looks them up, so every access is locked: unsynchronized access to a plain
// map can crash the whole server, not just one game.
//
// The lock only covers the registry itself. Writing to a connection is still
// the OutputLoop's job alone (gorilla allows one writer per connection).
package conns

import (
	"sync"

	"github.com/gorilla/websocket"
)

// Registry maps PlayerIDs to websocket connections. Use New to make one.
type Registry struct {
	mu sync.RWMutex
	m  map[string]*websocket.Conn
}

// New returns an empty Registry.
func New() *Registry {
	return &Registry{m: map[string]*websocket.Conn{}}
}

// Get returns playerID's connection, if it has one.
func (r *Registry) Get(playerID string) (*websocket.Conn, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	c, ok := r.m[playerID]
	return c, ok
}

// Set records conn as playerID's connection, replacing any previous one.
func (r *Registry) Set(playerID string, conn *websocket.Conn) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.m[playerID] = conn
}

// Delete forgets playerID's connection.
func (r *Registry) Delete(playerID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.m, playerID)
}
