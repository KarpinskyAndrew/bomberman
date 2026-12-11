/** Directions: the same numbers as Go's game.Dir (PROTOCOL.md §2). */
export const Dir = { None: 0, Up: 1, Down: 2, Left: 3, Right: 4 } as const
export type Dir = (typeof Dir)[keyof typeof Dir]

/** Message types: the first byte of every frame (PROTOCOL.md §1.1). */
export const TYPE_CMD = 0x01
export const TYPE_TICK = 0x80

const BOMB_BIT = 0x08

/**One player's input for one tick (PROTOCOL.md §2) */
export interface Command {
  seq: number //u32
  dir: Dir
  bomb: boolean
}

/** Thrown for every frame that breaks PROTOCOL.md §4. */
export class InvalidFrameError extends Error {
  constructor(message: string) {
    super(`invalid frame: ${message}`)
    this.name = 'InvalidFrameError'
  }
}

/**
 * Encodes a CMD frame with one command (count is always 1 on WebSocket). The
 * bytes sit on a plain ArrayBuffer, which is what WebSocket.send accepts.
 */
export function encodeCmd(cmd: Command): Uint8Array<ArrayBuffer> {
  const buf = new Uint8Array(7)
  buf[0] = TYPE_CMD
  buf[1] = 1 // count

  const view = new DataView(buf.buffer)
  view.setUint32(2, cmd.seq, true) // offset 2, value, littleEndian = true

  buf[6] = cmd.dir | (cmd.bomb ? BOMB_BIT : 0)

  return buf
}

/** Ticks for one step from tile to tile: Go's game.TicksPerTile. Must match it. */
export const TICKS_PER_TILE = 9
export const MAX_PLAYERS = 4

/** One player in a TICK snapshot (PROTOCOL.md §3.1). moving is not stored: it is progress > 0. */
export interface PlayerSnap {
  slot: number
  x: number
  y: number
  dir: Dir // the step's direction; on a tile, the way the player faces
  progress: number // ticks into the step, 0..TICKS_PER_TILE-1
  hp: number
  range: number
  bombCap: number
  bombsActive: number
  flags: number // bit 0 alive, bit 1 invulnerable, bit 2 connected
}

/** One TICK frame (PROTOCOL.md §3). */
export interface Tick {
  tick: number // u32
  ackSeq: number // u32
  players: PlayerSnap[] // joined slots only, in slot order
}

// TICK layout (PROTOCOL.md §3): a 10-byte header (type, u32 tick, u32 ackSeq,
// flags), then u8 nPlayers, nPlayers × 10-byte player record, u8 nAliens.
const TICK_HEADER_SIZE = 10
const TICK_MIN_SIZE = TICK_HEADER_SIZE + 2 // + nPlayers + nAliens, no players
const PLAYER_SNAP_SIZE = 10
const TICK_FLAG_SNAPSHOT = 0x01 // the only valid TICK flags in v0

// The dirMoving byte of a player record (PROTOCOL.md §3.1).
const DIR_MASK = 0x07 // bits 0–2: direction
const MOVING_BIT = 0x08 // bit 3: progress > 0
const DIR_MOVING_RESERVED = 0xf0 // bits 4–7: must be 0
const PLAYER_FLAGS_RESERVED = 0xf8 // player flags bits 3–7: must be 0

/** Decodes a TICK frame. Throws InvalidFrameError on a frame that breaks PROTOCOL.md §4. */
export function decodeTick(frame: Uint8Array): Tick {
  if (frame.length < TICK_MIN_SIZE) {
    throw new InvalidFrameError(`TICK needs at least ${TICK_MIN_SIZE} bytes, got ${frame.length}`)
  }
  // The frame may be a window into a bigger buffer: give the view its offset and length.
  const view = new DataView(frame.buffer, frame.byteOffset, frame.byteLength)

  const type = view.getUint8(0)
  if (type !== TYPE_TICK) {
    throw new InvalidFrameError(`type 0x${hex(type)} is not TICK`)
  }
  const flags = view.getUint8(9)
  if (flags !== TICK_FLAG_SNAPSHOT) {
    throw new InvalidFrameError(`TICK flags 0x${hex(flags)}, want 0x01 in v0`)
  }
  const n = view.getUint8(TICK_HEADER_SIZE)
  if (n > MAX_PLAYERS) {
    throw new InvalidFrameError(`TICK with ${n} players, max ${MAX_PLAYERS}`)
  }
  const want = TICK_MIN_SIZE + n * PLAYER_SNAP_SIZE
  if (frame.length !== want) {
    throw new InvalidFrameError(`TICK with ${n} players needs ${want} bytes, got ${frame.length}`)
  }
  const aliens = view.getUint8(frame.length - 1)
  if (aliens !== 0) {
    throw new InvalidFrameError(`TICK with ${aliens} aliens, want 0 in v0`)
  }

  const players: PlayerSnap[] = []
  let prevSlot = -1 // slots must strictly increase
  for (let i = 0; i < n; i++) {
    const at = TICK_HEADER_SIZE + 1 + i * PLAYER_SNAP_SIZE
    const player = decodePlayerSnap(view, at, prevSlot)
    players.push(player)
    prevSlot = player.slot
  }

  return {
    tick: view.getUint32(1, true),
    ackSeq: view.getUint32(5, true),
    players,
  }
}

/** Reads and checks the 10-byte player record at offset at. */
function decodePlayerSnap(view: DataView, at: number, prevSlot: number): PlayerSnap {
  const slot = view.getUint8(at)
  if (slot >= MAX_PLAYERS) {
    throw new InvalidFrameError(`TICK player slot ${slot}`)
  }
  if (slot <= prevSlot) {
    throw new InvalidFrameError(`TICK player slot ${slot} after slot ${prevSlot}`)
  }

  const dirMoving = view.getUint8(at + 3)
  if ((dirMoving & DIR_MOVING_RESERVED) !== 0) {
    throw new InvalidFrameError(`TICK dirMoving 0x${hex(dirMoving)} uses reserved bits`)
  }
  const dir = dirMoving & DIR_MASK
  if (dir > Dir.Right) {
    throw new InvalidFrameError(`TICK player direction ${dir}`)
  }

  const progress = view.getUint8(at + 4)
  if (progress >= TICKS_PER_TILE) {
    throw new InvalidFrameError(`TICK progress ${progress}, want 0–${TICKS_PER_TILE - 1}`)
  }
  const moving = (dirMoving & MOVING_BIT) !== 0
  if (moving !== progress > 0) {
    throw new InvalidFrameError(`TICK moving bit ${moving} with progress ${progress}`)
  }
  if (moving && dir === Dir.None) {
    throw new InvalidFrameError('TICK player moving with no direction')
  }

  const flags = view.getUint8(at + 9)
  if ((flags & PLAYER_FLAGS_RESERVED) !== 0) {
    throw new InvalidFrameError(`TICK player flags 0x${hex(flags)} use reserved bits`)
  }

  return {
    slot,
    x: view.getUint8(at + 1),
    y: view.getUint8(at + 2),
    dir: dir as Dir, // checked above: 0..4
    progress,
    hp: view.getUint8(at + 5),
    range: view.getUint8(at + 6),
    bombCap: view.getUint8(at + 7),
    bombsActive: view.getUint8(at + 8),
    flags,
  }
}

/** Formats a byte as two hex digits for error messages: 12 → "0c". */
function hex(b: number): string {
  return b.toString(16).padStart(2, '0')
}
