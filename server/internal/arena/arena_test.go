package arena

import (
	"testing"

	"github.com/KarpinskyAndrew/bomberman/server/internal/game"
	"github.com/KarpinskyAndrew/bomberman/server/internal/proto"
	"github.com/stretchr/testify/require"
)

// arenaTestMap is a 5×5 map with all four spawn corners free:
// slot 0 (1,1), slot 1 (3,3), slot 2 (3,1), slot 3 (1,3).
const arenaTestMap = `
	#####
	#...#
	#.#.#
	#...#
	#####
`

// newTestArena returns an arena on arenaTestMap with the given slots joined.
func newTestArena(t testing.TB, slots ...int) *Arena {
	t.Helper()
	grid, err := game.ParseGrid(arenaTestMap)
	require.NoError(t, err)
	a := New(grid)
	for _, slot := range slots {
		a.round.Join(slot)
	}
	return a
}

// decodeFrame decodes the arena's last encoded TICK, as a client would.
func decodeFrame(t *testing.T, a *Arena) proto.Tick {
	t.Helper()
	var got proto.Tick
	require.NoError(t, proto.DecodeTick(a.frame, &got))
	return got
}

// tickN runs n ticks.
func tickN(a *Arena, n int) {
	for range n {
		a.tick()
	}
}

func TestTick_CommandMovesThePlayer(t *testing.T) {
	a := newTestArena(t, 0)
	require.True(t, a.inputs[0].push(game.Command{Seq: 1, Dir: game.Right}))

	a.tick()

	require.Equal(t, game.Player{Pos: game.Point{X: 1, Y: 1}, Dir: game.Right, Progress: 1}, a.round.Players[0])
	require.Equal(t, uint32(1), a.round.Tick)
}

func TestTick_ConsumesOneCommandPerTick(t *testing.T) {
	// Sending faster than 60 Hz must not move a player faster (S&N §6.2):
	// the extra commands wait in the ring for later ticks.
	a := newTestArena(t, 0)
	first := game.Command{Seq: 1, Dir: game.Right}
	require.True(t, a.inputs[0].push(first))
	require.True(t, a.inputs[0].push(game.Command{Seq: 2, Dir: game.Right}))
	require.True(t, a.inputs[0].push(game.Command{Seq: 3, Dir: game.Right}))

	a.tick()

	require.Equal(t, 2, a.inputs[0].len())
	require.Equal(t, first, a.held[0])
	require.Equal(t, 1, a.round.Players[0].Progress)
}

func TestTick_EmptyRingRepeatsTheDirectionWithoutTheBomb(t *testing.T) {
	// A late packet must not make the player stop at the next tile, but a
	// bomb press must never be repeated.
	a := newTestArena(t, 0)
	require.True(t, a.inputs[0].push(game.Command{Seq: 5, Dir: game.Right, Bomb: true}))

	// One whole step to (2,1), then one more tick: only a repeated Right
	// starts the next step. Without input the player would stop on (2,1).
	tickN(a, game.TicksPerTile+1)

	require.Equal(t, game.Command{Seq: 5, Dir: game.Right}, a.held[0])
	require.Equal(t, game.Player{Pos: game.Point{X: 2, Y: 1}, Dir: game.Right, Progress: 1}, a.round.Players[0])
}

func TestTick_NoInputYetStandsStill(t *testing.T) {
	a := newTestArena(t, 0)

	tickN(a, game.TicksPerTile)

	require.Equal(t, game.Player{Pos: game.Point{X: 1, Y: 1}}, a.round.Players[0])
	require.Equal(t, uint32(game.TicksPerTile), a.round.Tick)
}

func TestTick_IgnoresUnjoinedSlots(t *testing.T) {
	// A command for an empty slot stays in its ring: tick neither consumes it
	// nor moves a player who isn't there.
	a := newTestArena(t, 0)
	require.True(t, a.inputs[2].push(game.Command{Seq: 1, Dir: game.Left}))

	a.tick()

	require.Equal(t, 1, a.inputs[2].len())
	require.Zero(t, a.held[2])
	require.Zero(t, a.round.Players[2])
}

func TestTick_NoSnapshotOnTheFirstTick(t *testing.T) {
	// Snapshots go out on every 2nd tick (30 Hz, PROTOCOL.md §3).
	a := newTestArena(t, 0)

	a.tick()

	require.Empty(t, a.frame)
}

func TestTick_SnapshotEverySecondTick(t *testing.T) {
	a := newTestArena(t, 0, 2)
	require.True(t, a.inputs[0].push(game.Command{Seq: 1, Dir: game.Right}))

	tickN(a, 2)

	// Written out in full, not built by a helper: a helper sharing a mistake
	// with encodeSnapshot would make this pass for the wrong reason.
	want := proto.Tick{
		Tick:   2,
		AckSeq: 0, // patched per connection later, never by the arena
		Players: []proto.PlayerSnap{
			{Slot: 0, X: 1, Y: 1, Dir: game.Right, Progress: 2, HP: 3, Range: 2, BombCap: 1, BombsActive: 0, Flags: 0x01},
			{Slot: 2, X: 3, Y: 1, Dir: game.DirNone, Progress: 0, HP: 3, Range: 2, BombCap: 1, BombsActive: 0, Flags: 0x01},
		},
	}
	require.Equal(t, want, decodeFrame(t, a))
}

func TestTick_SnapshotNotRebuiltOnOddTicks(t *testing.T) {
	a := newTestArena(t, 0)

	tickN(a, 3)

	require.Equal(t, uint32(2), decodeFrame(t, a).Tick)
}

func TestTick_DoesNotAllocate(t *testing.T) {
	// tick runs 60 times a second for every arena.
	a := newTestArena(t, 0, 1, 2, 3)
	seq := uint32(0)

	allocs := testing.AllocsPerRun(1000, func() {
		seq++
		for slot := range game.MaxPlayers {
			a.inputs[slot].push(game.Command{Seq: seq, Dir: game.Right})
		}
		a.tick()
	})

	require.Zero(t, allocs)
}
