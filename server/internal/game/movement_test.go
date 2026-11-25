package game

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// walkingTestMap is a hand-drawn 5×5 map used by several tests.
//
//	    x 01234
//	y=0   #####
//	y=1   #...#
//	y=2   #.#.#   pillar at (2,2)
//	y=3   #+..#   soft wall at (1,3)
//	y=4   #####
const walkingTestMap = `
	#####
	#...#
	#.#.#
	#+..#
	#####
`

// hold returns n ticks of holding direction d.
func hold(d Dir, n int) []Dir {
	ticks := make([]Dir, n)
	for i := range ticks {
		ticks[i] = d
	}
	return ticks
}

// then joins tick sequences, e.g. then(hold(Right, 4), hold(Left, 1)).
func then(parts ...[]Dir) []Dir {
	var ticks []Dir
	for _, p := range parts {
		ticks = append(ticks, p...)
	}
	return ticks
}

func TestDirOpposite(t *testing.T) {
	tests := []struct{ d, want Dir }{
		{Up, Down},
		{Down, Up},
		{Left, Right},
		{Right, Left},
		{DirNone, DirNone},
	}
	for _, tt := range tests {
		require.Equal(t, tt.want, tt.d.Opposite(), "opposite of %d", tt.d)
	}
}

func TestPointNext(t *testing.T) {
	p := Point{X: 3, Y: 5}
	tests := []struct {
		d    Dir
		want Point
	}{
		{Up, Point{3, 4}}, // y grows downward, as on the screen
		{Down, Point{3, 6}},
		{Left, Point{2, 5}},
		{Right, Point{4, 5}},
		{DirNone, Point{3, 5}},
	}
	for _, tt := range tests {
		require.Equal(t, tt.want, p.Next(tt.d), "next from %v going %d", p, tt.d)
	}
}

func TestGridWalkable(t *testing.T) {
	g, err := ParseGrid(walkingTestMap)
	require.NoError(t, err)

	tests := []struct {
		name string
		p    Point
		want bool
	}{
		{"empty", Point{1, 1}, true},
		{"border hard wall", Point{0, 1}, false},
		{"pillar", Point{2, 2}, false},
		{"soft wall", Point{1, 3}, false},
		{"left of the map", Point{-1, 1}, false},
		{"above the map", Point{1, -1}, false},
		{"right of the map", Point{5, 1}, false}, // inside the 21-wide array, outside a 5×5 map
		{"below the map", Point{1, 5}, false},
	}
	for _, tt := range tests {
		require.Equal(t, tt.want, g.Walkable(tt.p), tt.name)
	}
}

// TestPlayerTile checks which tile a player occupies (SPEC §4.4): the tile the
// step started from until they are more than 50 % of the way, then the next
// one. With 9 ticks per tile the switch is between Progress 4 and 5.
func TestPlayerTile(t *testing.T) {
	tests := []struct {
		name   string
		player Player
		want   Point
	}{
		{"standing still", Player{Pos: Point{2, 2}}, Point{2, 2}},
		{"a step just chosen, not started", Player{Pos: Point{2, 2}, Dir: Right}, Point{2, 2}},

		{"right 4 of 9: still on the start", Player{Pos: Point{2, 2}, Dir: Right, Progress: 4}, Point{2, 2}},
		{"right 5 of 9: on the next tile", Player{Pos: Point{2, 2}, Dir: Right, Progress: 5}, Point{3, 2}},
		{"left 4 of 9: still on the start", Player{Pos: Point{2, 2}, Dir: Left, Progress: 4}, Point{2, 2}},
		{"left 5 of 9: on the next tile", Player{Pos: Point{2, 2}, Dir: Left, Progress: 5}, Point{1, 2}},
		{"down 4 of 9: still on the start", Player{Pos: Point{2, 2}, Dir: Down, Progress: 4}, Point{2, 2}},
		{"down 5 of 9: on the next tile", Player{Pos: Point{2, 2}, Dir: Down, Progress: 5}, Point{2, 3}},
		{"up 4 of 9: still on the start", Player{Pos: Point{2, 2}, Dir: Up, Progress: 4}, Point{2, 2}},
		{"up 5 of 9: on the next tile", Player{Pos: Point{2, 2}, Dir: Up, Progress: 5}, Point{2, 1}},

		{"right 1 of 9: just left the start", Player{Pos: Point{2, 2}, Dir: Right, Progress: 1}, Point{2, 2}},
		{"right 8 of 9: one tick before arriving", Player{Pos: Point{2, 2}, Dir: Right, Progress: 8}, Point{3, 2}},

		// Pos is where the current step started. A reversal turns the step around,
		// so the tile the player was heading to becomes the new start:
		// right 4 of 9 from (1,1), then Left → Pos (2,1), Left, 5 of 9; this tick's
		// move makes it 6 of 9, which is past half way, so the player is on (1,1).
		{"after a reversal", Player{Pos: Point{2, 1}, Dir: Left, Progress: 6}, Point{1, 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, tt.player.Tile())
		})
	}
}

