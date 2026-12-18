package whiteboard

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"slices"
	"sync"

	IDGenerator "github.com/geofpwhite/html_games_engine/IDGenerator"
	"github.com/geofpwhite/html_games_engine/chat"
	"github.com/geofpwhite/html_games_engine/interfaces"
	"github.com/geofpwhite/paint"
)

type whiteboard struct {
	chat.Room
	mut        *sync.RWMutex
	img        image.RGBA
	lastChange drawChange
	players    []*interfaces.Player
	needsFull  bool
}

type drawChange struct {
	x, y   int
	color  color.RGBA
	radius int
}

type drawInput struct {
	gameID string
	x, y   int
	color  color.RGBA
	radius int
}

func (di *drawInput) GameID() string   { return di.gameID }
func (di *drawInput) PlayerIndex() int { return -1 }
func (di *drawInput) Priority() int    { return interfaces.PriorityNormal }
func (di *drawInput) ChangeState(gameObj interfaces.Game) {
	if gState, ok := gameObj.(*whiteboard); ok {
		gState.mut.Lock()
		defer gState.mut.Unlock()
		bounds := gState.img.Bounds()
		r := di.radius
		for dx := -r; dx <= r; dx++ {
			for dy := -r; dy <= r; dy++ {
				if dx*dx+dy*dy > r*r {
					continue
				}
				px, py := di.x+dx, di.y+dy
				if px >= bounds.Min.X && px < bounds.Max.X && py >= bounds.Min.Y && py < bounds.Max.Y {
					gState.img.Set(px, py, di.color)
				}
			}
		}
		gState.lastChange = drawChange{x: di.x, y: di.y, color: di.color, radius: di.radius}
	}
}

type clearInput struct {
	gameID string
}

func (ci *clearInput) GameID() string   { return ci.gameID }
func (ci *clearInput) PlayerIndex() int { return -1 }
func (ci *clearInput) Priority() int    { return interfaces.PriorityNormal }
func (ci *clearInput) ChangeState(gameObj interfaces.Game) {
	if gState, ok := gameObj.(*whiteboard); ok {
		gState.mut.Lock()
		defer gState.mut.Unlock()
		fillWhite(&gState.img)
		gState.needsFull = true
	}
}

type lineInput struct {
	gameID         string
	x1, y1, x2, y2 int
	clr            color.RGBA
	thickness      int
}

func (li *lineInput) GameID() string   { return li.gameID }
func (li *lineInput) PlayerIndex() int { return -1 }
func (li *lineInput) Priority() int    { return interfaces.PriorityNormal }
func (li *lineInput) ChangeState(gameObj interfaces.Game) {
	if gState, ok := gameObj.(*whiteboard); ok {
		gState.mut.Lock()
		defer gState.mut.Unlock()
		paint.DrawLine(&gState.img,
			paint.Coords{
				X: li.x1,
				Y: li.y1,
			},
			paint.Coords{
				X: li.x2, Y: li.y2,
			}, li.clr, li.thickness, false)
		gState.needsFull = true
	}
}

type rectInput struct {
	gameID         string
	x1, y1, x2, y2 int
	clr            color.RGBA
	thickness      int
	thetaDeg       float64
}

func (ri *rectInput) GameID() string   { return ri.gameID }
func (ri *rectInput) PlayerIndex() int { return -1 }
func (ri *rectInput) Priority() int    { return interfaces.PriorityNormal }
func (ri *rectInput) ChangeState(gameObj interfaces.Game) {
	gState, ok := gameObj.(*whiteboard)
	if !ok {
		return
	}
	gState.mut.Lock()
	defer gState.mut.Unlock()
	if ri.thetaDeg != 0 {
		theta := ri.thetaDeg * math.Pi / 180
		paint.DrawRotatedRectangle(
			&gState.img,
			paint.Coords{
				X: ri.x1,
				Y: ri.y1,
			},
			paint.Coords{
				X: ri.x2,
				Y: ri.y2,
			},
			theta,
			ri.clr,
			ri.thickness,
			false,
		)
		gState.needsFull = true
		return
	}
	paint.DrawRectangle(
		&gState.img,
		paint.Coords{
			X: ri.x1,
			Y: ri.y1,
		},
		paint.Coords{
			X: ri.x2,
			Y: ri.y2,
		},
		ri.clr,
		ri.thickness,
		false,
	)
	gState.needsFull = true
}

