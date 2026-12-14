package arena

import (
	"testing"

	"github.com/KarpinskyAndrew/bomberman/server/internal/game"
	"github.com/KarpinskyAndrew/bomberman/server/internal/proto"
	"github.com/stretchr/testify/require"
)

// testFrame returns a valid encoded TICK for tick n with ackSeq 0, the way
// the arena encodes it.
func testFrame(n uint32) []byte {
	return proto.AppendTick(nil, &proto.Tick{
		Tick: n,
		Players: []proto.PlayerSnap{
			{Slot: 0, X: 1, Y: 1, Dir: game.DirNone, HP: 3, Range: 2, BombCap: 1, Flags: 0x01},
		},
	})
}

// decodeTaken decodes a frame returned by take, as the client would.
func decodeTaken(t *testing.T, frame []byte) proto.Tick {
	t.Helper()
	var got proto.Tick
	require.NoError(t, proto.DecodeTick(frame, &got))
	return got
}

func TestOutbox_NewIsEmpty(t *testing.T) {
	o := newOutbox()

	_, ok := o.take(nil)

	require.False(t, ok)
	require.Empty(t, o.ready, "no signal before the first put")
}

func TestOutbox_PutThenTake(t *testing.T) {
	o := newOutbox()

	o.put(testFrame(2), 7)

	require.Len(t, o.ready, 1, "put wakes the writer")
	got, ok := o.take(nil)
	require.True(t, ok)
	msg := decodeTaken(t, got)
	require.Equal(t, uint32(2), msg.Tick)
	require.Equal(t, uint32(7), msg.AckSeq)
}

func TestOutbox_PutDoesNotChangeTheSourceFrame(t *testing.T) {
	// The arena puts the same a.frame into every outbox, each with another
	// ackSeq. Patching it in place would send one player's ackSeq to the others.
	o := newOutbox()
	frame := testFrame(2)
	want := append([]byte(nil), frame...)

	o.put(frame, 7)

	require.Equal(t, want, frame)
}

func TestOutbox_KeepsOnlyTheNewestFrame(t *testing.T) {
	// The writer was too slow for one snapshot: it gets the newest one only,
	// and only one wake-up for both puts.
	o := newOutbox()

	o.put(testFrame(2), 1)
	o.put(testFrame(4), 2)

	require.Len(t, o.ready, 1)
	got, ok := o.take(nil)
	require.True(t, ok)
	msg := decodeTaken(t, got)
	require.Equal(t, uint32(4), msg.Tick)
	require.Equal(t, uint32(2), msg.AckSeq)
}

func TestOutbox_SecondTakeIsEmpty(t *testing.T) {
	// A writer that wakes up after it already took the frame (the signal of a
	// put it had already served) finds nothing and goes back to sleep.
	o := newOutbox()
	o.put(testFrame(2), 1)
	_, ok := o.take(nil)
	require.True(t, ok)

	_, ok = o.take(nil)

	require.False(t, ok)
}

func TestOutbox_PutStoresACopy(t *testing.T) {
	// The arena overwrites a.frame on the next snapshot, possibly before the
	// writer takes this one.
	o := newOutbox()
	frame := testFrame(2)
	o.put(frame, 1)

	copy(frame, testFrame(4))

	got, ok := o.take(nil)
	require.True(t, ok)
	require.Equal(t, uint32(2), decodeTaken(t, got).Tick)
}

func TestOutbox_TakeReturnsACopy(t *testing.T) {
	// The writer sends its frame outside the lock, so the next put must not
	// change a frame that was already taken.
	o := newOutbox()
	o.put(testFrame(2), 1)
	got, ok := o.take(nil)
	require.True(t, ok)

	o.put(testFrame(4), 2)

	msg := decodeTaken(t, got)
	require.Equal(t, uint32(2), msg.Tick)
	require.Equal(t, uint32(1), msg.AckSeq)
}

func TestOutbox_TakeReusesDst(t *testing.T) {
	// The writer keeps one buffer for its whole life instead of allocating
	// a frame 30 times a second.
	o := newOutbox()
	o.put(testFrame(2), 1)
	dst := make([]byte, 0, proto.MaxTickSize)

	got, ok := o.take(dst)

	require.True(t, ok)
	require.NotEmpty(t, got)
	require.Same(t, &dst[:1][0], &got[0], "take must write into dst's array")
}

func TestOutbox_EmptyTakeKeepsDst(t *testing.T) {
	// The writer does buf, ok = o.take(buf). Waking up to an empty slot must
	// not throw its buffer away, or the next take allocates a new one.
	o := newOutbox()
	dst := make([]byte, 0, proto.MaxTickSize)

	got, ok := o.take(dst)

	require.False(t, ok)
	require.Equal(t, cap(dst), cap(got), "take must hand dst back")
}

func TestOutbox_PutNeverBlocks(t *testing.T) {
	// Nobody takes: the writer is stuck on a slow socket. If put blocked, this
	// test would hang until go test's timeout instead of failing.
	o := newOutbox()
	frame := testFrame(2)

	for seq := range uint32(100) {
		o.put(frame, seq)
	}

	require.Len(t, o.ready, 1)
	got, ok := o.take(nil)
	require.True(t, ok)
	require.Equal(t, uint32(99), decodeTaken(t, got).AckSeq)
}

func TestOutbox_DoesNotAllocate(t *testing.T) {
	// put runs 30 times a second for every player, take as often in the writer.
	o := newOutbox()
	frame := testFrame(2)
	dst := make([]byte, 0, proto.MaxTickSize)
	seq := uint32(0)

	allocs := testing.AllocsPerRun(1000, func() {
		seq++
		o.put(frame, seq)
		select { // the writer wakes up; non-blocking, so a broken put fails instead of hanging
		case <-o.ready:
		default:
		}
		dst, _ = o.take(dst)
	})

	require.Zero(t, allocs)
}