func TestStepMovement(t *testing.T) {
	tests := []struct {
		name  string
		start Player
		held  []Dir // the direction held on each tick, in order
		want  Player
	}{
		{
			name:  "doesnt move without a key",
			start: Player{Pos: Point{1, 1}},
			held:  hold(DirNone, 3),
			want:  Player{Pos: Point{1, 1}},
		},
		{
			name:  "halfway through a step the player has not arrived yet",
			start: Player{Pos: Point{1, 1}},
			held:  hold(Right, 4),
			want:  Player{Pos: Point{1, 1}, Dir: Right, Progress: 4},
		},
		{
			// Dir stays Right on the new tile: standing on a tile, it is the
			// direction the player faces.
			name:  "goes right one tile in 9 ticks",
			start: Player{Pos: Point{1, 1}},
			held:  hold(Right, TicksPerTile),
			want:  Player{Pos: Point{2, 1}, Dir: Right},
		},
		{
			name:  "keeps walking while the key is held",
			start: Player{Pos: Point{1, 1}},
			held:  hold(Right, TicksPerTile+1),
			want:  Player{Pos: Point{2, 1}, Dir: Right, Progress: 1},
		},
		{
			name:  "goes down one tile",
			start: Player{Pos: Point{3, 1}},
			held:  hold(Down, TicksPerTile),
			want:  Player{Pos: Point{3, 2}, Dir: Down},
		},
		{
			name:  "goes left one tile",
			start: Player{Pos: Point{3, 1}},
			held:  hold(Left, TicksPerTile),
			want:  Player{Pos: Point{2, 1}, Dir: Left},
		},
		{
			name:  "goes up one tile",
			start: Player{Pos: Point{3, 3}},
			held:  hold(Up, TicksPerTile),
			want:  Player{Pos: Point{3, 2}, Dir: Up},
		},
		{
			// 2 tiles in 18 ticks, then the border wall at (4,1) blocks:
			// the player stays on (3,1), facing the wall.
			name:  "walks tile after tile and stops in front of the wall",
			start: Player{Pos: Point{1, 1}},
			held:  hold(Right, 3*TicksPerTile),
			want:  Player{Pos: Point{3, 1}, Dir: Right},
		},
		{
			name:  "releasing the key mid-step finishes the step",
			start: Player{Pos: Point{1, 1}},
			held:  then(hold(Right, 1), hold(DirNone, TicksPerTile-1)),
			want:  Player{Pos: Point{2, 1}, Dir: Right},
		},
		{
			// The decision is made on the tile, every tick: no key, no step.
			name:  "releasing the key on a tile stops the player",
			start: Player{Pos: Point{1, 1}},
			held:  then(hold(Right, TicksPerTile), hold(DirNone, 3)),
			want:  Player{Pos: Point{2, 1}, Dir: Right},
		},
		{
			// A blocked key still turns the player to face that way.
			name:  "the hard wall on the border blocks",
			start: Player{Pos: Point{1, 1}},
			held:  hold(Up, TicksPerTile),
			want:  Player{Pos: Point{1, 1}, Dir: Up},
		},
		{
			name:  "a pillar blocks",
			start: Player{Pos: Point{1, 2}},
			held:  hold(Right, TicksPerTile),
			want:  Player{Pos: Point{1, 2}, Dir: Right},
		},
		{
			name:  "a soft wall blocks",
			start: Player{Pos: Point{1, 2}},
			held:  hold(Down, TicksPerTile),
			want:  Player{Pos: Point{1, 2}, Dir: Down},
		},
		{
			// Reversing flips the step so it starts from the tile ahead:
			// 4 of 9 ticks to the right becomes 5 of 9 to the left,
			// and this tick's move makes it 6.
			name:  "reversing mid-step turns back at once",
			start: Player{Pos: Point{1, 1}},
			held:  then(hold(Right, 4), hold(Left, 1)),
			want:  Player{Pos: Point{2, 1}, Dir: Left, Progress: 6},
		},
		{
			name:  "after reversing, as many ticks back return the player to the start",
			start: Player{Pos: Point{1, 1}},
			held:  then(hold(Right, 4), hold(Left, 4)),
			want:  Player{Pos: Point{1, 1}, Dir: Left},
		},
		{
			// On a tile (Progress 0) there is nothing to flip: 9 - 0 = 9 is
			// not a valid progress. The player just starts a step left.
			name:  "reversing right after arriving starts a step back",
			start: Player{Pos: Point{2, 1}, Dir: Right},
			held:  hold(Left, 1),
			want:  Player{Pos: Point{2, 1}, Dir: Left, Progress: 1},
		},
		{
			// Progress 0 means the player stands exactly on a tile,
			// so a perpendicular turn is not buffered but applied at once.
			name:  "a perpendicular turn right after arriving applies at once",
			start: Player{Pos: Point{1, 1}, Dir: Right},
			held:  hold(Down, 1),
			want:  Player{Pos: Point{1, 1}, Dir: Down, Progress: 1},
		},
		{
			name:  "a perpendicular turn mid-step is buffered",
			start: Player{Pos: Point{2, 1}},
			held:  then(hold(Right, 4), hold(Down, 1)),
			want:  Player{Pos: Point{2, 1}, Dir: Right, Progress: 5, Buffered: Down},
		},
		{
			// Arrival at (3,1) on tick 9 only moves Pos; the buffered Down
			// waits there and is used on tick 10, the first tick on the tile.
			name:  "a perpendicular turn waits for the next tile",
			start: Player{Pos: Point{2, 1}},
			held:  then(hold(Right, 4), hold(Down, 6)),
			want:  Player{Pos: Point{3, 1}, Dir: Down, Progress: 1},
		},
		{
			name:  "on arrival the buffered turn is kept until the next tick",
			start: Player{Pos: Point{2, 1}},
			held:  then(hold(Right, 4), hold(Down, 1), hold(DirNone, 4)),
			want:  Player{Pos: Point{3, 1}, Dir: Right, Buffered: Down},
		},
		{
			// A tap is a deliberate input, so it is taken even with no key held.
			name:  "a turn tapped and released mid-step is still taken on the next tile",
			start: Player{Pos: Point{2, 1}},
			held:  then(hold(Right, 4), hold(Down, 1), hold(DirNone, 5)),
			want:  Player{Pos: Point{3, 1}, Dir: Down, Progress: 1},
		},
		{
			// The pillar at (2,2) blocks Down on (2,1). A command carries only
			// the latest key, so the server cannot know Right is still held:
			// a blocked turn stops the player, and they stay while Down is held.
			name:  "a blocked turn stops the player",
			start: Player{Pos: Point{1, 1}},
			held:  then(hold(Right, 4), hold(Down, 5+TicksPerTile)),
			want:  Player{Pos: Point{2, 1}, Dir: Down},
		},
		{
			// A blocked tap is used up, so it does not fire later.
			name:  "a blocked tapped turn is dropped",
			start: Player{Pos: Point{1, 1}},
			held:  then(hold(Right, 4), hold(Down, 1), hold(DirNone, 4+TicksPerTile)),
			want:  Player{Pos: Point{2, 1}, Dir: Down},
		},
		{
			name:  "a reversal cancels a buffered turn",
			start: Player{Pos: Point{3, 1}},
			held:  then(hold(Left, 4), hold(Up, 1), hold(Right, 1), hold(DirNone, 5)),
			want:  Player{Pos: Point{3, 1}, Dir: Right},
		},
		{
			name:  "the newest perpendicular tap replaces the buffered one",
			start: Player{Pos: Point{2, 1}},
			held:  then(hold(Right, 3), hold(Up, 1), hold(Down, 1), hold(DirNone, 5)),
			want:  Player{Pos: Point{3, 1}, Dir: Down, Progress: 1},
		},
		{
			// Holding Right again is newer than the Down tap, so it wins:
			// on (3,1) Right is blocked by the border and the player stops.
			name:  "holding the current direction again replaces a buffered turn",
			start: Player{Pos: Point{2, 1}},
			held:  then(hold(Right, 4), hold(Down, 1), hold(Right, 5)),
			want:  Player{Pos: Point{3, 1}, Dir: Right},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g, err := ParseGrid(walkingTestMap)
			require.NoError(t, err)

			p := tt.start
			for _, held := range tt.held {
				stepMovement(&g, &p, held)
			}

			require.Equal(t, tt.want, p)
		})
	}
}
