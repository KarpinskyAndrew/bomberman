package arena

import (
	"context"
	"errors"
	"time"
)

// errArenaStopped is the Join answer when Run has returned.
var errArenaStopped = errors.New("arena: stopped")

// ticksPerSecond is the simulation rate (S&N §3.3).
const ticksPerSecond = 60

// maxLag is how far Run may fall behind its schedule and still catch up with
// quick ticks: 5 ticks.
const maxLag = 5 * time.Second / ticksPerSecond

// tickDue returns when tick n of a schedule that started at start is due.
func tickDue(start time.Time, n int64) time.Time {
	return start.Add((time.Duration(n) * time.Second) / ticksPerSecond)
}

// tooFarBehind reports whether now is more than maxLag past due, the time
// the current tick was due.
func tooFarBehind(now, due time.Time) bool {
	return now.Sub(due) > maxLag
}

// Run ticks the arena at 60 Hz on an absolute schedule and handles join and
// leave requests between ticks, until ctx is cancelled. It closes a.done when
// it returns. Call it once, on its own goroutine.
func (a *Arena) Run(ctx context.Context) {
	defer close(a.done)

	start := time.Now()
	var n int64 // ticks run since start
	timer := time.NewTimer(time.Until(tickDue(start, 1)))
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case msg := <-a.control:
			a.handleControl(msg) // the timer keeps running toward the same due time
		case <-timer.C:
			a.tick()
			n++
			now := time.Now()
			if tooFarBehind(now, tickDue(start, n)) { // (6) the tick just run was due long ago
				start, n = now, 0 // new schedule; the overrun metric comes with OTel later
			}
			timer.Reset(tickDue(start, n+1).Sub(now)) // (5) negative = fire at once = catch up
		}
	}
}

// Join asks the arena for a free slot and returns the player's Seat.
func (a *Arena) Join(ctx context.Context) (*Seat, error) {
	reply := make(chan joinResult, 1) // buffer 1: the arena never blocks on the answer

	// 1. Send the request. Giving up here is safe: no slot was taken.
	select {
	case a.control <- joinRequest{reply: reply}:
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-a.done:
		return nil, errArenaStopped
	}

	// 2. Wait for the answer. No ctx here: the arena will take a slot for this
	// request, and giving up now would leave it taken by nobody.
	select {
	case res := <-reply:
		if res.err == nil {
			return &Seat{
				slot: res.slot, inputs: res.inputs, out: res.out, grid: res.grid, arena: a}, nil
		}
		return nil, res.err
	case <-a.done:
		return nil, errArenaStopped
	}
}
