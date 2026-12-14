# BomberMan Online: Binary Protocol

| | |
|---|---|
| **Version** | v0 (draft, sprint 2) |
| **Date** | 2026-11-26 |
| **Codecs** | Go `server/internal/proto`, TypeScript `web/src/net/codec.ts` |

This file is the **byte-level source of truth** for the binary game messages ([Server & Network §5](../docs/SERVER-AND-NETWORK.md#5-binary-protocol)). Both codecs are written by hand from it, and the golden vectors in `testdata/codec/` (§5) keep them identical. If a layout here changes, change both codecs and the vectors in the same commit.

v0 contains only what sprint 2 needs: `CMD` and `TICK` with a player snapshot. The map still travels as the JSON control message `arena_state`. Later message types (below) fit into the same rules without changing `CMD` or `TICK`.

---

## 1. Frame rules

- **One message per WebSocket binary frame.** Control messages (lobby, arena, results) are JSON **text** frames and are not covered here.
- **All numbers are little-endian:** the lowest byte comes first. `u32 258` (`0x00000102`) is written `02 01 00 00`.
- Types used below: `u8` = 1 byte (0–255), `u16` = 2 bytes, `u32` = 4 bytes, all unsigned.
- **The first byte of every frame is the message type.** The receiver reads it first to know how to read the rest.

### 1.1 Message type byte

The **top bit (bit 7) of the type byte gives the direction:**

| Range | Bits | Direction |
|---|---|---|
| `0x00` | `0000 0000` | **Never used.** A zeroed buffer or a frame whose type was never written is reported as an unknown type, not misread as a message. |
| `0x01`–`0x7F` | `0xxx xxxx` | **Client → server** |
| `0x80`–`0xFF` | `1xxx xxxx` | **Server → client** |

- The server **rejects** any frame from a client whose type has the top bit set, and any type it does not know.
- The client ignores types it does not know.
- In a hex dump you see the sender at a glance: `0x…` is a client message, `8x…` a server message.

| Type | Name | Direction | Status |
|---|---|---|---|
| `0x01` | `CMD` | C → S | **v0** |
| `0x02` | `PING` | C → S | reserved (clock sync, later) |
| `0x80` | `TICK` | S → C | **v0** (snapshot only) |
| `0x81` | `ROUND_START` | S → C | reserved |
| `0x82` | `FULL_STATE` | S → C | reserved |
| `0x83` | `PONG` | S → C | reserved |

---

## 2. `CMD` (0x01): client → server

One player's input for one client tick. The client sends one `CMD` per tick (60 Hz).

| Offset | Field | Type | Meaning |
|---|---|---|---|
| 0 | `type` | `u8` | `0x01` |
| 1 | `count` | `u8` | Number of commands that follow, 1–3, newest first. **Always 1 on WebSocket**; 3 is for redundancy on WebTransport datagrams (v2). |
| 2 | `seq` | `u32` | The command's sequence number. It grows by 1 per command; the server reports the last one it consumed back as `ackSeq` in `TICK`. |
| 6 | `bits` | `u8` | The input, see below. |

With `count = 1` the frame is **7 bytes**. Each further command adds 5 bytes (`seq` + `bits`).

**`bits`:**

| Bits | Mask | Meaning |
|---|---|---|
| 0–2 | `0x07` | Direction held this tick: `0` none, `1` up, `2` down, `3` left, `4` right (the same values as `game.Dir`). `5`–`7` are invalid. |
| 3 | `0x08` | Bomb pressed this tick (edge-triggered). |
| 4–7 | `0xF0` | Reserved, written as 0. |

**Example:** `seq = 258`, right held, bomb pressed → `bits = 4 | 8 = 0x0C`:

```
01  01  02 01 00 00  0C
type count  seq=258   bits
```

### 2.1 How the server applies commands

The server keeps the last `seq` it applied for each player (the `ackSeq` it reports in `TICK`). For every `CMD` frame:

1. It **drops every command with `seq <= ackSeq`**: a repeat it has already applied, or an old replay.
2. It applies the rest **oldest first**: the frame lists them newest first, so it reads them backwards. The Go decoder already returns them oldest first.
3. `ackSeq` becomes the newest applied `seq`.

**Example:** `ackSeq = 8`, frame `[10: right + bomb, 9: right, 8: none]`. Seq 8 is dropped, 9 and 10 are queued in that order (9 came in a lost datagram, and its input is recovered), and `ackSeq` becomes 10.

On WebSocket `count` is always 1 and frames arrive in order, so step 2 never has more than one command. The `seq <= ackSeq` check still runs: it costs one comparison and stops a buggy or hostile client from replaying old inputs.

**Where the check runs:** in the connection's **reader** goroutine, before it pushes into the player's input ring. The reader keeps the last `seq` it pushed and drops every command at or below it, so duplicates never take ring slots and the arena can trust the ring to hold each command once, oldest first. The `ackSeq` the client sees is still the last `seq` the **arena** consumed (one per tick), which can trail the reader's last pushed `seq` by the commands waiting in the ring.

---

## 3. `TICK` (0x80): server → client

The world state for one tick. In v0 it is sent **every 2nd tick (30 Hz)** and always carries a snapshot. From sprint 3 it is also sent on every tick that has events.

| Offset | Field | Type | Meaning |
|---|---|---|---|
| 0 | `type` | `u8` | `0x80` |
| 1 | `tick` | `u32` | The server tick this state belongs to. |
| 5 | `ackSeq` | `u32` | The last `CMD.seq` the server consumed for **this connection's** player, 0 before the first. The only per-client field in v0. |
| 9 | `flags` | `u8` | Bit 0: a snapshot follows (always 1 in v0). Bit 1: events follow, bit 2: private events follow (both reserved, 0 in v0). Bits 3–7 reserved, 0. |
| 10 | `SNAPSHOT` | | See below. |

### 3.1 `SNAPSHOT`

```
u8 nPlayers
  nPlayers × player (10 bytes each, joined slots only, in slot order)
u8 nAliens            (always 0 in v0)
```

**Player (10 bytes):**

| Offset | Field | Type | Meaning |
|---|---|---|---|
| 0 | `slot` | `u8` | 0–3 |
| 1 | `x` | `u8` | `Player.Pos.X`: the tile the current step started from |
| 2 | `y` | `u8` | `Player.Pos.Y` |
| 3 | `dirMoving` | `u8` | Bits 0–2: `Player.Dir` (the step's direction; on a tile, the way the player faces). Bit 3: moving (`Progress > 0`). Bits 4–7 reserved, 0. |
| 4 | `progress` | `u8` | **Raw ticks into the current step, 0 … `TicksPerTile − 1`** (0–8 today). Not a scaled fraction: the value is exact, so client prediction (sprint 6) can compare it with its own state without rounding errors. The client knows `TicksPerTile` because it runs the same movement rules. |
| 5 | `hp` | `u8` | Health. **v0: always 3** (the start value; HP arrives in sprint 4). |
| 6 | `range` | `u8` | Fire range. **v0: always 2.** |
| 7 | `bombCap` | `u8` | Bomb capacity. **v0: always 1.** |
| 8 | `bombsActive` | `u8` | Bombs on the field. **v0: always 0.** |
| 9 | `flags` | `u8` | Bit 0 alive, bit 1 invulnerable, bit 2 connected; bits 3–7 reserved. **v0: `0x01`** (alive). |

The v0 placeholders keep the full 10-byte layout from the start, so the decoders never change when the real values arrive.

**Example:** tick 2, `ackSeq` 5, one player in slot 0 on (1, 1), walking right, 3 ticks into the step:

```
80                      type TICK
02 00 00 00             tick = 2
05 00 00 00             ackSeq = 5
01                      flags: snapshot
01                      nPlayers = 1
00 01 01 0C 03          slot 0, x 1, y 1, dir right (4) | moving (8), progress 3
03 02 01 00 01          hp 3, range 2, bombCap 1, bombsActive 0, flags alive
00                      nAliens = 0
```

22 bytes in all.

---

## 4. Decoding rules

A decoder rejects a frame (and the server closes the connection for repeated offenses, S&N §3.4) when:

- the frame is empty, or longer than 1 KiB;
- the type is unknown, or has the wrong direction (§1.1);
- the frame is shorter or longer than its fields say (for example a `CMD` whose `count` promises more commands than the frame holds);
- `CMD.count` is not 1–3, or a direction is 5–7;
- a reserved bit is set (`CMD.bits` 4–7, `dirMoving` 4–7, player `flags` 3–7).

`TICK` additionally (v0):

- `flags` is not exactly `0x01` (snapshot only; events arrive in sprint 3);
- `nPlayers` is more than 4, or `nAliens` is not 0;
- a `slot` is above 3, or the slots do not strictly increase (this also catches a slot sent twice);
- `progress` is `TicksPerTile` or more;
- the moving bit disagrees with `progress` (moving ⇔ `progress > 0`), or a moving player has direction 0.

These rules give every message **exactly one valid encoding**: whatever a decoder accepts, its encoder writes back byte for byte. The Go decoders are fuzz-tested (`go test -fuzz`) against malformed frames and check exactly that.

---

## 5. Golden vectors

`testdata/codec/` holds one JSON file per message type (`cmd.json`, `tick.json`). The vectors are **written by hand from this file**, never generated by a codec: a generated vector would only copy that codec's bugs.

```json
{
  "valid": [
    {
      "name": "the §2 example",
      "hex": "01 01 02 01 00 00 0c",
      "cmds": [{ "seq": 258, "dir": 4, "bomb": true }]
    }
  ],
  "invalid": [
    { "name": "direction 5", "hex": "01 01 00 00 00 00 05" }
  ]
}
```

- `hex`: the exact frame bytes, two hex digits per byte, spaces allowed anywhere (they are ignored).
- `valid` entries also hold the message as fields. The names match the codecs' fields in camelCase (`cmd.json`: `cmds` with `seq`, `dir`, `bomb`, **in frame order, newest first**; `tick.json`: `tick`, `ackSeq`, `players` with `slot`, `x`, `y`, `dir`, `progress`, `hp`, `range`, `bombCap`, `bombsActive`, `flags`). `dir` is the number from §2 (0 none … 4 right).
- `invalid` entries hold only bytes that every decoder must reject (§4).

Each codec checks the vectors for every direction it implements:

1. **decode** every `valid` hex and compare the result with its fields;
2. **encode** every `valid` message and compare the result with its hex. Encoders write `CMD` with one command only, so a `CMD` vector with 2–3 commands is decode-only;
3. **reject** every `invalid` hex.

| Codec | `cmd.json` | `tick.json` |
|---|---|---|
| Go (`internal/proto`): server, bots | decode, encode, reject | decode, encode, reject |
| TS (`web/src/net/codec.ts`): browser | encode | decode, reject |

The browser only sends `CMD` and only receives `TICK`, so the TS codec has just `encodeCmd` and `decodeTick`. Every byte the two sides exchange is checked against the same vectors, so the codecs cannot drift apart. If a layout here changes, update the vectors by hand in the same commit.

---

## 6. Changes from Server & Network §5.2

- `progress` is the raw tick count (0 … `TicksPerTile − 1`), not a 0–255 fraction.
- The type byte ranges (top bit = direction, `0x00` never used) are written down as a rule here; S&N §5 only lists the values.
