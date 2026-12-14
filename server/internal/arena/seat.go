package arena

import "github.com/KarpinskyAndrew/bomberman/server/internal/game"

// Seat is one player's place in an arena, returned by Join.
type Seat struct {
	slot   int
	inputs *inputRing
	out    *outbox
	grid   game.Grid
	arena  *Arena
}

// Grid returns the arena's map as it was when the player joined. It is the
// seat's own copy, so the connection may read it while the arena runs.
func (s *Seat) Grid() game.Grid {
	return s.grid
}

// Slot returns the player's slot, 0 to game.MaxPlayers-1.
func (s *Seat) Slot() int {
	return s.slot
}

// Push adds c to the player's input ring; false means the ring was full and
// c was dropped.
func (s *Seat) Push(c game.Command) bool {
	return s.inputs.push(c)
}

// Ready wakes the writer when a new frame may be waiting in Take.
func (s *Seat) Ready() <-chan struct{} {
	return s.out.ready
}

// Take copies the newest frame into dst[:0]; ok is false when nothing is
// pending.
func (s *Seat) Take(dst []byte) (out []byte, ok bool) {
	return s.out.take(dst)
}

// Leave frees the seat's slot. Call it after the connection's reader has
// stopped pushing into the ring. It does not wait for the arena to handle it.
func (s *Seat) Leave() {
	select {
	case s.arena.control <- leaveRequest{slot: s.slot, out: s.out}:
	case <-s.arena.done: // arena stopped: nothing left to leave
	}
}
