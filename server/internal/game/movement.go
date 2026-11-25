package game

// Dir is a movement direction. The values match the protocol's CMD bits 0–2.
type Dir uint8

const (
	DirNone Dir = iota
	Up
	Down
	Left
	Right
)

// TicksPerTile is how many ticks one step from tile to tile takes (0.15 s at 60 Hz).
const TicksPerTile = 9

// Player is the movement part of a player.
type Player struct {
	Pos      Point // the tile the current step started from
	Dir      Dir   // direction of the current step; DirNone when standing still
	Progress int   // ticks into the current step, 0..TicksPerTile-1
	Buffered Dir   // a turn pressed mid-step, applied on reaching the next tile
}

// Opposite returns the reverse direction; DirNone stays DirNone.
func (d Dir) Opposite() Dir {
	switch d {
	case Up:
		return Down
	case Down:
		return Up
	case Left:
		return Right
	case Right:
		return Left
	}
	return DirNone
}

// Next returns the neighbouring tile in direction d. Y grows downward.
func (p Point) Next(d Dir) Point {
	switch d {
	case Up:
		p.Y--
	case Down:
		p.Y++
	case Left:
		p.X--
	case Right:
		p.X++
	}
	return p
}

// Walkable reports whether a player may enter p: it must be inside the map
// and empty. (Bombs join this check in sprint 3.)
func (g *Grid) Walkable(p Point) bool {
	if p.X < 0 || p.Y < 0 || p.X >= g.Size || p.Y >= g.Size {
		return false
	}
	return g.At(p) == Empty
}

// Tile returns the tile the player occupies: the tile the step started from
// until they are more than 50 % of the way, then the next one (SPEC §4.4).
// Fire damage, pickups and alien contact are checked against this tile.
func (p Player) Tile() Point {
	// More than half way: 2·Progress > TicksPerTile keeps the 50 % check in integers.
	if p.Progress*2 > TicksPerTile {
		return p.Pos.Next(p.Dir)
	}
	return p.Pos
}

// stepMovement advances p by one tick while the player holds the direction held
// (DirNone when no key is held). The rules are in SPEC §4.4.
func stepMovement(g *Grid, p *Player, held Dir) {
	if p.Progress == 0 {
		// On a tile: choose the step to take. With no key held, a step chosen
		// on arrival (p.Dir) still goes ahead.
		next := held
		if next == DirNone {
			next = p.Dir
		}
		if next == DirNone || !g.Walkable(p.Pos.Next(next)) {
			p.Dir = DirNone
			return
		}
		p.Dir = next
	} else {
		// Between tiles: the newest input wins.
		switch held {
		case DirNone:
			// Nothing new: keep going and keep any buffered turn.
		case p.Dir:
			p.Buffered = DirNone
		case p.Dir.Opposite():
			// Reverse at once: the step now runs from the tile ahead back
			// to the tile we came from, so the progress is mirrored.
			p.Pos = p.Pos.Next(p.Dir)
			p.Dir = held
			p.Progress = TicksPerTile - p.Progress
			p.Buffered = DirNone
		default:
			p.Buffered = held // perpendicular: wait for the next tile
		}
	}

	p.Progress++
	if p.Progress < TicksPerTile {
		return
	}

	// Arrived on the next tile: choose the following step now, so a snapshot
	// shows the player still moving while a key is held.
	p.Pos = p.Pos.Next(p.Dir)
	p.Progress = 0
	next := held
	if next == DirNone {
		next = p.Buffered
	}
	p.Buffered = DirNone
	if next != DirNone && g.Walkable(p.Pos.Next(next)) {
		p.Dir = next
	} else {
		p.Dir = DirNone
	}
}
