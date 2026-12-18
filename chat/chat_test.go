package chat

import (
	"strings"
	"testing"
	"time"

	interfaces "github.com/geofpwhite/html_games_engine/interfaces"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time          { return c.t }
func (c *clock) advance(d time.Duration) { c.t = c.t.Add(d) }

func newTestRoom() (*Room, *clock) {
	c := &clock{t: time.Unix(1_700_000_000, 0)}
	return &Room{now: c.now}, c
}

func TestAddRejectsEmpty(t *testing.T) {
	r, _ := newTestRoom()
	if r.Add("p1", "a", "   ") {
		t.Fatal("blank message accepted")
	}
	if len(r.Payload().Messages) != 0 {
		t.Fatal("blank message stored")
	}
}

func TestAddTrimsAndTruncates(t *testing.T) {
	r, _ := newTestRoom()
	long := strings.Repeat("é", MaxRunes+20)
	if !r.Add("p1", "a", "  "+long+"  ") {
		t.Fatal("long message rejected")
	}
	got := r.Payload().Messages[0].Text
	if n := len([]rune(got)); n != MaxRunes {
		t.Fatalf("got %d runes, want %d", n, MaxRunes)
	}
}

func TestThrottlePerPlayer(t *testing.T) {
	r, c := newTestRoom()
	if !r.Add("p1", "a", "one") {
		t.Fatal("first message rejected")
	}
	if r.Add("p1", "a", "two") {
		t.Fatal("second message within MinInterval accepted")
	}
	if !r.Add("p2", "b", "other player") {
		t.Fatal("other player's message throttled")
	}
	c.advance(MinInterval)
	if !r.Add("p1", "a", "three") {
		t.Fatal("message after MinInterval rejected")
	}
	if n := len(r.Payload().Messages); n != 3 {
		t.Fatalf("got %d messages, want 3", n)
	}
}

func TestHistoryCap(t *testing.T) {
	r, c := newTestRoom()
	for i := range MaxMessages + 5 {
		c.advance(MinInterval)
		r.Add("p1", "a", strings.Repeat("x", i+1))
	}
	msgs := r.Payload().Messages
	if len(msgs) != MaxMessages {
		t.Fatalf("got %d messages, want %d", len(msgs), MaxMessages)
	}
	if len(msgs[0].Text) != 6 {
		t.Fatalf("oldest kept message is %q, want the 6th sent", msgs[0].Text)
	}
}

func TestPayloadIsCopy(t *testing.T) {
	r, _ := newTestRoom()
	r.Add("p1", "a", "hi")
	p := r.Payload()
	p.Messages[0].Text = "changed"
	if r.Payload().Messages[0].Text != "hi" {
		t.Fatal("Payload exposed internal slice")
	}
	if p.Type != "chat" {
		t.Fatalf("type = %q", p.Type)
	}
}

func TestParse(t *testing.T) {
	cases := []struct {
		in   string
		text string
		ok   bool
	}{
		{"chat:hello", "hello", true},
		{"chat:", "", true},
		{"c:", "", false},
		{"ci:1-2-3", "", false},
		{`{"x":1}`, "", false},
	}
	for _, tc := range cases {
		text, ok := Parse([]byte(tc.in))
		if text != tc.text || ok != tc.ok {
			t.Errorf("Parse(%q) = %q, %v; want %q, %v", tc.in, text, ok, tc.text, tc.ok)
		}
	}
}

type fakeGame struct {
	Room
	players []*interfaces.Player
}

func (f *fakeGame) Players() []*interfaces.Player        { return f.players }
func (f *fakeGame) JSON() interfaces.ClientState         { return nil }
func (f *fakeGame) ConsumeWinners() []*interfaces.Player { return nil }

func TestInputSenderNames(t *testing.T) {
	g := &fakeGame{players: []*interfaces.Player{
		{PlayerID: "aaa"},
		{PlayerID: "bbb", Username: "geoff"},
	}}
	clk := &clock{t: time.Unix(0, 0)}
	g.Room.now = clk.now

	NewInput("g", "aaa", "hi").ChangeState(g)
	NewInput("g", "bbb", "yo").ChangeState(g)
	NewInput("g", "zzz", "hey").ChangeState(g)
	NewSyncInput("g").ChangeState(g)

	msgs := g.ChatRoom().Payload().Messages
	want := []string{"Player 1", "geoff", "Spectator"}
	if len(msgs) != len(want) {
		t.Fatalf("got %d messages, want %d", len(msgs), len(want))
	}
	for i, w := range want {
		if msgs[i].Sender != w {
			t.Errorf("msg %d sender = %q, want %q", i, msgs[i].Sender, w)
		}
	}
}
