import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ArenaSession, type ArenaStatus } from '../arenaSession'
import { playerColor } from '../renderer/players'
import { TILE } from '../renderer/tiles'
import { FakePen } from '../renderer/__tests__/fakePen'
import { FakeSocket, lastSocket } from '@/net/__tests__/fakeSocket'
import { Dir, encodeCmd } from '@/net/codec'

// A 3x3 map: walls around one empty tile. This client is in slot 1.
const ARENA_STATE = JSON.stringify({
  type: 'arena_state',
  slot: 1,
  size: 3,
  tiles: [1, 1, 1, 1, 0, 1, 1, 1, 1],
})

// Tick 2: slot 1 stands on (1,1), facing right.
const TICK_FRAME = new Uint8Array([
  0x80,
  0x02,
  0x00,
  0x00,
  0x00,
  0x00,
  0x00,
  0x00,
  0x00,
  0x01, // type, tick 2, ackSeq 0, flags
  0x01, //                                                       one player
  0x01,
  0x01,
  0x01,
  0x04,
  0x00,
  0x03,
  0x02,
  0x01,
  0x00,
  0x01, // slot 1, x 1, y 1, right (standing), progress 0, ...
  0x00, //                                                       no aliens
])

/** A canvas whose getContext returns a FakePen instead of a real 2D context. */
function canvasWithPen() {
  const canvas = document.createElement('canvas')
  const pen = new FakePen()
  vi.spyOn(canvas, 'getContext').mockReturnValue(pen as unknown as CanvasRenderingContext2D)
  return { canvas, pen }
}

/** Sends a key event to the window, as the browser would. */
function press(type: 'keydown' | 'keyup', code: string): void {
  window.dispatchEvent(new KeyboardEvent(type, { code, cancelable: true }))
}

describe('ArenaSession', () => {
  // The test plays the browser's frame scheduler: it keeps the callback and runs it by hand.
  let frame: FrameRequestCallback | null
  const requestFrame = vi.fn<(cb: FrameRequestCallback) => number>()
  const cancelFrame = vi.fn<(id: number) => void>()
  // Every session a test makes, so afterEach can close it: a session left open
  // would keep its keyboard listeners on the shared test window.
  let sessions: ArenaSession[]

  beforeEach(() => {
    frame = null
    sessions = []
    FakeSocket.last = null
    requestFrame.mockReset().mockImplementation((cb) => {
      frame = cb
      return 7 // the id the browser hands out
    })
    cancelFrame.mockReset()
    vi.stubGlobal('WebSocket', FakeSocket)
    vi.stubGlobal('requestAnimationFrame', requestFrame)
    vi.stubGlobal('cancelAnimationFrame', cancelFrame)
  })

  afterEach(() => {
    for (const session of sessions) {
      session.close()
    }
    vi.unstubAllGlobals()
  })

  /** A session on a fake canvas, with an onStatus that only records its calls. */
  function newSession() {
    const { canvas, pen } = canvasWithPen()
    const onStatus = vi.fn<(status: ArenaStatus) => void>()
    const session = new ArenaSession(canvas, onStatus)
    sessions.push(session)
    return { session, canvas, pen, onStatus }
  }

  /** Runs the frame the client asked for last, as the browser would before a repaint. */
  function runFrame(): void {
    const cb = frame
    if (cb === null) {
      throw new Error('no frame was requested')
    }
    frame = null
    cb(0)
  }

  it('connects and waits for the map', () => {
    const { onStatus } = newSession()

    expect(lastSocket().url).toBe('ws://localhost:3000/play')
    expect(onStatus).not.toHaveBeenCalled()
    expect(requestFrame).not.toHaveBeenCalled() // nothing to draw yet
  })

  it('starts the game when the map arrives', () => {
    const { canvas, pen, onStatus } = newSession()

    lastSocket().receive(ARENA_STATE)

    expect(onStatus).toHaveBeenCalledWith('playing')
    expect(canvas.width).toBe(3 * TILE)
    runFrame()
    expect(pen.rects.length).toBeGreaterThan(0)
  })

  it('draws the players of every TICK', () => {
    const { pen } = newSession()
    lastSocket().receive(ARENA_STATE)

    lastSocket().receiveBinary(TICK_FRAME)
    runFrame()

    expect(pen.rects.map((r) => r.color)).toContain(playerColor(1))
  })

  it('sends a command each time the held direction changes', () => {
    newSession()
    lastSocket().receive(ARENA_STATE)

    press('keydown', 'ArrowRight')
    press('keyup', 'ArrowRight')

    expect(lastSocket().sent).toEqual([
      encodeCmd({ seq: 1, dir: Dir.Right, bomb: false }),
      encodeCmd({ seq: 2, dir: Dir.None, bomb: false }),
    ])
  })

  it('ignores keys before the map arrives', () => {
    // Before arena_state the socket may not even be open: send() would throw.
    newSession()

    press('keydown', 'ArrowRight')
    press('keyup', 'ArrowRight')
    lastSocket().receive(ARENA_STATE)
    press('keydown', 'ArrowLeft')

    expect(lastSocket().sent).toEqual([encodeCmd({ seq: 1, dir: Dir.Left, bomb: false })])
  })

  it.each([
    [1013, 'full'],
    [1006, 'lost'],
  ])('a close with code %i reports %s and stops', (code, status) => {
    const { onStatus } = newSession()
    lastSocket().receive(ARENA_STATE)

    lastSocket().drop(code)
    press('keydown', 'ArrowRight')

    expect(onStatus).toHaveBeenLastCalledWith(status)
    expect(cancelFrame).toHaveBeenCalledWith(7) // no more drawing
    expect(lastSocket().sent).toEqual([]) // the keyboard is off
  })

  it('reports lost when the connection fails before the map arrives', () => {
    const { onStatus } = newSession()

    lastSocket().drop(1006)

    expect(onStatus).toHaveBeenCalledWith('lost')
    expect(requestFrame).not.toHaveBeenCalled()
  })

  it('close() stops everything without a report', () => {
    // The page calls close() when the player leaves it: no status is wanted then.
    const { session, onStatus } = newSession()
    lastSocket().receive(ARENA_STATE)

    session.close()
    lastSocket().drop(1000)
    press('keydown', 'ArrowRight')

    expect(lastSocket().closed).toBe(true)
    expect(cancelFrame).toHaveBeenCalledWith(7)
    expect(lastSocket().sent).toEqual([])
    expect(onStatus.mock.calls).toEqual([['playing']])
  })
})
