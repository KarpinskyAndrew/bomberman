import { describe, expect, it } from 'vitest'
import { World } from '../world'
import { Dir, type PlayerSnap, type Tick } from '@/net/codec'

/** A player standing on (x, y) in slot, with the v0 placeholder stats. */
function player(slot: number, x: number, y: number): PlayerSnap {
  return {
    slot,
    x,
    y,
    dir: Dir.None,
    progress: 0,
    hp: 3,
    range: 2,
    bombCap: 1,
    bombsActive: 0,
    flags: 1,
  }
}

function tick(n: number, players: PlayerSnap[]): Tick {
  return { tick: n, ackSeq: 0, players }
}

describe('World', () => {
  it('starts with no players', () => {
    const world = new World()

    expect(world.players).toEqual([])
    expect(world.tick).toBe(0)
  })

  it('takes the players and the tick from a snapshot', () => {
    const world = new World()

    world.applySnapshot(tick(4, [player(0, 1, 1), player(2, 13, 1)]))

    expect(world.tick).toBe(4)
    expect(world.players).toEqual([player(0, 1, 1), player(2, 13, 1)])
  })

  it('a newer snapshot replaces the players', () => {
    // A player who left is missing from the next snapshot: it must disappear.
    const world = new World()
    world.applySnapshot(tick(4, [player(0, 1, 1), player(2, 13, 1)]))

    world.applySnapshot(tick(6, [player(2, 12, 1)]))

    expect(world.tick).toBe(6)
    expect(world.players).toEqual([player(2, 12, 1)])
  })
})
