import { describe, expect, it } from 'vitest'
import { drawPlayer, playerColor, playerPixel } from '../players'
import { TILE } from '../tiles'
import { PAL } from '../palette'
import { FakePen } from './fakePen'
import { Dir, type PlayerSnap } from '@/net/codec'

/** A player in slot on (x, y), facing or walking dir, progress ticks into the step. */
function player(slot: number, x: number, y: number, dir: Dir = Dir.None, progress = 0): PlayerSnap {
  return { slot, x, y, dir, progress, hp: 3, range: 2, bombCap: 1, bombsActive: 0, flags: 1 }
}

describe('playerPixel', () => {
  it('puts a standing player on its tile', () => {
    expect(playerPixel(player(0, 3, 2, Dir.Right))).toEqual({ x: 3 * TILE, y: 2 * TILE })
  })

  it.each([
    // progress 3 of 9 ticks: 3/9 of 16 px = 5.33, rounded to 5 so pixels stay crisp
    [Dir.Right, { x: 3 * TILE + 5, y: 2 * TILE }],
    [Dir.Left, { x: 3 * TILE - 5, y: 2 * TILE }],
    [Dir.Down, { x: 3 * TILE, y: 2 * TILE + 5 }],
    [Dir.Up, { x: 3 * TILE, y: 2 * TILE - 5 }],
  ])('moves a walking player progress/9 of a tile toward dir %i', (dir, want) => {
    expect(playerPixel(player(0, 3, 2, dir, 3))).toEqual(want)
  })

  it('is one pixel short of the next tile at the last progress', () => {
    // progress 8: 8/9 of 16 px = 14.2 → 14. The next tick the step ends on the next tile.
    expect(playerPixel(player(0, 3, 2, Dir.Right, 8))).toEqual({ x: 3 * TILE + 14, y: 2 * TILE })
  })
})

describe('playerColor', () => {
  it('gives each slot its own colour', () => {
    const colors = [0, 1, 2, 3].map(playerColor)

    expect(new Set(colors).size).toBe(4)
    expect(colors[0]).toBe(PAL.player.colors[0])
  })
})

describe('drawPlayer', () => {
  it('paints only inside its own 16×16 box at its pixel position', () => {
    const pen = new FakePen()
    const p = player(1, 3, 2, Dir.Right, 3)
    const at = playerPixel(p)

    drawPlayer(pen, p)

    expect(pen.rects.length).toBeGreaterThan(0)
    for (const r of pen.rects) {
      expect(r.x).toBeGreaterThanOrEqual(at.x)
      expect(r.y).toBeGreaterThanOrEqual(at.y)
      expect(r.x + r.w).toBeLessThanOrEqual(at.x + TILE)
      expect(r.y + r.h).toBeLessThanOrEqual(at.y + TILE)
    }
  })

  it('paints the body in the slot colour', () => {
    const pen = new FakePen()

    drawPlayer(pen, player(2, 1, 1))

    expect(pen.rects.map((r) => r.color)).toContain(playerColor(2))
    expect(pen.rects.map((r) => r.color)).not.toContain(playerColor(0))
  })

  it('looks the way it faces', () => {
    // The eyes sit further right when the player faces right than when it faces left.
    const eyesX = (dir: Dir) => {
      const pen = new FakePen()
      drawPlayer(pen, player(0, 1, 1, dir))
      return pen.rects.filter((r) => r.color === PAL.player.eye).map((r) => r.x)
    }

    const left = eyesX(Dir.Left)
    const right = eyesX(Dir.Right)

    expect(left).toHaveLength(2)
    expect(right).toHaveLength(2)
    expect(right[0]).toBeGreaterThan(left[0] ?? Infinity)
  })
})
