package arena

import (
	"testing"

	"github.com/KarpinskyAndrew/bomberman/server/internal/game"
	"github.com/stretchr/testify/require"
)

// seatOf builds the Seat that Join returns for res, so these tests can work
// without Run: they join through handleControl and play the arena by hand.
func seatOf(a *Arena, res joinResult) *Seat {
	return &Seat{slot: res.slot, inputs: res.inputs, out: res.out, grid: res.grid, arena: a}
}

// handleNext lets the arena handle the next queued control message, the way
// Run would, and fails if there is none.
func handleNext(t *testing.T, a *Arena) {
	t.Helper()
	select {
	case msg := <-a.control:
		a.handleControl(msg)
	default:
		t.Fatal("no control message was sent")
	}
}

func TestSeat_Slot(t *testing.T) {
	a := newTestArena(t)
	join(t, a)

	seat := seatOf(a, join(t, a))

	require.Equal(t, 1, seat.Slot())
}

func TestSeat_GridIsTheArenasMap(t *testing.T) {
	a := newTestArena(t)
	want := a.round.Grid

	seat := seatOf(a, join(t, a))

	require.Equal(t, want, seat.Grid())
}

func TestSeat_GridIsACopy(t *testing.T) {
	// Sprint 3: a bomb destroys a wall on the arena goroutine. A seat that
	// joined earlier keeps the map it got, and nothing is shared between them.
	a := newTestArena(t)
	seat := seatOf(a, join(t, a))
	want := seat.Grid()

	a.round.Grid.Tiles[0] = game.Empty // the corner was a hard wall

	require.Equal(t, want, seat.Grid())
}

func TestSeat_PushGoesIntoTheSlotsRing(t *testing.T) {
	a := newTestArena(t)
	join(t, a)
	seat := seatOf(a, join(t, a))
	c := game.Command{Seq: 4, Dir: game.Down}

	ok := seat.Push(c)

	require.True(t, ok)
	require.Equal(t, 1, a.inputs[1].len())
	a.tick()
	require.Equal(t, c, a.held[1], "the arena consumed it for slot 1")
}

func TestSeat_PushIntoAFullRing(t *testing.T) {
	// The reader learns that the client sends faster than one command per tick.
	a := newTestArena(t)
	seat := seatOf(a, join(t, a))
	for seq := range uint32(inputRingSize) {
		require.True(t, seat.Push(game.Command{Seq: seq + 1}))
	}

	require.False(t, seat.Push(game.Command{Seq: inputRingSize + 1}))
}

func TestSeat_ReadyAndTakeGiveTheSlotsSnapshots(t *testing.T) {
	a := newTestArena(t)
	seat := seatOf(a, join(t, a))
	require.True(t, seat.Push(game.Command{Seq: 7, Dir: game.Right}))

	tickN(a, 2)

	select {
	case <-seat.Ready():
	default:
		t.Fatal("Ready has no wake-up after a snapshot")
	}
	frame, ok := seat.Take(nil)
	require.True(t, ok)
	msg := decodeTaken(t, frame)
	require.Equal(t, uint32(2), msg.Tick)
	require.Equal(t, uint32(7), msg.AckSeq)
}

func TestSeat_TakeWithNothingPending(t *testing.T) {
	a := newTestArena(t)
	seat := seatOf(a, join(t, a))
	dst := make([]byte, 0, 64)

	got, ok := seat.Take(dst)

	require.False(t, ok)
	require.Equal(t, cap(dst), cap(got), "Take hands dst back")
}

func TestSeat_LeaveFreesTheSlot(t *testing.T) {
	a := newTestArena(t)
	seat := seatOf(a, join(t, a))

	seat.Leave()
	handleNext(t, a)

	require.False(t, a.round.Joined[0])
	require.Nil(t, a.outboxes[0])
}

func TestSeat_SecondLeaveDoesNotKickTheNextPlayer(t *testing.T) {
	// The connection leaves twice (a double cleanup), and in between another
	// player got the same slot.
	a := newTestArena(t)
	old := seatOf(a, join(t, a))
	old.Leave()
	handleNext(t, a)
	next := seatOf(a, join(t, a))
	require.Equal(t, 0, next.slot)

	old.Leave()
	handleNext(t, a)

	require.True(t, a.round.Joined[0], "the next player is still in")
	require.Same(t, next.out, a.outboxes[0])
}
