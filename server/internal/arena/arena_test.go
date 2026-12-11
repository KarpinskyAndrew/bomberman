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

// newTestArena returns an arena on arenaTestMap with the given slots joined,
// each with its own outbox as join would give it. Unlike join, it can pick
// any slot, not only the lowest free one.
func newTestArena(t testing.TB, slots ...int) *Arena {
	t.Helper()
	grid, err := game.ParseGrid(arenaTestMap)
	require.NoError(t, err)
	a := New(grid)
	for _, slot := range slots {
		a.round.Join(slot)
		a.outboxes[slot] = newOutbox()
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

func TestTick_PutsTheSnapshotIntoEveryOutbox(t *testing.T) {
	// One encoded frame, but each player gets their own ackSeq: the Seq of
	// the last command the arena consumed from them.
	a := newTestArena(t, 0, 2)
	require.True(t, a.inputs[0].push(game.Command{Seq: 5, Dir: game.Right}))
	require.True(t, a.inputs[2].push(game.Command{Seq: 9, Dir: game.Left}))

	tickN(a, 2)

	for slot, wantAck := range map[int]uint32{0: 5, 2: 9} {
		got, ok := a.outboxes[slot].take(nil)
		require.True(t, ok, "slot %d", slot)
		msg := decodeTaken(t, got)
		require.Equal(t, uint32(2), msg.Tick, "slot %d", slot)
		require.Equal(t, wantAck, msg.AckSeq, "slot %d", slot)
		require.Len(t, msg.Players, 2, "slot %d: everyone sees everyone", slot)
	}
	require.Equal(t, uint32(0), decodeFrame(t, a).AckSeq, "a.frame itself stays at ackSeq 0")
}

func TestTick_NoPutOnOddTicks(t *testing.T) {
	a := newTestArena(t, 0)

	a.tick()

	_, ok := a.outboxes[0].take(nil)
	require.False(t, ok)
	require.Empty(t, a.outboxes[0].ready)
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

// join sends a joinRequest straight to handleControl, the way the Run loop
// will, and returns the answer. The reply buffer of 1 lets this work on
// the test's own goroutine.
func join(t *testing.T, a *Arena) joinResult {
	t.Helper()
	reply := make(chan joinResult, 1)
	a.handleControl(joinRequest{reply: reply})
	select {
	case res := <-reply:
		return res
	default:
		t.Fatal("handleControl did not reply")
		return joinResult{}
	}
}

func TestControl_JoinTakesTheLowestFreeSlot(t *testing.T) {
	a := newTestArena(t) //no slots joined

	first := join(t, a)
	second := join(t, a)

	require.NoError(t, first.err)
	require.NoError(t, second.err)

	require.Equal(t, 0, first.slot)
	require.Equal(t, 1, second.slot)
	require.True(t, a.round.Joined[0])
	require.True(t, a.round.Joined[1])
}

// leave sends a leaveRequest straight to handleControl, from the player who
// holds slot now (its current outbox). Leave has no reply.
func leave(a *Arena, slot int) {
	a.handleControl(leaveRequest{slot: slot, out: a.outboxes[slot]})
}

func TestControl_JoinReturnsTheSlotsRing(t *testing.T) {
	// The connection's reader pushes into this ring (slice 6), so it must be
	// the arena's own ring for that slot, not a copy.
	a := newTestArena(t)
	join(t, a)

	res := join(t, a)

	require.NoError(t, res.err)
	require.Same(t, &a.inputs[1], res.inputs)
}

func TestControl_JoinWhenFull(t *testing.T) {
	a := newTestArena(t)
	for range game.MaxPlayers {
		require.NoError(t, join(t, a).err)
	}

	res := join(t, a)

	require.ErrorIs(t, res.err, errArenaFull)
	require.Nil(t, res.inputs)
	require.Nil(t, res.out)
	require.Equal(t, [game.MaxPlayers]bool{true, true, true, true}, a.round.Joined)
}

func TestControl_LeaveFreesTheSlot(t *testing.T) {
	a := newTestArena(t)
	join(t, a)
	join(t, a)

	leave(a, 0)

	require.False(t, a.round.Joined[0])
	require.True(t, a.round.Joined[1])
	res := join(t, a)
	require.NoError(t, res.err)
	require.Equal(t, 0, res.slot, "the lowest free slot again")
}

func TestControl_LeaveResetsTheSlot(t *testing.T) {
	// Whoever gets the slot next must start clean: no ackSeq, no direction and
	// no unread commands left over from the player before.
	a := newTestArena(t)
	join(t, a)
	require.True(t, a.inputs[0].push(game.Command{Seq: 1, Dir: game.Right}))
	a.tick() // held[0] is now seq 1, Right
	require.True(t, a.inputs[0].push(game.Command{Seq: 2, Dir: game.Right}))
	require.True(t, a.inputs[0].push(game.Command{Seq: 3, Dir: game.Right}))

	leave(a, 0)
	res := join(t, a)

	require.Equal(t, 0, res.slot)
	require.Zero(t, a.held[0])
	require.Zero(t, a.inputs[0].len())
	// Without input, the new player stays on the spawn point.
	tickN(a, game.TicksPerTile)
	require.Equal(t, game.Player{Pos: game.Point{X: 1, Y: 1}}, a.round.Players[0])
}

func TestControl_JoinReturnsTheSlotsOutbox(t *testing.T) {
	// The connection's writer takes frames from this outbox (slice 6), so it
	// must be the one the arena puts into.
	a := newTestArena(t)
	join(t, a)

	res := join(t, a)

	require.NoError(t, res.err)
	require.NotNil(t, res.out)
	require.Same(t, a.outboxes[1], res.out)
}

func TestControl_RejoinGetsANewOutbox(t *testing.T) {
	// A writer left over from the player before must never get the new
	// player's frames.
	a := newTestArena(t)
	old := join(t, a).out

	leave(a, 0)
	res := join(t, a)

	require.Equal(t, 0, res.slot)
	require.NotNil(t, res.out)
	require.NotSame(t, old, res.out)
}

func TestControl_LeaveDropsTheOutbox(t *testing.T) {
	a := newTestArena(t)
	old := join(t, a).out

	leave(a, 0)
	tickN(a, 2)

	require.Nil(t, a.outboxes[0])
	_, ok := old.take(nil)
	require.False(t, ok, "no snapshot after leave")
}

func TestControl_StaleLeaveIsIgnored(t *testing.T) {
	// Player A left slot 0 and player B got it. A second leave from A (a bug,
	// a double cleanup) carries A's old outbox, not B's: it must not kick B out.
	a := newTestArena(t)
	oldOut := join(t, a).out
	leave(a, 0)
	b := join(t, a)
	require.Equal(t, 0, b.slot)
	require.True(t, b.inputs.push(game.Command{Seq: 1, Dir: game.Right}))

	a.handleControl(leaveRequest{slot: 0, out: oldOut})

	require.True(t, a.round.Joined[0])
	require.Same(t, b.out, a.outboxes[0])
	require.Equal(t, 1, a.inputs[0].len(), "B's command is still in the ring")
}

func TestControl_LeaveOfAnEmptySlotIsHarmless(t *testing.T) {
	a := newTestArena(t)
	join(t, a)

	leave(a, 2)

	require.Equal(t, [game.MaxPlayers]bool{true, false, false, false}, a.round.Joined)
}
