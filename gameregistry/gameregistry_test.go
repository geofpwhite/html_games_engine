package gameregistry

import (
	"strconv"
	"sync"
	"testing"

	interfaces "github.com/geofpwhite/html_games_engine/interfaces"
)

type fakeGame struct{ name string }

func (*fakeGame) Players() []*interfaces.Player        { return nil }
func (*fakeGame) JSON() interfaces.ClientState         { return nil }
func (*fakeGame) ConsumeWinners() []*interfaces.Player { return nil }

func TestRegistry(t *testing.T) {
	r := New()
	if r.Get("a") != nil {
		t.Fatal("empty registry returned a game")
	}
	if _, ok := r.Lookup("a"); ok {
		t.Fatal("Lookup on empty registry")
	}
	a, b := &fakeGame{"a"}, &fakeGame{"b"}
	r.Set("a", a)
	r.Set("b", b)
	if r.Get("a") != a {
		t.Fatal("Get after Set")
	}
	seen := map[string]bool{}
	for id := range r.All() {
		seen[id] = true
		r.Set("c", &fakeGame{"c"}) // using the registry mid-iteration must not deadlock
	}
	if !seen["a"] || !seen["b"] || len(seen) != 2 {
		t.Fatalf("All saw %v, want a and b only (snapshot)", seen)
	}
	r.DeleteFunc(func(id string, _ interfaces.Game) bool { return id != "b" })
	if r.Get("a") != nil || r.Get("c") != nil || r.Get("b") != b {
		t.Fatal("DeleteFunc removed the wrong games")
	}
}

// Run with -race: concurrent use must not race.
func TestRegistryConcurrent(t *testing.T) {
	r := New()
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			id := strconv.Itoa(i)
			for range 500 {
				r.Set(id, &fakeGame{id})
				r.Get(id)
				for range r.All() {
				}
				r.DeleteFunc(func(k string, _ interfaces.Game) bool { return k == id })
			}
		})
	}
	wg.Wait()
}
