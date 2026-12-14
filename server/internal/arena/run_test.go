package arena

import (
	"context"
	"testing"
	"time"

	"github.com/KarpinskyAndrew/bomberman/server/internal/game"
	"github.com/stretchr/testify/require"
)

// testStart is a fixed schedule start. time.Date has no monotonic clock
// reading, so the results depend only on the arithmetic.
var testStart = time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)

func TestTickDue(t *testing.T) {
	// Offsets written out in nanoseconds, not computed with the same formula
	// as tickDue: a shared mistake would pass.
	tests := []struct {
		name string
		n    int64
		want time.Duration
	}{
		{"tick 0 is the start", 0, 0},
		{"tick 1", 1, 16_666_666 * time.Nanosecond},
		{"tick 2 is not 2 × tick 1", 2, 33_333_333 * time.Nanosecond},
		{"tick 3", 3, 50 * time.Millisecond},
		{"tick 60 is exactly one second", 60, time.Second},
		{"tick 61", 61, time.Second + 16_666_666*time.Nanosecond},
		{"one hour of ticks is exactly one hour", 60 * 60 * 60, time.Hour},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tickDue(testStart, tt.n)

			require.Equal(t, tt.want, got.Sub(testStart))
		})
	}
}

func TestTickDue_NoDrift(t *testing.T) {
	// The naive schedule adds time.Second/60 (16_666_666 ns) every tick and
	// is 40 ns short after one second, 144 µs after an hour.
	naive := testStart
	for range 60 {
		naive = naive.Add(time.Second / ticksPerSecond)
	}
	require.Equal(t, 999_999_960*time.Nanosecond, naive.Sub(testStart), "the drift this avoids")

	require.Equal(t, time.Second, tickDue(testStart, 60).Sub(testStart))
}

func TestTooFarBehind(t *testing.T) {
	due := testStart
	tests := []struct {
		name string
		now  time.Time
		want bool
	}{
		{"before the tick is due", due.Add(-time.Millisecond), false},
		{"exactly on time", due, false},
		{"one tick late: catch up", due.Add(16_666_666 * time.Nanosecond), false},
		{"exactly 5 ticks late: still catch up", due.Add(83_333_333 * time.Nanosecond), false},
		{"just over 5 ticks late: reset", due.Add(83_333_334 * time.Nanosecond), true},
		{"a whole second late: reset", due.Add(time.Second), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, tooFarBehind(tt.now, due))
		})
	}
}

func TestRun_ReturnsWhenCtxIsCancelled(t *testing.T) {

	a := newTestArena(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go a.Run(ctx)

	select {
	case <-a.done:
		t.Fatal("Run returned before cancel")
	case <-time.After(50 * time.Millisecond):
		//still running: good
	}

	cancel()

	select {
	case <-a.done:
	case <-time.After(time.Second):
		t.Fatal("Run did not return after cancel")
	}
}

// startRun runs a on its own goroutine, as the gameserver will, and stops it
// when the test ends, so no Run goroutine outlives its test.
func startRun(t *testing.T, a *Arena) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	go a.Run(ctx)
	t.Cleanup(func() {
		cancel()
		<-a.done
	})
}

// joinAnswer is what one Join call returned.
type joinAnswer struct {
	seat *Seat
	err  error
}

// joinAsync calls Join on a new goroutine, the way a connection will, so the
// test can act while Join waits.
func joinAsync(ctx context.Context, a *Arena) <-chan joinAnswer {
	answer := make(chan joinAnswer, 1) // buffer 1: the goroutine never blocks, even after a failed test
	go func() {
		seat, err := a.Join(ctx)
		answer <- joinAnswer{seat: seat, err: err}
	}()
	return answer
}

// waitJoin waits for a joinAsync answer. A Join that hangs fails the test
// after 1 s instead of hanging go test for 10 minutes.
func waitJoin(t *testing.T, answer <-chan joinAnswer) joinAnswer {
	t.Helper()
	select {
	case ans := <-answer:
		return ans
	case <-time.After(time.Second):
		t.Fatal("Join did not return")
		return joinAnswer{}
	}
}

func TestJoin_PlayerGetsSnapshots(t *testing.T) {
	// The whole path through Run: Join, a command in the ring, ticks, a
	// snapshot in the outbox that acknowledges the command.
	a := newTestArena(t)
	grid := a.round.Grid // read before Run: from then on round belongs to the arena goroutine
	startRun(t, a)

	ans := waitJoin(t, joinAsync(context.Background(), a))

	require.NoError(t, ans.err)
	require.NotNil(t, ans.seat)
	require.Equal(t, 0, ans.seat.Slot())
	require.Equal(t, grid, ans.seat.Grid(), "the seat carries the arena's map")
	require.True(t, ans.seat.Push(game.Command{Seq: 3, Dir: game.Right}))

	deadline := time.After(time.Second) // 60 ticks; a snapshot comes every 2nd
	for {
		select {
		case <-ans.seat.Ready():
			frame, ok := ans.seat.Take(nil)
			if !ok {
				continue // a wake-up for a frame already taken
			}
			msg := decodeTaken(t, frame)
			if msg.AckSeq != 3 {
				continue // a snapshot from before the arena consumed the command
			}
			require.Len(t, msg.Players, 1)
			require.Equal(t, game.Right, msg.Players[0].Dir)
			return
		case <-deadline:
			t.Fatal("no snapshot with ackSeq 3 within 1 s")
		}
	}
}

