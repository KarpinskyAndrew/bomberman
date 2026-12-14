import { ArenaConnection } from '@/net/arenaConnection'
import type { ArenaState } from '@/net/arenaSocket'
import type { CloseReason } from '@/net/arenaConnection'
import { Dir, type Tick } from '@/net/codec'
import { GameClient } from './GameClient'
import { KeyboardInput } from './input'

/** What the page shows: waiting for the map, playing, or why it ended. */
export type ArenaStatus = 'connecting' | 'playing' | CloseReason

/**
 * One visit to the arena: connects to the game server, draws the arena on
 * canvas once the map arrives, and sends the player's keys. Plain TypeScript,
 * no Vue: the page only shows the status and calls close() when it goes away.
 */
export class ArenaSession {
  private readonly canvas: HTMLCanvasElement
  private readonly onStatus: (status: ArenaStatus) => void
  private readonly connection: ArenaConnection
  private readonly input: KeyboardInput
  /** Created when the map arrives; null before that. */
  private client: GameClient | null = null
  /** Removes the keyboard listeners; null while the keyboard is off. */
  private detachInput: (() => void) | null = null
  /** The seq of the last command sent: the first one is 1 (PROTOCOL.md §2). */
  private seq = 0

  constructor(canvas: HTMLCanvasElement, onStatus: (status: ArenaStatus) => void) {
    this.canvas = canvas
    this.onStatus = onStatus
    this.input = new KeyboardInput((dir) => {
      this.sendDir(dir)
    })
    this.connection = new ArenaConnection({
      onState: (state) => {
        this.start(state)
      },
      onTick: (tick: Tick) => {
        this.client?.applySnapshot(tick)
      },
      onClosed: (reason) => {
        this.stop()
        this.onStatus(reason)
      },
    })
  }

  /** Leaves the arena without a status report: stops drawing and the keyboard, closes the socket. */
  close(): void {
    this.stop()
    this.connection.close() // ArenaConnection stays silent after its own close()
  }

  /** The map arrived: draw the arena and turn the keyboard on. */
  private start(state: ArenaState): void {
    this.client = new GameClient(this.canvas, state.grid)
    this.client.start()
    this.detachInput = this.input.attach(window)
    this.onStatus('playing')
  }

  /** Stops drawing and the keyboard. Safe to call more than once. */
  private stop(): void {
    this.client?.stop()
    this.detachInput?.()
    this.detachInput = null
  }

  /** Sends the new held direction as the next command (sprint 2: only on a change, GUI-PLAN §7). */
  private sendDir(dir: Dir): void {
    this.seq++
    this.connection.send({ seq: this.seq, dir, bomb: false })
  }
}
