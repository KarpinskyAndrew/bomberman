import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ArenaConnection, type ArenaHandlers } from '../arenaConnection'
import { parseArenaState } from '../arenaSocket'
import { Dir, encodeCmd } from '../codec'
import { FakeSocket, lastSocket } from './fakeSocket'

const ARENA_STATE = JSON.stringify({
  type: 'arena_state',
  slot: 2,
  size: 3,
  tiles: [1, 1, 1, 1, 0, 1, 1, 1, 1],
})

// The PROTOCOL.md §3 example: tick 2, ackSeq 5, slot 0 on (1,1), walking
// right, 3 ticks into the step.
const TICK_FRAME = new Uint8Array([
  0x80,
  0x02,
  0x00,
  0x00,
  0x00,
  0x05,
  0x00,
  0x00,
  0x00,
  0x01, // type, tick, ackSeq, flags
  0x01, //                                                       one player
  0x00,
  0x01,
  0x01,
  0x0c,
  0x03,
  0x03,
  0x02,
  0x01,
  0x00,
  0x01, // slot 0, x 1, y 1, right+moving, progress 3, ...
  0x00, //                                                       no aliens
])

/** Handlers that only record their calls, so a test can check them. */
function fakeHandlers() {
  return {
    onState: vi.fn<ArenaHandlers['onState']>(),
    onTick: vi.fn<ArenaHandlers['onTick']>(),
    onClosed: vi.fn<ArenaHandlers['onClosed']>(),
  } satisfies ArenaHandlers
}

describe('ArenaConnection', () => {
  beforeEach(() => {
    FakeSocket.last = null
    vi.stubGlobal('WebSocket', FakeSocket)
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('connects to /play on the page host and asks for binary as ArrayBuffer', () => {
    new ArenaConnection(fakeHandlers())

    // jsdom serves the test page from http://localhost:3000.
    expect(lastSocket().url).toBe('ws://localhost:3000/play')
    expect(lastSocket().binaryType).toBe('arraybuffer')
  })

  it('reports the map and the slot from arena_state', () => {
    const handlers = fakeHandlers()
    new ArenaConnection(handlers)

    lastSocket().receive(ARENA_STATE)

    expect(handlers.onState).toHaveBeenCalledWith(parseArenaState(ARENA_STATE))
  })

  it('reports every TICK frame after arena_state', () => {
    const handlers = fakeHandlers()
    new ArenaConnection(handlers)
    lastSocket().receive(ARENA_STATE)

    lastSocket().receiveBinary(TICK_FRAME)
    lastSocket().receiveBinary(TICK_FRAME)

    expect(handlers.onTick).toHaveBeenCalledTimes(2)
    expect(handlers.onTick).toHaveBeenCalledWith(
      expect.objectContaining({
        tick: 2,
        ackSeq: 5,
        players: [expect.objectContaining({ slot: 0, x: 1, y: 1, dir: Dir.Right, progress: 3 })],
      }),
    )
  })

  it('drops a binary frame that is not a valid TICK and keeps going', () => {
    // The same rule as the server's reader: a bad frame is dropped, not fatal.
    const handlers = fakeHandlers()
    new ArenaConnection(handlers)
    lastSocket().receive(ARENA_STATE)

    lastSocket().receiveBinary(new Uint8Array([0x7f]))
    lastSocket().receiveBinary(TICK_FRAME)

    expect(handlers.onTick).toHaveBeenCalledTimes(1)
    expect(handlers.onClosed).not.toHaveBeenCalled()
    expect(lastSocket().closed).toBe(false)
  })

  it('closes when the first message is not a valid arena_state', () => {
    const handlers = fakeHandlers()
    new ArenaConnection(handlers)

    lastSocket().receive('hello')

    expect(lastSocket().closed).toBe(true)
    expect(handlers.onState).not.toHaveBeenCalled()
    expect(handlers.onClosed).toHaveBeenCalledWith('lost')
  })

  it('reports a close only once', () => {
    const handlers = fakeHandlers()
    new ArenaConnection(handlers)

    lastSocket().receive('hello')
    lastSocket().drop(1000)

    expect(handlers.onClosed).toHaveBeenCalledTimes(1)
  })

  it('sends a command as a CMD frame', () => {
    const conn = new ArenaConnection(fakeHandlers())
    lastSocket().receive(ARENA_STATE)

    conn.send({ seq: 1, dir: Dir.Right, bomb: false })

    expect(lastSocket().sent).toEqual([encodeCmd({ seq: 1, dir: Dir.Right, bomb: false })])
  })

  it.each([
    [1013, 'full'], // StatusTryAgainLater: the server's "arena full"
    [1006, 'lost'], // the connection died without a close frame
    [1000, 'lost'], // a normal close from the server
  ])('reports close code %i as %s', (code, reason) => {
    const handlers = fakeHandlers()
    new ArenaConnection(handlers)
    lastSocket().receive(ARENA_STATE)

    lastSocket().drop(code)

    expect(handlers.onClosed).toHaveBeenCalledWith(reason)
  })

  it('stays silent after close()', () => {
    // The view closes the connection when it unmounts: it wants no callback then.
    const handlers = fakeHandlers()
    const conn = new ArenaConnection(handlers)
    lastSocket().receive(ARENA_STATE)

    conn.close()
    lastSocket().drop(1000)

    expect(lastSocket().closed).toBe(true)
    expect(handlers.onClosed).not.toHaveBeenCalled()
  })
})
