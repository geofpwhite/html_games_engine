package conns

import (
	"strconv"
	"sync"
	"testing"

	"github.com/gorilla/websocket"
)

func TestRegistry(t *testing.T) {
	r := New()
	if _, ok := r.Get("a"); ok {
		t.Fatal("empty registry returned a conn")
	}
	c := &websocket.Conn{}
	r.Set("a", c)
	if got, ok := r.Get("a"); !ok || got != c {
		t.Fatal("Get after Set")
	}
	r.Delete("a")
	if _, ok := r.Get("a"); ok {
		t.Fatal("Get after Delete")
	}
}

// Run with -race: concurrent use must not race.
func TestRegistryConcurrent(t *testing.T) {
	r := New()
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			id := strconv.Itoa(i)
			for range 1000 {
				r.Set(id, nil)
				r.Get(id)
				r.Delete(id)
			}
		})
	}
	wg.Wait()
}
