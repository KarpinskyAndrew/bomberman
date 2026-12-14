import { describe, expect, it } from 'vitest'
import { parseArenaState } from '../arenaSocket'
import { Tile } from '@/game/grid'

// A 3x3 map: walls around one empty tile.
const message = JSON.stringify({
  type: 'arena_state',
  slot: 2,
  size: 3,
  tiles: [1, 1, 1, 1, 0, 1, 1, 1, 1],
})

describe('parseArenaState', () => {
  it('turns an arena_state message into a grid', () => {
    const state = parseArenaState(message)

    expect(state.slot).toBe(2)
    expect(state.grid.size).toBe(3)
    expect(state.grid.tiles).toEqual([
      Tile.HardWall,
      Tile.HardWall,
      Tile.HardWall,
      Tile.HardWall,
      Tile.Empty,
      Tile.HardWall,
      Tile.HardWall,
      Tile.HardWall,
      Tile.HardWall,
    ])
  })

  it.each([
    ['text that is not JSON', 'hello', /not JSON/],
    ['another message type', JSON.stringify({ type: 'chat', size: 1, tiles: [0] }), /type/],
    ['a size that is not a number', JSON.stringify({ type: 'arena_state', size: '3' }), /size/],
    [
      'the wrong number of tiles',
      JSON.stringify({ type: 'arena_state', size: 2, tiles: [1, 1, 1] }),
      /tiles/,
    ],
    ['an unknown tile value', JSON.stringify({ type: 'arena_state', size: 1, tiles: [7] }), /tile/],
    ['a missing slot', JSON.stringify({ type: 'arena_state', size: 1, tiles: [0] }), /slot/],
    [
      'a slot above 3',
      JSON.stringify({ type: 'arena_state', slot: 4, size: 1, tiles: [0] }),
      /slot/,
    ],
    [
      'a slot that is not whole',
      JSON.stringify({ type: 'arena_state', slot: 1.5, size: 1, tiles: [0] }),
      /slot/,
    ],
    [
      'a slot as text',
      JSON.stringify({ type: 'arena_state', slot: '1', size: 1, tiles: [0] }),
      /slot/,
    ],
  ])('rejects %s', (_name, text, error) => {
    expect(() => parseArenaState(text)).toThrow(error)
  })
})
