import { Dir, TICKS_PER_TILE, type PlayerSnap } from '@/net/codec'
import { PAL } from './palette'
import { TILE, type Pen } from './tiles'

/** One step in each direction, in tiles. */
const STEP: Readonly<Record<Dir, { dx: number; dy: number }>> = {
  [Dir.None]: { dx: 0, dy: 0 },
  [Dir.Up]: { dx: 0, dy: -1 },
  [Dir.Down]: { dx: 0, dy: 1 },
  [Dir.Left]: { dx: -1, dy: 0 },
  [Dir.Right]: { dx: 1, dy: 0 },
}

/**
 * The player's top-left corner in canvas pixels: its tile (the one the step
 * started from), plus progress/TICKS_PER_TILE of a tile toward dir. Rounded to
 * whole pixels so the sprite stays crisp.
 */
export function playerPixel(p: PlayerSnap): { x: number; y: number } {
  const { dx, dy } = STEP[p.dir]
  const offset = Math.round((p.progress * TILE) / TICKS_PER_TILE)
  return { x: p.x * TILE + dx * offset, y: p.y * TILE + dy * offset }
}

/** The colour of the player in slot. */
export function playerColor(slot: number): string {
  return PAL.player.colors[slot] ?? PAL.player.outline
}

/**
 * Paints one player at its pixel position: the mockup's little robot
 * (docs/mockups/arena.js, drawPlayer) in whole-pixel rectangles. The eyes
 * shift toward the way it faces.
 */
export function drawPlayer(pen: Pen, p: PlayerSnap): void {
  const { x, y } = playerPixel(p)
  const color = playerColor(p.slot)
  const look = p.dir === Dir.Left ? -1 : p.dir === Dir.Right ? 1 : 0

  const rect = (c: string, rx: number, ry: number, w: number, h: number) => {
    pen.fillStyle = c
    pen.fillRect(x + rx, y + ry, w, h)
  }

  rect(PAL.player.shadow, 3, 13, 10, 2) // shadow on the floor
  rect(PAL.player.outline, 7, 0, 2, 3) // antenna
  rect(color, 7, 0, 2, 1) //               antenna tip
  rect(PAL.player.outline, 2, 2, 12, 11) // body outline
  rect(color, 3, 3, 10, 9) //                 body
  rect(PAL.player.visor, 4, 5, 8, 3) //       visor
  rect(PAL.player.eye, 5 + look, 6, 2, 1) //  eyes
  rect(PAL.player.eye, 9 + look, 6, 2, 1)
  rect(PAL.player.outline, 4, 12, 3, 2) // feet
  rect(PAL.player.outline, 9, 12, 3, 2)
}
