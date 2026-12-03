package arena

import (
	"github.com/KarpinskyAndrew/bomberman/server/internal/game"
	"github.com/KarpinskyAndrew/bomberman/server/internal/proto"
)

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
// inputs, which connection readers push into concurrently.
type Arena struct {
	round  *game.Round
	inputs [game.MaxPlayers]inputRing
	held   [game.MaxPlayers]game.Command // the last command consumed per slot; Seq is the ackSeq
	snap   proto.Tick                    // reused for every snapshot
	frame  []byte                        // the last encoded TICK, ackSeq 0; reused, so readers must copy
}

// New returns an arena on grid g with no players.
func New(g game.Grid) *Arena {
	return &Arena{
		round: game.NewRound(g),
		snap:  proto.Tick{Players: make([]proto.PlayerSnap, 0, game.MaxPlayers)},
		frame: make([]byte, 0, proto.MaxTickSize),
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
// then one simulation step.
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
	}
}
