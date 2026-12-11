// Package proto encodes and decodes the binary game protocol (PROTOCOL.md).
package proto

import (
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/KarpinskyAndrew/bomberman/server/internal/game"
)

// Message types: the first byte of every binary frame.
const (
	TypeCmd  byte = 0x01
	TypeTick byte = 0x80
)

// The bits byte of a command (PROTOCOL.md §2).
const (
	dirMask      = 0x07   // bits 0–2: direction
	bombBit      = 1 << 3 // bit 3: bomb pressed this tick
	reservedBits = 0xF0   // bits 4–7: must be 0
)

// CMD frame sizes: type + count, then count × (u32 seq + u8 bits).
const (
	cmdHeaderSize = 2
	cmdEntrySize  = 5
	maxCmdCount   = 3
)

// AppendCmd appends a CMD frame carrying one command to buf and returns
// the extended slice.
func AppendCmd(buf []byte, c game.Command) []byte {
	buf = append(buf, TypeCmd, 1) // type, count (always 1 on WebSocket)
	buf = binary.LittleEndian.AppendUint32(buf, c.Seq)

	bits := byte(c.Dir) // bits 0–2: direction
	if c.Bomb {
		bits |= bombBit
	}
	return append(buf, bits)
}

// ErrInvalidFrame is wrapped by every decoding error, so callers can test
// for any bad frame with errors.Is(err, ErrInvalidFrame).
var ErrInvalidFrame = errors.New("proto: invalid frame")

// DecodeCmd reads a CMD frame. It returns the commands in it **oldest
// first** (the frame lists them newest first) and how many there are, so
// the caller applies cmds[:n] in order. Skipping commands it has already
// applied (seq <= its last seq) is the caller's job: the decoder has no
// memory (PROTOCOL.md §2.1).
//
// On a frame that breaks the rules in PROTOCOL.md §4 it returns no
// commands and an error wrapping ErrInvalidFrame.
func DecodeCmd(frame []byte) (cmds [maxCmdCount]game.Command, n int, err error) {
	if len(frame) < cmdHeaderSize {
		return cmds, 0, fmt.Errorf("%w: CMD needs at least %d bytes, got %d", ErrInvalidFrame, cmdHeaderSize, len(frame))
	}
	if frame[0] != TypeCmd {
		return cmds, 0, fmt.Errorf("%w: type 0x%02x is not CMD", ErrInvalidFrame, frame[0])
	}
	count := int(frame[1])
	if count < 1 || count > maxCmdCount {
		return cmds, 0, fmt.Errorf("%w: CMD count %d, want 1–%d", ErrInvalidFrame, count, maxCmdCount)
	}
	if want := cmdHeaderSize + count*cmdEntrySize; len(frame) != want {
		return cmds, 0, fmt.Errorf("%w: CMD with count %d needs %d bytes, got %d", ErrInvalidFrame, count, want, len(frame))
	}

	// Check every command before decoding any, so an error never leaves
	// half-decoded commands behind.
	for i := range count {
		bits := frame[cmdHeaderSize+i*cmdEntrySize+4]
		if bits&reservedBits != 0 {
			return cmds, 0, fmt.Errorf("%w: CMD bits 0x%02x use reserved bits", ErrInvalidFrame, bits)
		}
		if game.Dir(bits&dirMask) > game.Right {
			return cmds, 0, fmt.Errorf("%w: CMD direction %d", ErrInvalidFrame, bits&dirMask)
		}
	}

	for i := range count {
		entry := frame[cmdHeaderSize+i*cmdEntrySize:]
		bits := entry[4]
		cmds[count-1-i] = game.Command{
			Seq:  binary.LittleEndian.Uint32(entry[0:4]),
			Dir:  game.Dir(bits & dirMask),
			Bomb: bits&bombBit != 0,
		}
	}
	return cmds, count, nil
}
