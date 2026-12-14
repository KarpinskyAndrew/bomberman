import type { Tick } from '@/net/codec'
import type { Grid } from './grid'
import { drawPlayer } from './renderer/players'
import { drawGrid, TILE, type Pen } from './renderer/tiles'
import { World } from './world'

/** The game engine: keeps the world and draws it on a canvas. Plain TypeScript, no Vue. */
export class GameClient {
  private readonly grid: Grid
  private readonly pen: Pen
  private readonly world = new World()
  /** The id of the requested animation frame, or null when the loop is not running. */
  private frameId: number | null = null

  constructor(canvas: HTMLCanvasElement, grid: Grid) {
    this.grid = grid

    canvas.width = grid.size * TILE
    canvas.height = grid.size * TILE

    const pen = canvas.getContext('2d')

    if (pen === null) {
      throw new Error('The canvas has no 2D context')
    }

    this.pen = pen
  }

  /** Paints the whole arena once: the map, then the players on top. */
  draw(): void {
    drawGrid(this.pen, this.grid)
    for (const p of this.world.players) {
      drawPlayer(this.pen, p)
    }
  }

  /** Hands a TICK snapshot to the world; the next frame shows it. */
  applySnapshot(snapshot: Tick): void {
    this.world.applySnapshot(snapshot)
  }

  /** Draws on every animation frame (the screen's refresh rate) until stop(). */
  start(): void {
    if (this.frameId !== null) {
      return // already running: a second loop would draw every frame twice
    }
    const frame = () => {
      this.draw()
      this.frameId = requestAnimationFrame(frame) // ask for the next frame
    }
    this.frameId = requestAnimationFrame(frame)
  }

  /** Stops drawing: cancels the frame that is already requested. */
  stop(): void {
    if (this.frameId !== null) {
      cancelAnimationFrame(this.frameId)
      this.frameId = null
    }
  }
}
