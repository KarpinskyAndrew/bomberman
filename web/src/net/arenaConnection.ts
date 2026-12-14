import { parseArenaState, type ArenaState } from './arenaSocket'
import { decodeTick, encodeCmd, type Command, type Tick } from './codec'

/** Why the connection ended: the arena was full (close code 1013), or anything else. */
export type CloseReason = 'full' | 'lost'

/** What an ArenaConnection reports. The browser calls them one at a time on its one JS thread. */
export interface ArenaHandlers {
  onState(state: ArenaState): void
  onTick(tick: Tick): void
  onClosed(reason: CloseReason): void
}

/** The close code the server sends when the arena is full (StatusTryAgainLater). */
const CLOSE_ARENA_FULL = 1013

/** The game server address on the page's own host; Vite (dev) or Caddy (prod) forwards it. */
function playUrl(): string {
  const scheme = location.protocol === 'https:' ? 'wss' : 'ws'
  return `${scheme}://${location.host}/play`
}

/**
 * Keeps a WebSocket to the game server open: the first message is the JSON
 * arena_state, every later one a binary TICK.
 */
export class ArenaConnection {
  private readonly socket: WebSocket
  private readonly handlers: ArenaHandlers
  private gotState = false
  private ended = false

  constructor(handlers: ArenaHandlers) {
    this.handlers = handlers
    this.socket = new WebSocket(playUrl())
    this.socket.binaryType = 'arraybuffer' // binary messages as ArrayBuffer

    this.socket.onmessage = (event: MessageEvent) => {
      this.receive(event.data)
    }
    this.socket.onclose = (event: CloseEvent) => {
      this.end(event.code === CLOSE_ARENA_FULL ? 'full' : 'lost')
    }
  }

  /** Sends one command as a CMD frame. */
  send(cmd: Command): void {
    this.socket.send(encodeCmd(cmd))
  }

  /** Closes the connection without reporting it: the owner is leaving. */
  close(): void {
    this.ended = true // first: the browser's onclose that follows must stay silent
    this.socket.close()
  }

  /** Handles one message: text before the arena_state, binary after it. */
  private receive(data: string | ArrayBuffer): void {
    if (!this.gotState) {
      this.receiveState(data)
      return
    }
    if (typeof data === 'string') {
      return // v0 sends no text after arena_state: drop it
    }
    let tick: Tick
    try {
      tick = decodeTick(new Uint8Array(data))
    } catch {
      return // an invalid frame is dropped, as the server's reader does
    }
    this.handlers.onTick(tick)
  }

  /** The first message must be a valid arena_state; anything else ends the connection. */
  private receiveState(data: string | ArrayBuffer): void {
    let state: ArenaState
    try {
      if (typeof data !== 'string') {
        throw new Error('arena_state: expected a text message')
      }
      state = parseArenaState(data)
    } catch {
      this.end('lost')
      this.socket.close()
      return
    }
    this.gotState = true
    this.handlers.onState(state) // outside the try: a bug in the handler is not a bad message
  }

  /** Reports the end once. */
  private end(reason: CloseReason): void {
    if (this.ended) {
      return
    }
    this.ended = true
    this.handlers.onClosed(reason)
  }
}
