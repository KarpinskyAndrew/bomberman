package arena

import (
	"sync"

	"github.com/KarpinskyAndrew/bomberman/server/internal/proto"
)

// outbox hands the newest TICK frame from the arena to one connection's
// writer. It holds one frame, not a queue: a put replaces a frame the writer
// hasn't taken yet, so a slow client skips stale snapshots (S&N §3.4).
type outbox struct {
	mu      sync.Mutex
	frame   []byte        // newest frame with this player's ackSeq; cap proto.MaxTickSize
	pending bool          // frame was put and not taken yet
	ready   chan struct{} // buffer 1: "the slot may have something"
}

// newOutbox returns an empty outbox.
func newOutbox() *outbox {
	var o outbox
	o.ready = make(chan struct{}, 1)
	o.frame = make([]byte, 0, proto.MaxTickSize)
	return &o
}

// put stores a copy of frame with ackSeq patched in, replacing any frame not
// taken yet, and wakes the writer. It never blocks. frame itself is not
// changed: the arena puts the same frame into every outbox.
func (o *outbox) put(frame []byte, ackSeq uint32) {
	o.mu.Lock()
	defer o.mu.Unlock()

	o.pending = true
	o.frame = append(o.frame[:0], frame...)
	proto.PutTickAckSeq(o.frame, ackSeq)

	// Non-blocking: the buffer of 1 holds at most one wake-up, however many
	// puts happen before the writer takes. Sending under the lock is safe
	// because the send never waits.
	select {
	case o.ready <- struct{}{}: // channel was empty: the writer gets one wake-up
	default: // a wake-up is already waiting; it covers this put too
	}
}

// take copies the pending frame into dst[:0] and returns it; ok is false when
// nothing is pending. The writer calls it after a signal on ready.
// It may find nothing: a wake-up can belong to a put whose frame an earlier
// take already copied. dst is handed back either way, so the writer keeps its
// buffer. The lock is held only for the copy, never while the writer sends.
func (o *outbox) take(dst []byte) (out []byte, ok bool) {
	o.mu.Lock()
	defer o.mu.Unlock()

	if !o.pending {
		return dst[:0], false
	}

	out = append(dst[:0], o.frame...)
	o.pending = false

	return out, true
}