func TestJoin_EachPlayerGetsTheirOwnSlot(t *testing.T) {
	a := newTestArena(t)
	startRun(t, a)

	first := waitJoin(t, joinAsync(context.Background(), a))
	second := waitJoin(t, joinAsync(context.Background(), a))

	require.NoError(t, first.err)
	require.NoError(t, second.err)
	require.NotNil(t, first.seat)
	require.NotNil(t, second.seat)
	require.Equal(t, 0, first.seat.Slot())
	require.Equal(t, 1, second.seat.Slot())
	require.NotSame(t, first.seat.out, second.seat.out)
}

func TestJoin_FullArena(t *testing.T) {
	a := newTestArena(t)
	startRun(t, a)
	for range game.MaxPlayers {
		require.NoError(t, waitJoin(t, joinAsync(context.Background(), a)).err)
	}

	ans := waitJoin(t, joinAsync(context.Background(), a))

	require.ErrorIs(t, ans.err, errArenaFull)
	require.Nil(t, ans.seat)
}

func TestJoin_AfterRunStopped(t *testing.T) {
	// Nobody reads a.control anymore. The control buffer still has room, so
	// the send may succeed: Join must then not wait for a reply that never comes.
	a := newTestArena(t)
	ctx, cancel := context.WithCancel(context.Background())
	go a.Run(ctx)
	cancel()
	<-a.done

	ans := waitJoin(t, joinAsync(context.Background(), a))

	require.ErrorIs(t, ans.err, errArenaStopped)
}

func TestJoin_GivesUpBeforeSendingWhenCtxIsCancelled(t *testing.T) {
	// No Run, and the control buffer is full: the send can't happen. A
	// cancelled ctx lets the caller give up, and no slot is taken.
	a := newTestArena(t)
	for range cap(a.control) {
		a.control <- leaveRequest{slot: 3}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	ans := waitJoin(t, joinAsync(ctx, a))

	require.ErrorIs(t, ans.err, context.Canceled)
	require.Len(t, a.control, cap(a.control), "the request was not sent")
}

func TestSeatLeave_FreesTheSlot(t *testing.T) {
	// No sleep needed: the test sends the leave and then the join into the
	// same channel, and a channel is FIFO, so Run always sees the leave first.
	a := newTestArena(t)
	startRun(t, a)
	first := waitJoin(t, joinAsync(context.Background(), a))
	require.NoError(t, first.err)
	require.NoError(t, waitJoin(t, joinAsync(context.Background(), a)).err)
	require.NotNil(t, first.seat)

	first.seat.Leave()
	ans := waitJoin(t, joinAsync(context.Background(), a))

	require.NoError(t, ans.err)
	require.NotNil(t, ans.seat)
	require.Equal(t, 0, ans.seat.Slot(), "the slot Leave freed")
}

func TestSeatLeave_ReturnsWhenRunHasStopped(t *testing.T) {
	// Nobody reads a.control anymore and its buffer is full, so the send can
	// never happen: only a.done lets Leave return. With room in the buffer
	// the send would succeed, and this test would pass without a.done.
	a := newTestArena(t)
	seat := seatOf(a, join(t, a)) // joined by hand before Run starts
	ctx, cancel := context.WithCancel(context.Background())
	go a.Run(ctx)
	cancel()
	<-a.done
	for range cap(a.control) {
		a.control <- leaveRequest{slot: 3}
	}

	returned := make(chan struct{})
	go func() {
		seat.Leave()
		close(returned)
	}()

	select {
	case <-returned:
	case <-time.After(time.Second):
		t.Fatal("Leave did not return after Run stopped")
	}
}

func TestJoin_WaitsForTheReplyOnceSent(t *testing.T) {
	// The slot-leak rule: once the request is in a.control, the arena will
	// take a slot, so Join must wait for the answer even if ctx is cancelled.
	// No Run here: the test plays the arena and answers by hand.
	a := newTestArena(t)
	ctx, cancel := context.WithCancel(context.Background())
	answer := joinAsync(ctx, a)
	require.Eventually(t, func() bool { return len(a.control) == 1 },
		time.Second, time.Millisecond, "Join did not send its request")

	cancel() // the client hangs up while Join waits for the reply
	a.handleControl(<-a.control)

	ans := waitJoin(t, answer)
	require.NoError(t, ans.err)
	require.NotNil(t, ans.seat)
	require.Equal(t, 0, ans.seat.Slot())
	require.Same(t, a.outboxes[0], ans.seat.out)
}
