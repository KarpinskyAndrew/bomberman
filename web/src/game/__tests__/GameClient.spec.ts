import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { GameClient } from '../GameClient'
import { parseGrid } from '../grid'
import { drawGrid } from '../renderer/tiles'
import { drawPlayer } from '../renderer/players'
import { FakePen } from '../renderer/__tests__/fakePen'
import { Dir, type PlayerSnap, type Tick } from '@/net/codec'

/** A canvas whose getContext returns a FakePen instead of a real 2D context. */
function canvasWithPen() {
  const canvas = document.createElement('canvas')
  const pen = new FakePen()

  vi.spyOn(canvas, 'getContext').mockReturnValue(pen as unknown as CanvasRenderingContext2D)
  return { canvas, pen }
}

const map = `
  #+.
  ...
  .+#
`

function player(slot: number, x: number, y: number): PlayerSnap {
  return {
    slot,
    x,
    y,
    dir: Dir.Right,
    progress: 0,
    hp: 3,
    range: 2,
    bombCap: 1,
    bombsActive: 0,
    flags: 1,
  }
}

const snapshot: Tick = { tick: 2, ackSeq: 0, players: [player(0, 0, 1), player(1, 2, 1)] }

describe('GameClient', () => {
  it('paints the map on the canvas', () => {
    const grid = parseGrid(map)
    const { canvas, pen } = canvasWithPen()
    const client = new GameClient(canvas, grid)

    client.draw()

    const expected = new FakePen()
    drawGrid(expected, grid)

    expect(pen.rects).toEqual(expected.rects)
  })

  it('sizes the canvas to 16px per tile', () => {
    const grid = parseGrid(map)
    const { canvas } = canvasWithPen()
    new GameClient(canvas, grid)

    expect(canvas.width).toBe(48)
    expect(canvas.height).toBe(48)
  })

  it('paints the players of the latest snapshot on top of the map', () => {
    const grid = parseGrid(map)
    const { canvas, pen } = canvasWithPen()
    const client = new GameClient(canvas, grid)

    client.applySnapshot(snapshot)
    client.draw()

    const expected = new FakePen()
    drawGrid(expected, grid)
    for (const p of snapshot.players) {
      drawPlayer(expected, p)
    }
    expect(pen.rects).toEqual(expected.rects)
  })
})

describe('GameClient.start', () => {
  // The test plays the browser: it keeps the frame callback and runs it by hand.
  let frame: FrameRequestCallback | null
  const requestFrame = vi.fn<(cb: FrameRequestCallback) => number>()
  const cancelFrame = vi.fn<(id: number) => void>()

  beforeEach(() => {
    frame = null
    requestFrame.mockReset().mockImplementation((cb) => {
      frame = cb
      return 7 // the id the browser hands out
    })
    cancelFrame.mockReset()
    vi.stubGlobal('requestAnimationFrame', requestFrame)
    vi.stubGlobal('cancelAnimationFrame', cancelFrame)
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  /** Runs the frame the client asked for last, as the browser would before a repaint. */
  function runFrame(): void {
    const cb = frame
    if (cb === null) {
      throw new Error('no frame was requested')
    }
    frame = null
    cb(0)
  }

  it('draws on every animation frame', () => {
    const { canvas, pen } = canvasWithPen()
    const client = new GameClient(canvas, parseGrid(map))

    client.start()
    expect(pen.rects).toEqual([]) // nothing until the browser runs the frame

    runFrame()
    const once = pen.rects.length
    expect(once).toBeGreaterThan(0)

    runFrame() // the first frame asked for the next one
    expect(pen.rects.length).toBe(2 * once)
  })

  it('stop cancels the pending frame', () => {
    const { canvas } = canvasWithPen()
    const client = new GameClient(canvas, parseGrid(map))
    client.start()

    client.stop()

    expect(cancelFrame).toHaveBeenCalledWith(7)
  })

  it('start twice still runs one loop', () => {
    const { canvas } = canvasWithPen()
    const client = new GameClient(canvas, parseGrid(map))

    client.start()
    client.start()

    expect(requestFrame).toHaveBeenCalledTimes(1)
  })
})
