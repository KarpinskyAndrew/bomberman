import type { PlayerSnap, Tick } from '@/net/codec'

/**
 * What the client knows about the arena: the latest server snapshot. Changed
 * only by applySnapshot (later also applyEvent); everything else only reads it.
 */
export class World {
  private snapshotTick = 0
  private snapshotPlayers: readonly PlayerSnap[] = []

  /** The players of the latest snapshot, in slot order. */
  get players(): readonly PlayerSnap[] {
    return this.snapshotPlayers
  }

  /** The server tick of the latest snapshot; 0 before the first one. */
  get tick(): number {
    return this.snapshotTick
  }

  /** Replaces what the world knows with a snapshot: a player missing from it has left. */
  applySnapshot(snapshot: Tick): void {
    this.snapshotTick = snapshot.tick
    this.snapshotPlayers = snapshot.players
  }
}
