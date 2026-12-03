package arena

import "github.com/KarpinskyAndrew/bomberman/server/internal/game"

// Arena is one running arena. Only its own goroutine touches it, except
// inputs, which connection readers push into concurrently.
type Arena struct {
	round  *game.Round
	inputs [game.MaxPlayers]inputRing
	held   [game.MaxPlayers]game.Command // the last command consumed per slot; Seq is the ackSeq
}

// New returns an arena on grid g with no players.
func New(g game.Grid) *Arena {
	return &Arena{round: game.NewRound(g)}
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
}
