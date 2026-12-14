package proto

import (
	"encoding/binary"
	"fmt"

	"github.com/KarpinskyAndrew/bomberman/server/internal/game"
)

// TICK frame layout (PROTOCOL.md §3): a 10-byte header (type, u32 tick,
// u32 ackSeq, flags), then u8 nPlayers, nPlayers × 10-byte player record,
// u8 nAliens.
const (
	tickHeaderSize = 10
	tickMinSize    = tickHeaderSize + 2 // + nPlayers + nAliens, no players
	playerSnapSize = 10

	tickFlagSnapshot = 0x01 // TICK flags bit 0; the only valid flags in v0
)

// The dirMoving byte of a player record (PROTOCOL.md §3.1). Bits 0–2 are
// the direction, as in CMD (dirMask).
const (
	movingBit           = 1 << 3 // bit 3: Progress > 0
	dirMovingReserved   = 0xF0   // bits 4–7: must be 0
	playerFlagsReserved = 0xF8   // player flags bits 3–7: must be 0
)

// MaxTickSize is the largest TICK frame in v0: a snapshot with every slot
// joined. A buffer with this capacity never grows.
const MaxTickSize = tickMinSize + game.MaxPlayers*playerSnapSize

// PlayerSnap is one player's 10-byte record in a TICK snapshot
// (PROTOCOL.md §3.1). The moving bit is not stored: it is Progress > 0.
type PlayerSnap struct {
	Slot        uint8
	X, Y        uint8
	Dir         game.Dir // the step's direction; on a tile, the way the player faces
	Progress    uint8    // raw ticks into the step, 0..TicksPerTile-1
	HP          uint8
	Range       uint8
	BombCap     uint8
	BombsActive uint8
	Flags       uint8 // bit 0 alive, bit 1 invulnerable, bit 2 connected
}

// Tick is one TICK frame (PROTOCOL.md §3).
type Tick struct {
	Tick    uint32
	AckSeq  uint32
	Players []PlayerSnap // joined slots only, in slot order
}

// PutTickAckSeq overwrites the ackSeq of an encoded TICK frame in place
// (PROTOCOL.md §3, bytes 5–8). The arena encodes one frame per snapshot,
// and each connection patches in its own player's ackSeq.
func PutTickAckSeq(frame []byte, ackSeq uint32) {
	binary.LittleEndian.PutUint32(frame[5:9], ackSeq)
}

// AppendTick appends a TICK frame for t to buf and returns the extended
// slice. It trusts t: the server builds it from its own Round, so it does
// not re-check the rules DecodeTick enforces.
func AppendTick(buf []byte, t *Tick) []byte {
	buf = append(buf, TypeTick)
	buf = binary.LittleEndian.AppendUint32(buf, t.Tick)
	buf = binary.LittleEndian.AppendUint32(buf, t.AckSeq)
	buf = append(buf, tickFlagSnapshot, byte(len(t.Players)))

	for i := range t.Players {
		p := &t.Players[i]
		dirMoving := byte(p.Dir)
		if p.Progress > 0 {
			dirMoving |= movingBit
		}
		buf = append(buf,
			p.Slot, p.X, p.Y, dirMoving, p.Progress,
			p.HP, p.Range, p.BombCap, p.BombsActive, p.Flags)
	}

	return append(buf, 0) // nAliens: always 0 in v0
}

// DecodeTick reads a TICK frame into t, reusing t.Players' backing array,
// so a caller that keeps one Tick decodes without allocating.
// On a frame that breaks the rules in PROTOCOL.md §4 it returns an error
// wrapping ErrInvalidFrame and leaves t empty.
func DecodeTick(frame []byte, t *Tick) error {
	// Start empty: an error then leaves nothing stale behind.
	t.Tick, t.AckSeq, t.Players = 0, 0, t.Players[:0]

	if len(frame) < tickMinSize {
		return fmt.Errorf("%w: TICK needs at least %d bytes, got %d", ErrInvalidFrame, tickMinSize, len(frame))
	}
	if frame[0] != TypeTick {
		return fmt.Errorf("%w: type 0x%02x is not TICK", ErrInvalidFrame, frame[0])
	}
	if flags := frame[9]; flags != tickFlagSnapshot {
		return fmt.Errorf("%w: TICK flags 0x%02x, want 0x%02x in v0", ErrInvalidFrame, flags, tickFlagSnapshot)
	}
	n := int(frame[tickHeaderSize])
	if n > game.MaxPlayers {
		return fmt.Errorf("%w: TICK with %d players, max %d", ErrInvalidFrame, n, game.MaxPlayers)
	}
	if want := tickMinSize + n*playerSnapSize; len(frame) != want {
		return fmt.Errorf("%w: TICK with %d players needs %d bytes, got %d", ErrInvalidFrame, n, want, len(frame))
	}
	if aliens := frame[len(frame)-1]; aliens != 0 {
		return fmt.Errorf("%w: TICK with %d aliens, want 0 in v0", ErrInvalidFrame, aliens)
	}

	// Check every player before decoding any.
	records := frame[tickHeaderSize+1 : len(frame)-1]
	prevSlot := -1
	for i := range n {
		if err := checkPlayerSnap(records[i*playerSnapSize:], prevSlot); err != nil {
			return err
		}
		prevSlot = int(records[i*playerSnapSize])
	}

	t.Tick = binary.LittleEndian.Uint32(frame[1:5])
	t.AckSeq = binary.LittleEndian.Uint32(frame[5:9])
	for i := range n {
		r := records[i*playerSnapSize:]
		t.Players = append(t.Players, PlayerSnap{
			Slot:        r[0],
			X:           r[1],
			Y:           r[2],
			Dir:         game.Dir(r[3] & dirMask),
			Progress:    r[4],
			HP:          r[5],
			Range:       r[6],
			BombCap:     r[7],
			BombsActive: r[8],
			Flags:       r[9],
		})
	}
	return nil
}

// checkPlayerSnap checks one 10-byte player record. prevSlot is the slot of
// the record before it, -1 for the first: slots must strictly increase.
func checkPlayerSnap(r []byte, prevSlot int) error {
	slot := int(r[0])
	if slot >= game.MaxPlayers {
		return fmt.Errorf("%w: TICK player slot %d", ErrInvalidFrame, slot)
	}
	if slot <= prevSlot {
		return fmt.Errorf("%w: TICK player slot %d after slot %d", ErrInvalidFrame, slot, prevSlot)
	}

	dirMoving := r[3]
	if dirMoving&dirMovingReserved != 0 {
		return fmt.Errorf("%w: TICK dirMoving 0x%02x uses reserved bits", ErrInvalidFrame, dirMoving)
	}
	dir := game.Dir(dirMoving & dirMask)
	if dir > game.Right {
		return fmt.Errorf("%w: TICK player direction %d", ErrInvalidFrame, dir)
	}

	progress := r[4]
	if progress >= game.TicksPerTile {
		return fmt.Errorf("%w: TICK progress %d, want 0–%d", ErrInvalidFrame, progress, game.TicksPerTile-1)
	}
	moving := dirMoving&movingBit != 0
	if moving != (progress > 0) {
		return fmt.Errorf("%w: TICK moving bit %t with progress %d", ErrInvalidFrame, moving, progress)
	}
	if moving && dir == game.DirNone {
		return fmt.Errorf("%w: TICK player moving with no direction", ErrInvalidFrame)
	}

	if flags := r[9]; flags&playerFlagsReserved != 0 {
		return fmt.Errorf("%w: TICK player flags 0x%02x use reserved bits", ErrInvalidFrame, flags)
	}
	return nil
}
