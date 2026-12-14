package ws

import "github.com/KarpinskyAndrew/bomberman/server/internal/game"

type ArenaState struct {
	Type  string `json:"type"`
	Slot  int    `json:"slot"` // the client's slot in the arena, 0–3
	Size  int    `json:"size"`
	Tiles []int  `json:"tiles"`
}

const typeArenaState = "arena_state"

// NewArenaState builds the arena_state message for the client in slot: the
// map, flattened row by row, and the client's slot.
func NewArenaState(g game.Grid, slot int) ArenaState {
	tiles := make([]int, g.Size*g.Size)

	for y := 0; y < g.Size; y++ {
		for x := 0; x < g.Size; x++ {
			tiles[y*g.Size+x] = int(g.At(game.Point{X: x, Y: y}))
		}
	}
	arenaState := ArenaState{Type: typeArenaState, Size: g.Size, Tiles: tiles, Slot: slot}

	return arenaState
}