type circleInput struct {
	gameID string
	x, y   int
	radius int
	clr    color.RGBA
	filled bool
}

func (ci *circleInput) GameID() string   { return ci.gameID }
func (ci *circleInput) PlayerIndex() int { return -1 }
func (ci *circleInput) Priority() int    { return interfaces.PriorityNormal }
func (ci *circleInput) ChangeState(gameObj interfaces.Game) {
	if gState, ok := gameObj.(*whiteboard); ok {
		gState.mut.Lock()
		defer gState.mut.Unlock()
		center := paint.Coords{X: ci.x, Y: ci.y}
		if ci.filled {
			paint.DrawFilledCircle(&gState.img, ci.clr, ci.radius, center)
		} else {
			paint.DrawCircle(&gState.img, ci.clr, ci.radius, center)
		}
		gState.needsFull = true
	}
}

func fillWhite(img *image.RGBA) {
	b := img.Bounds()
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			img.SetRGBA(x, y, white)
		}
	}
}

func NewWhiteboard(w, h int) (*whiteboard, string) {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	fillWhite(img)
	wb := whiteboard{img: *img, mut: &sync.RWMutex{}}
	return &wb, IDGenerator.GenerateID(6)
}

func (wb *whiteboard) Players() []*interfaces.Player {
	wb.mut.RLock()
	defer wb.mut.RUnlock()
	return slices.Clone(wb.players)
}

// addPlayer adds p as the newest participant.
func (wb *whiteboard) addPlayer(p *interfaces.Player) {
	wb.mut.Lock()
	defer wb.mut.Unlock()
	p.PlayerIndex = len(wb.players)
	wb.players = append(wb.players, p)
}

// ConsumeWinners always returns nil - a whiteboard is collaborative, not competitive.
func (wb *whiteboard) ConsumeWinners() []*interfaces.Player { return nil }

type whiteboardDelta struct {
	Type   string `json:"type"`
	X      int    `json:"x"`
	Y      int    `json:"y"`
	R      uint8  `json:"r"`
	G      uint8  `json:"g"`
	B      uint8  `json:"b"`
	A      uint8  `json:"a"`
	Radius int    `json:"radius"`
}

type whiteboardFull struct {
	Type string `json:"type"`
	Png  []byte `json:"png"`
}

func (wb *whiteboard) JSON() interfaces.ClientState {
	wb.mut.Lock()
	full := wb.needsFull
	wb.needsFull = false
	c := wb.lastChange
	wb.mut.Unlock()
	if full {
		if pngBytes, err := wb.encodedPNG(); err == nil {
			return whiteboardFull{Type: "full", Png: pngBytes}
		}
	}
	return whiteboardDelta{
		Type:   "delta",
		X:      c.x,
		Y:      c.y,
		R:      c.color.R,
		G:      c.color.G,
		B:      c.color.B,
		A:      c.color.A,
		Radius: c.radius,
	}
}

// encodedPNG encodes the current canvas. It copies the pixels under the lock
// and encodes the copy after unlocking, so drawing isn't held up by the encode.
func (wb *whiteboard) encodedPNG() ([]byte, error) {
	wb.mut.RLock()
	img := image.RGBA{Pix: slices.Clone(wb.img.Pix), Stride: wb.img.Stride, Rect: wb.img.Rect}
	wb.mut.RUnlock()
	var buf bytes.Buffer
	if err := png.Encode(&buf, &img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
