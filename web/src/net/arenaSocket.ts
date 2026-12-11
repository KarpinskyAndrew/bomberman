import { Tile, type Grid } from '@/game/grid'
import { MAX_PLAYERS } from './codec'

const TILE_VALUES: readonly number[] = Object.values(Tile)

/** The arena_state message: the map and the client's slot in the arena. */
export interface ArenaState {
  grid: Grid
  slot: number
}

function isTile(value: unknown): value is Tile {
  return typeof value === 'number' && TILE_VALUES.includes(value)
}

/**
 * Checks an arena_state message from the game server and returns its map and
 * the client's slot.
 */
export function parseArenaState(text: string): ArenaState {
  let data: unknown
  try {
    data = JSON.parse(text)
  } catch {
    throw new Error('arena_state: message is not JSON')
  }

  if (typeof data !== 'object' || data === null) {
    throw new Error('arena_state: message is not an object')
  }
  const msg = data as { type?: unknown; slot?: unknown; size?: unknown; tiles?: unknown }

  if (msg.type !== 'arena_state') {
    throw new Error(`arena_state: unexpected message type ${String(msg.type)}`)
  }
  if (typeof msg.size !== 'number' || !Number.isInteger(msg.size) || msg.size <= 0) {
    throw new Error('arena_state: size is not a positive whole number')
  }
  const size = msg.size
  if (!Array.isArray(msg.tiles) || msg.tiles.length !== size * size) {
    throw new Error(`arena_state: want ${size * size} tiles for a ${size}x${size} map`)
  }

  const tiles: Tile[] = []
  for (const value of msg.tiles) {
    if (!isTile(value)) {
      throw new Error(`arena_state: unknown tile value ${String(value)}`)
    }
    tiles.push(value)
  }

  if (
    typeof msg.slot !== 'number' ||
    !Number.isInteger(msg.slot) ||
    msg.slot < 0 ||
    msg.slot >= MAX_PLAYERS
  ) {
    throw new Error(`arena_state: slot is not a whole number from 0 to ${MAX_PLAYERS - 1}`)
  }
  const slot = msg.slot

  return { grid: { size, tiles }, slot }
}
