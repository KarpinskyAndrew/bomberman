package game

// MaxPlayers is the number of player slots in an arena.
const MaxPlayers = 4

// Command is one player's input for one tick (the protocol's CMD).
type Command struct {
	Seq  uint32 // the client's sequence number; reported back as ackSeq (sprint 6 prediction)
	Dir  Dir    // the direction held this tick, DirNone if none
	Bomb bool   // bomb pressed this tick; ignored until sprint 3
}

// Round is the state of one round. All arrays are fixed-size, so Step
// never allocates.
type Round struct {
	Tick    uint32
	Grid    Grid
	Players [MaxPlayers]Player
	Joined  [MaxPlayers]bool // which slots have a player
}

// NewRound starts a round on grid g with no players.
func NewRound(g Grid) *Round {
	var round Round
	round.Grid = g

	return &round
}

// Join puts a player into slot, standing on that slot's spawn corner.
func (r *Round) Join(slot int) {
	spawnPoint := SpawnPoint(r.Grid.Size, slot)
	r.Players[slot] = Player{Pos: spawnPoint}
	r.Joined[slot] = true
}

// Leave empties slot: the player is removed completely, so no stale state
// is left behind for snapshots, fire or pickups to find.
func (r *Round) Leave(slot int) {
	r.Players[slot] = Player{}
	r.Joined[slot] = false
}

// Step advances the round by one tick: commands are applied in slot order (S&N §3.2).
func (r *Round) Step(cmds *[MaxPlayers]Command) {
	for slot := range MaxPlayers {
		if r.Joined[slot] {
			stepMovement(&r.Grid, &r.Players[slot], cmds[slot].Dir)
		}
	}
	r.Tick++
}
