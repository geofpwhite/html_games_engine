// Package gameregistry holds every running engine game, keyed by game ID.
// Route handlers add games and look them up, the OutputLoop reads them, and
// the GameLoop's cleanup removes idle ones, all on different goroutines, so
// every access is locked: unsynchronized access to a plain map can crash the
// whole server, not just one game.
//
// The lock only covers the registry. Each game guards its own state.
package gameregistry

import (
	"iter"
	"maps"
	"sync"

	interfaces "github.com/geofpwhite/html_games_engine/interfaces"
)

// Registry maps game IDs to games. Use New to make one.
type Registry struct {
	mu sync.RWMutex
	m  map[string]interfaces.Game
}

// New returns an empty Registry.
func New() *Registry {
	return &Registry{m: map[string]interfaces.Game{}}
}

// Get returns the game with this ID, or nil if there is none (like indexing a map).
func (r *Registry) Get(id string) interfaces.Game {
	g, _ := r.Lookup(id)
	return g
}

// Lookup returns the game with this ID and whether it exists.
func (r *Registry) Lookup(id string) (interfaces.Game, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	g, ok := r.m[id]
	return g, ok
}

// Set stores g under id, replacing any game already there.
func (r *Registry) Set(id string, g interfaces.Game) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.m[id] = g
}

// All iterates over a snapshot of the games, so the loop body may take a
// game's own lock (or use the registry) without deadlocking.
func (r *Registry) All() iter.Seq2[string, interfaces.Game] {
	r.mu.RLock()
	snapshot := maps.Clone(r.m)
	r.mu.RUnlock()
	return maps.All(snapshot)
}

// DeleteFunc removes every game for which del returns true. del runs with the
// registry locked, so it must not call back into the registry.
func (r *Registry) DeleteFunc(del func(id string, g interfaces.Game) bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	maps.DeleteFunc(r.m, del)
}
