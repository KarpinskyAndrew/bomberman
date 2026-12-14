package arena

import (
	"math"
	"runtime"
	"testing"

	"github.com/KarpinskyAndrew/bomberman/server/internal/game"
	"github.com/stretchr/testify/require"
)

// cmd returns a command told apart by its seq. seq is never 0 in the
// tests, so a command can never be mistaken for the zero value a broken pop
// returns.
func cmd(seq uint32) game.Command {
	return game.Command{Seq: seq, Dir: game.Dir(seq % 5), Bomb: seq%2 == 0}
}

// requirePops pops one command per seq in want, checks each, then checks
// that the ring is empty.
func requirePops(t *testing.T, r *inputRing, want ...uint32) {
	t.Helper()
	for _, seq := range want {
		got, ok := r.pop()
		require.True(t, ok, "pop for seq %d: ring empty too early", seq)
		require.Equal(t, cmd(seq), got)
	}
	_, ok := r.pop()
	require.False(t, ok, "ring not empty after %d pops", len(want))
	require.Zero(t, r.len())
}

func TestInputRing_Empty(t *testing.T) {
	var ring inputRing

	_, ok := ring.pop()

	require.False(t, ok)
	require.Zero(t, ring.len())
}

func TestInputRing_FIFO(t *testing.T) {
	var ring inputRing

	cmd1 := game.Command{Seq: 10, Dir: game.Down, Bomb: false}
	cmd2 := game.Command{Seq: 1, Dir: game.Up, Bomb: true}
	cmd3 := game.Command{Seq: 2, Dir: game.Up, Bomb: false}

	require.True(t, ring.push(cmd1))
	require.True(t, ring.push(cmd2))
	require.True(t, ring.push(cmd3))

	output1, ok1 := ring.pop()
	require.True(t, ok1)
	require.Equal(t, cmd1, output1)

	output2, ok2 := ring.pop()
	require.True(t, ok2)
	require.Equal(t, cmd2, output2)

	output3, ok3 := ring.pop()
	require.True(t, ok3)
	require.Equal(t, cmd3, output3)

	_, ok4 := ring.pop()
	require.False(t, ok4)
}

func TestInputRing_FullDropsTheNewest(t *testing.T) {
	var ring inputRing
	for i := range uint32(inputRingSize) {
		require.True(t, ring.push(cmd(i+1)), "push %d of %d", i+1, inputRingSize)
	}

	ok := ring.push(cmd(99))

	require.False(t, ok, "push into a full ring")
	require.Equal(t, inputRingSize, ring.len())
	// The oldest 8 survive: 99 was dropped, not written over the oldest.
	requirePops(t, &ring, 1, 2, 3, 4, 5, 6, 7, 8)
}

func TestInputRing_WrapsAroundTheArray(t *testing.T) {
	// 20 rounds of 3 send 60 commands through 8 slots, so every slot is
	// reused several times and the rounds start at different slots.
	var ring inputRing
	seq := uint32(1)
	for round := range 20 {
		for i := range uint32(3) {
			require.True(t, ring.push(cmd(seq+i)), "round %d", round)
		}
		requirePops(t, &ring, seq, seq+1, seq+2)
		seq += 3
	}
}

func TestInputRing_WrapsAroundTheCounters(t *testing.T) {
	// The counters overflow after 2^32 commands. Start just below the
	// limit, so head and tail wrap to 0 in the middle of the 5 commands.
	var ring inputRing
	ring.head.Store(math.MaxUint32 - 2)
	ring.tail.Store(math.MaxUint32 - 2)

	for i := range uint32(5) {
		require.True(t, ring.push(cmd(i+1)))
	}

	require.Equal(t, 5, ring.len())
	require.Less(t, ring.tail.Load(), ring.head.Load()) // after the overflow the head will be close to 0

	requirePops(t, &ring, 1, 2, 3, 4, 5)
}

func TestInputRing_DoesNotAllocate(t *testing.T) {
	// The reader pushes and the arena pops 60 times a second per player.
	var ring inputRing

	allocs := testing.AllocsPerRun(1000, func() {
		ring.push(cmd(1))
		ring.pop()
	})

	require.Zero(t, allocs)
}

func TestInputRing_ConcurrentPushPop(t *testing.T) {
	// One producer and one consumer, like the reader and the arena.
	// Many commands, so the two goroutines really overlap.

	const n = 100000
	var ring inputRing

	done := make(chan struct{}) // closed when the producer has pushed everything
	go func() {
		defer close(done)
		for seq := uint32(1); seq <= n; {
			if ring.push(cmd(seq)) {
				seq++
			} else {
				runtime.Gosched() // ring full: let the consumer run, then retry
			}
		}
	}()

	for want := uint32(1); want <= n; {
		got, ok := ring.pop()
		if !ok {
			runtime.Gosched() // ring empty: let the producer run
			continue
		}
		if got != cmd(want) { // require from this goroutine only, never from the producer
			t.Fatalf("pop %d: got seq %d", want, got.Seq)
		}
		want++
	}
	<-done
}
