import { describe, expect, it } from 'vitest'
import cmdVectors from '../../../../protocol/testdata/codec/cmd.json'
import tickVectors from '../../../../protocol/testdata/codec/tick.json'
import {
  decodeTick,
  encodeCmd,
  InvalidFrameError,
  type Command,
  type PlayerSnap,
  type Tick,
} from '@/net/codec'

/** Turns "01 01 0c" into the bytes 01 01 0c. Throws on anything that is not hex. */
function hexBytes(hex: string): Uint8Array {
  const digits = hex.replace(/ /g, '')
  if (!/^([0-9a-fA-F]{2})*$/.test(digits)) {
    throw new Error(`bad hex in a vector: "${hex}"`)
  }
  const bytes = new Uint8Array(digits.length / 2)
  for (let i = 0; i < bytes.length; i++) {
    bytes[i] = parseInt(digits.slice(2 * i, 2 * i + 2), 16)
  }
  return bytes
}

describe('CMD golden vectors', () => {
  // encodeCmd writes one command, so only one-command vectors can be encoded.
  const encodable = cmdVectors.valid.filter((v) => v.cmds.length === 1)

  it('has vectors to check', () => {
    expect(encodable.length).toBeGreaterThan(0)
  })

  it.each(encodable)('encodes $name', (v) => {
    // The JSON says dir is just a number; the vectors themselves check it is a valid Dir.
    const cmd = v.cmds[0] as Command
    expect(encodeCmd(cmd)).toEqual(hexBytes(v.hex))
  })
})

describe('TICK golden vectors', () => {
  it('has vectors to check', () => {
    expect(tickVectors.valid.length).toBeGreaterThan(0)
    expect(tickVectors.invalid.length).toBeGreaterThan(0)
  })

  it.each(tickVectors.valid)('decodes $name', (v) => {
    // As with Command: the JSON's dir is a plain number to TS.
    const want: Tick = { tick: v.tick, ackSeq: v.ackSeq, players: v.players as PlayerSnap[] }
    expect(decodeTick(hexBytes(v.hex))).toEqual(want)
  })

  it.each(tickVectors.invalid)('rejects $name', (v) => {
    expect(() => decodeTick(hexBytes(v.hex))).toThrow(InvalidFrameError)
  })
})

describe('decodeTick', () => {
  it('reads a frame that is a window into a bigger buffer', () => {
    // A frame can share memory with other bytes (subarray), so the decoder
    // must read from the frame's own offset, not from the start of the buffer.
    const [example] = tickVectors.valid
    if (example === undefined) throw new Error('tick.json has no valid vectors')
    const frame = hexBytes(example.hex)
    const big = new Uint8Array(3 + frame.length + 2).fill(0xff)
    big.set(frame, 3)

    const got = decodeTick(big.subarray(3, 3 + frame.length))

    expect(got).toEqual(decodeTick(frame))
  })
})
