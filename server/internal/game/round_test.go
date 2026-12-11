package game

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// newTestRound starts a round on spawningTestMap (5×5, all four corners free)
// and joins the given slots. On this map the spawns are
// slot 0 (1,1), slot 1 (3,3), slot 2 (3,1), slot 3 (1,3).
func newTestRound(t testing.TB, slots ...int) *Round {
	t.Helper()
	grid, err := ParseGrid(spawningTestMap)
	require.NoError(t, err)
	round := NewRound(grid)
	for _, slot := range slots {
		round.Join(slot)
	}
	return round
}

// stepN runs n ticks with the same commands.
func stepN(round *Round, cmds *[MaxPlayers]Command, n int) {
	for range n {
		round.Step(cmds)
	}
}

func TestStep(t *testing.T) {
	round := newTestRound(t, 0, 1)

	cmds := [MaxPlayers]Command{0: {Dir: Down}, 1: {Dir: Up}}
	stepN(round, &cmds, TicksPerTile)

	require.Equal(t, Player{Pos: Point{1, 2}, Dir: Down}, round.Players[0])
	require.Equal(t, Player{Pos: Point{3, 2}, Dir: Up}, round.Players[1])
	require.Equal(t, uint32(TicksPerTile), round.Tick)
}

func TestStep_PlayerWithoutCommandStays(t *testing.T) {
	round := newTestRound(t, 0, 1)

	cmds := [MaxPlayers]Command{0: {Dir: Right}} // slot 1 holds no key
	stepN(round, &cmds, TicksPerTile)

	require.Equal(t, Point{2, 1}, round.Players[0].Pos)
	require.Equal(t, Player{Pos: Point{3, 3}}, round.Players[1])
}

func TestStep_TickCountsWithoutPlayers(t *testing.T) {
	round := newTestRound(t)

	var cmds [MaxPlayers]Command
	stepN(round, &cmds, 3)

	require.Equal(t, uint32(3), round.Tick)
}

func TestStep_EmptySlotIsIgnored(t *testing.T) {
	round := newTestRound(t, 0)
	// Stale data in a slot nobody joined: it must not move, even with a command.
	round.Players[2] = Player{Pos: Point{1, 3}}

	cmds := [MaxPlayers]Command{2: {Dir: Right}}
	stepN(round, &cmds, TicksPerTile)

	require.Equal(t, Player{Pos: Point{1, 3}}, round.Players[2])
}

func TestStep_PlayersCanShareATile(t *testing.T) {
	// SPEC §4.2: players do not block each other. Slot 0 walks down from
	// (1,1) and slot 1 walks left from (3,3); both end on (1,3).
	round := newTestRound(t, 0, 1)

	cmds := [MaxPlayers]Command{0: {Dir: Down}, 1: {Dir: Left}}
	stepN(round, &cmds, 2*TicksPerTile)

	require.Equal(t, Point{1, 3}, round.Players[0].Pos)
	require.Equal(t, Point{1, 3}, round.Players[1].Pos)
	require.Equal(t, round.Players[0].Tile(), round.Players[1].Tile())
}

func TestJoin(t *testing.T) {
	round := newTestRound(t, 0, 1)

	require.Equal(t, [MaxPlayers]bool{true, true, false, false}, round.Joined)
	require.Equal(t, Player{Pos: Point{1, 1}}, round.Players[0])
	require.Equal(t, Player{Pos: Point{3, 3}}, round.Players[1])
	require.Equal(t, Player{}, round.Players[2], "an unjoined slot stays empty")
	require.Equal(t, Player{}, round.Players[3], "an unjoined slot stays empty")
}

func TestJoin_EverySlotOnItsCorner(t *testing.T) {
	round := newTestRound(t, 0, 1, 2, 3)

	require.Equal(t, [MaxPlayers]bool{true, true, true, true}, round.Joined)
	// P1 top left, P2 bottom right, P3 top right, P4 bottom left.
	want := [MaxPlayers]Point{{1, 1}, {3, 3}, {3, 1}, {1, 3}}
	for slot, pos := range want {
		require.Equal(t, Player{Pos: pos}, round.Players[slot], "slot %d", slot)
	}
}

