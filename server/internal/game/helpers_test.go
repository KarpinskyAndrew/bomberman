package game

// walkingTestMap is a hand-drawn 5×5 map used by several tests.
//
//	    x 01234
//	y=0   #####
//	y=1   #...#
//	y=2   #.#.#   pillar at (2,2)
//	y=3   #+..#   soft wall at (1,3)
//	y=4   #####
const walkingTestMap = `
	#####
	#...#
	#.#.#
	#+..#
	#####
`

const spawningTestMap = `
	#####
	#...#
	#.#.#
	#...#
	#####
`

// hold returns n ticks of holding direction d.
func hold(d Dir, n int) []Dir {
	ticks := make([]Dir, n)
	for i := range ticks {
		ticks[i] = d
	}
	return ticks
}

// then joins tick sequences, e.g. then(hold(Right, 4), hold(Left, 1)).
func then(parts ...[]Dir) []Dir {
	var ticks []Dir
	for _, p := range parts {
		ticks = append(ticks, p...)
	}
	return ticks
}
