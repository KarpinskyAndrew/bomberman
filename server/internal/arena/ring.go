package arena

import (
	"sync/atomic"

	"github.com/KarpinskyAndrew/bomberman/server/internal/game"
)

// inputRingSize must be a power of two: the head and tail counters wrap at
// 2^32, and only a power of two keeps n % inputRingSize continuous across that wrap.
const inputRingSize = 8

// inputRingMask turns a counter into a slot index: n & inputRingMask equals
// n % inputRingSize because inputRingSize is a power of two.
const inputRingMask = inputRingSize - 1

// inputRing holds one player's commands until the arena consumes them, oldest first.
type inputRing struct {
	buf  [inputRingSize]game.Command
	head atomic.Uint32 // how many commands were ever popped
	tail atomic.Uint32 // how many commands were ever pushed
}

// push adds c at the end. It returns false and drops c when the ring is full:
// a client sending faster than one command per tick loses the extra ones (S&N §6.2).
func (r *inputRing) push(c game.Command) bool {
	h := r.head.Load()
	t := r.tail.Load()

	if t-h == inputRingSize {
		return false
	}
	r.buf[t&inputRingMask] = c
	r.tail.Store(t + 1)

	return true
}

// pop removes and returns the oldest command; ok is false when the ring is empty.
func (r *inputRing) pop() (c game.Command, ok bool) {
	h := r.head.Load()
	t := r.tail.Load()

	if t-h == 0 {
		return game.Command{}, false
	}
	c = r.buf[h&inputRingMask]
	r.head.Store(h + 1)

	return c, true
}

// len returns how many commands are waiting. tail-head stays correct after
// either counter wraps, because uint32 subtraction wraps too.
func (r *inputRing) len() int {
	return int(r.tail.Load() - r.head.Load())
}