func TestJoin_ResetsThePlayer(t *testing.T) {
	// Joining a slot again starts a fresh player on the spawn, wherever
	// the old one was and whatever it was doing.
	round := newTestRound(t, 0)
	cmds := [MaxPlayers]Command{0: {Dir: Right}}
	stepN(round, &cmds, TicksPerTile+3) // one tile and 3 ticks into the next

	round.Join(0)

	require.Equal(t, Player{Pos: Point{1, 1}}, round.Players[0])
}

func TestJoin_DoesNotTouchOtherSlots(t *testing.T) {
	round := newTestRound(t, 0)
	cmds := [MaxPlayers]Command{0: {Dir: Right}}
	stepN(round, &cmds, 4)
	before := round.Players[0]

	round.Join(1)

	require.Equal(t, before, round.Players[0])
}

func TestLeave(t *testing.T) {
	// Leaving empties the slot completely: no stale player stays behind
	// for snapshots, fire or pickups to find by mistake.
	round := newTestRound(t, 0, 1)
	cmds := [MaxPlayers]Command{1: {Dir: Up}}
	stepN(round, &cmds, 4) // slot 1 leaves mid-step

	round.Leave(1)

	require.Equal(t, [MaxPlayers]bool{true, false, false, false}, round.Joined)
	require.Equal(t, Player{}, round.Players[1])
	require.Equal(t, Player{Pos: Point{1, 1}}, round.Players[0], "other slots are untouched")
}

func TestLeave_SlotStaysEmptyWhileTheRoundRuns(t *testing.T) {
	round := newTestRound(t, 0, 1)
	round.Leave(1)

	cmds := [MaxPlayers]Command{1: {Dir: Up}} // a late command from the old connection
	stepN(round, &cmds, TicksPerTile)

	require.False(t, round.Joined[1])
	require.Equal(t, Player{}, round.Players[1])
}

func TestLeave_RejoinStartsOnTheSpawn(t *testing.T) {
	round := newTestRound(t, 1)
	cmds := [MaxPlayers]Command{1: {Dir: Up}}
	stepN(round, &cmds, TicksPerTile+2)
	round.Leave(1)

	round.Join(1)

	require.True(t, round.Joined[1])
	require.Equal(t, Player{Pos: Point{3, 3}}, round.Players[1])
}

func TestLeave_EmptySlotIsHarmless(t *testing.T) {
	round := newTestRound(t, 0)
	before := *round

	round.Leave(2) // nobody is in slot 2

	require.Equal(t, before, *round)
}

func TestStep_DoesNotAllocate(t *testing.T) {
	round := newTestRound(t, 0, 1, 2, 3)
	dirs := [...]Dir{Right, Down, Left, Up, DirNone}
	var cmds [MaxPlayers]Command
	tick := 0

	allocs := testing.AllocsPerRun(10000, func() {
		// Change the keys now and then, so the runs go through starting,
		// turning, reversing and stopping, not just standing against a wall.
		for slot := range MaxPlayers {
			cmds[slot].Dir = dirs[(tick/7+slot)%len(dirs)]
		}
		tick++
		round.Step(&cmds)
	})

	require.Zero(t, allocs, "Step must not allocate")
}

func BenchmarkStep(b *testing.B) {
	round := newTestRound(b, 0, 1, 2, 3)
	dirs := [...]Dir{Right, Down, Left, Up, DirNone}
	var cmds [MaxPlayers]Command
	tick := 0

	b.ReportAllocs()
	for b.Loop() {
		for slot := range MaxPlayers {
			cmds[slot].Dir = dirs[(tick/7+slot)%len(dirs)]
		}
		tick++
		round.Step(&cmds)
	}
}
