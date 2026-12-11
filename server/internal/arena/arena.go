package arena

import (
	"errors"
	"fmt"

	"github.com/KarpinskyAndrew/bomberman/server/internal/game"
	"github.com/KarpinskyAndrew/bomberman/server/internal/proto"
)

// errArenaFull is the join answer when every slot is taken.
var errArenaFull = errors.New("arena: full")

// v0 placeholders for player fields the simulation doesn't track yet
// (PROTOCOL.md §3.1). Each moves into game.Player in a later sprint.
const (
	v0HP          = 3
	v0Range       = 2
	v0BombCap     = 1
	v0BombsActive = 0
	v0Flags       = 0x01 // alive
)

// Arena is one running arena. Only its own goroutine touches it, except
// inputs, which connection readers push into concurrently, and the outboxes,
// which connection writers take from.
type Arena struct {
	round    *game.Round
	inputs   [game.MaxPlayers]inputRing
	outboxes [game.MaxPlayers]*outbox      // one per joined slot, new on every join; nil when the slot is free
	held     [game.MaxPlayers]game.Command // the last command consumed per slot; Seq is the ackSeq
	snap     proto.Tick                    // reused for every snapshot
	frame    []byte                        // the last encoded TICK, ackSeq 0; reused, so readers must copy
	control  chan any                      // joinRequest and leaveRequest; read only by the arena goroutine
	done     chan struct{}                 // closed when Run returns
}

// joinRequest asks the arena for a free slot. reply must have a buffer of 1,
// so the arena never blocks on a requester that has gone away.
type joinRequest struct {
	reply chan joinResult
}

// joinResult answers a joinRequest: the slot, its input ring, its outbox and a
// copy of the map, or err.
type joinResult struct {
	grid   game.Grid // copied on the arena goroutine, so the reader owns its copy
	slot   int
	inputs *inputRing
	out    *outbox
	err    error
}

// leaveRequest frees slot. The connection sends it only after its reader
// has stopped pushing into the slot's ring.
type leaveRequest struct {
	slot int
	out  *outbox // the leaving seat's outbox: the arena frees slot only if it still has this one
}

// New returns an arena on grid g with no players.
func New(g game.Grid) *Arena {
	return &Arena{
		round:   game.NewRound(g),
		snap:    proto.Tick{Players: make([]proto.PlayerSnap, 0, game.MaxPlayers)},
		frame:   make([]byte, 0, proto.MaxTickSize),
		control: make(chan any, 8),
		done:    make(chan struct{}),
	}
}

// encodeSnapshot fills a.snap from the round (joined slots only, with the v0
// placeholders from PROTOCOL.md §3.1) and encodes it into a.frame with ackSeq 0.
func (a *Arena) encodeSnapshot() {
	a.snap.Tick = a.round.Tick
	a.snap.Players = a.snap.Players[:0]
	for slot := range game.MaxPlayers {
		if !a.round.Joined[slot] {
			continue
		}
		p := a.round.Players[slot]
		a.snap.Players = append(a.snap.Players, proto.PlayerSnap{
			Slot:        uint8(slot),
			X:           uint8(p.Pos.X),
			Y:           uint8(p.Pos.Y),
			Dir:         p.Dir,
			Progress:    uint8(p.Progress),
			HP:          v0HP,
			Range:       v0Range,
			BombCap:     v0BombCap,
			BombsActive: v0BombsActive,
			Flags:       v0Flags,
		})
	}

	a.frame = proto.AppendTick(a.frame[:0], &a.snap)
}

// tick advances the arena by one tick: at most one command per joined player
// from its ring (an empty ring repeats the held direction without the bomb),
// then one simulation step. Every 2nd tick it encodes a snapshot once and puts
// it into each joined player's outbox with that player's ackSeq.
func (a *Arena) tick() {
	for slot := range game.MaxPlayers {
		if !a.round.Joined[slot] {
			continue
		}
		c, ok := a.inputs[slot].pop()
		if ok {
			a.held[slot] = c
		} else {
			a.held[slot].Bomb = false
		}
	}
	a.round.Step(&a.held)
	if a.round.Tick%2 == 0 {
		a.encodeSnapshot()
		for slot := range game.MaxPlayers {
			if a.round.Joined[slot] {
				a.outboxes[slot].put(a.frame, a.held[slot].Seq)
			}
		}
	}
}

// join takes the lowest free slot and returns it with its input ring and a
// new outbox, or errArenaFull when every slot is taken.
func (a *Arena) join() joinResult {
	for slot := range game.MaxPlayers {
		if a.round.Joined[slot] {
			continue
		}
		a.round.Join(slot)
		a.outboxes[slot] = newOutbox()
		return joinResult{slot: slot, inputs: &a.inputs[slot], out: a.outboxes[slot], grid: a.round.Grid}
	}

	return joinResult{err: errArenaFull}
}

// leave frees slot and resets everything the next player in it would
// otherwise inherit: the held command (ackSeq, direction) and the ring.
func (a *Arena) leave(slot int) {
	a.round.Leave(slot)
	a.held[slot] = game.Command{}
	// Reset the whole ring. Safe only because the old reader has stopped
	// pushing (see leaveRequest); the next reader gets the ring through the
	// join reply, after this write.
	a.inputs[slot] = inputRing{}
	// Drop the outbox instead of resetting it: the old writer may still hold
	// it, and the next join makes a new one, so it never sees the next player's frames.
	a.outboxes[slot] = nil
}

// handleControl runs one control message on the arena goroutine.
func (a *Arena) handleControl(msg any) {
	switch msg := msg.(type) {
	case joinRequest:
		msg.reply <- a.join()
	case leaveRequest:
		if a.outboxes[msg.slot] == msg.out {
			a.leave(msg.slot)
		}
	default:
		panic(fmt.Sprintf("arena: unknown control message %T", msg))
	}
}
