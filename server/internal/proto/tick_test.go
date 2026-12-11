package proto

import (
	"testing"

	"github.com/KarpinskyAndrew/bomberman/server/internal/game"
	"github.com/stretchr/testify/require"
)

// snap returns a player record with the v0 placeholders: hp 3, range 2,
// bombCap 1, bombsActive 0, flags alive.
func snap(slot, x, y uint8, dir game.Dir, progress uint8) PlayerSnap {
	return PlayerSnap{
		Slot: slot, X: x, Y: y, Dir: dir, Progress: progress,
		HP: 3, Range: 2, BombCap: 1, BombsActive: 0, Flags: 0x01,
	}
}

// exampleFrame returns a fresh copy of the 22-byte example from
// PROTOCOL.md §3, so each test can change bytes without affecting others.
//
//	index 0      type
//	      1–4    tick
//	      5–8    ackSeq
//	      9      flags
//	      10     nPlayers
//	      11–20  player: slot, x, y, dirMoving, progress, hp, range, bombCap, bombsActive, flags
//	      21     nAliens
func exampleFrame() []byte {
	return []byte{
		0x80,
		0x02, 0x00, 0x00, 0x00,
		0x05, 0x00, 0x00, 0x00,
		0x01,
		0x01,
		0x00, 0x01, 0x01, 0x0C, 0x03,
		0x03, 0x02, 0x01, 0x00, 0x01,
		0x00,
	}
}

// exampleTick is the message exampleFrame encodes.
func exampleTick() Tick {
	return Tick{Tick: 2, AckSeq: 5, Players: []PlayerSnap{snap(0, 1, 1, game.Right, 3)}}
}

// withByte returns exampleFrame with frame[i] set to b.
func withByte(i int, b byte) []byte {
	f := exampleFrame()
	f[i] = b
	return f
}

func TestAppendTick(t *testing.T) {
	tests := []struct {
		name string
		tick Tick
		want []byte
	}{
		{"the PROTOCOL.md example", exampleTick(), exampleFrame()},

		{"no players: 12 bytes", Tick{Tick: 1},
			[]byte{0x80, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00}},

		// All four bytes of tick and of ackSeq differ, so a wrong byte order,
		// a cut-off number or swapped fields cannot pass.
		{"tick and ackSeq are little-endian", Tick{Tick: 0xA1B2C3D4, AckSeq: 0x11223344},
			[]byte{0x80, 0xD4, 0xC3, 0xB2, 0xA1, 0x44, 0x33, 0x22, 0x11, 0x01, 0x00, 0x00}},

		// On a tile: no moving bit, dir is the way the player faces.
		{"standing player facing down", Tick{Players: []PlayerSnap{snap(1, 19, 19, game.Down, 0)}},
			[]byte{
				0x80, 0, 0, 0, 0, 0, 0, 0, 0, 0x01,
				0x01,
				0x01, 0x13, 0x13, 0x02, 0x00, 0x03, 0x02, 0x01, 0x00, 0x01,
				0x00,
			}},

		{"standing player who never moved: dir none", Tick{Players: []PlayerSnap{snap(0, 1, 1, game.DirNone, 0)}},
			[]byte{
				0x80, 0, 0, 0, 0, 0, 0, 0, 0, 0x01,
				0x01,
				0x00, 0x01, 0x01, 0x00, 0x00, 0x03, 0x02, 0x01, 0x00, 0x01,
				0x00,
			}},

		// Every field has its own value, so swapped fields cannot pass.
		{"each player field in its place", Tick{Players: []PlayerSnap{{
			Slot: 3, X: 1, Y: 19, Dir: game.Up, Progress: 8,
			HP: 1, Range: 5, BombCap: 4, BombsActive: 2, Flags: 0x07,
		}}},
			[]byte{
				0x80, 0, 0, 0, 0, 0, 0, 0, 0, 0x01,
				0x01,
				0x03, 0x01, 0x13, 0x09, 0x08, 0x01, 0x05, 0x04, 0x02, 0x07,
				0x00,
			}},

		{"two players in slot order", Tick{Tick: 4, AckSeq: 3, Players: []PlayerSnap{
			snap(0, 1, 1, game.Down, 0),
			snap(2, 19, 1, game.Left, 8),
		}},
			[]byte{
				0x80, 0x04, 0x00, 0x00, 0x00, 0x03, 0x00, 0x00, 0x00, 0x01,
				0x02,
				0x00, 0x01, 0x01, 0x02, 0x00, 0x03, 0x02, 0x01, 0x00, 0x01, // slot 0, standing, facing down
				0x02, 0x13, 0x01, 0x0B, 0x08, 0x03, 0x02, 0x01, 0x00, 0x01, // slot 2, left (3) | moving (8)
				0x00,
			}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, AppendTick(nil, &tt.tick))
		})
	}
}

func TestAppendTick_AppendsToTheBuffer(t *testing.T) {
	tick := Tick{Tick: 1}

	got := AppendTick([]byte{0xFF}, &tick)

	require.Equal(t, []byte{0xFF, 0x80, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00}, got)
}

func TestAppendTick_ReusedBufferDoesNotAllocate(t *testing.T) {
	// The arena encodes a snapshot 30 times a second: reusing one buffer
	// with buf[:0] must not allocate.
	tick := Tick{Tick: 9, AckSeq: 7, Players: []PlayerSnap{
		snap(0, 1, 1, game.Right, 3), snap(1, 19, 19, game.Up, 0),
		snap(2, 19, 1, game.Left, 8), snap(3, 1, 19, game.Down, 1),
	}}
	buf := make([]byte, 0, 64)

	allocs := testing.AllocsPerRun(1000, func() {
		buf = AppendTick(buf[:0], &tick)
	})

	require.Zero(t, allocs)
}

func TestPutTickAckSeq(t *testing.T) {
	// The arena encodes one frame and each connection patches in its own
	// player's ackSeq: only bytes 5–8 may change.
	frame := exampleFrame()

	PutTickAckSeq(frame, 1234) // 0x000004D2

	want := exampleFrame()
	copy(want[5:9], []byte{0xD2, 0x04, 0x00, 0x00})
	require.Equal(t, want, frame)

	var got Tick
	require.NoError(t, DecodeTick(frame, &got))
	wantTick := exampleTick()
	wantTick.AckSeq = 1234
	require.Equal(t, wantTick, got)
}

func TestDecodeTick_RoundTrip(t *testing.T) {
	// Every Tick AppendTick can write decodes back to itself.
	ticks := []Tick{
		exampleTick(),
		{Tick: 1},
		{Tick: 0xA1B2C3D4, AckSeq: 0x11223344},
		{Players: []PlayerSnap{snap(0, 1, 1, game.DirNone, 0)}},
		{Tick: 4, AckSeq: 3, Players: []PlayerSnap{
			snap(0, 1, 1, game.Down, 0),
			snap(2, 19, 1, game.Left, 8),
		}},
		{Tick: 100, AckSeq: 99, Players: []PlayerSnap{
			snap(0, 1, 1, game.Right, 3), snap(1, 19, 19, game.Up, 1),
			snap(2, 19, 1, game.Left, 8), {Slot: 3, X: 1, Y: 19, Dir: game.Down, Progress: 4,
				HP: 1, Range: 5, BombCap: 4, BombsActive: 2, Flags: 0x07},
		}},
	}
	for _, want := range ticks {
		var got Tick

		err := DecodeTick(AppendTick(nil, &want), &got)

		require.NoError(t, err)
		require.Equal(t, want, got)
	}
}

func TestDecodeTick_ReplacesOldPlayers(t *testing.T) {
	// Decoding into a Tick that still holds the last frame's players must
	// leave only the new frame's players.
	got := Tick{Tick: 50, AckSeq: 40, Players: []PlayerSnap{
		snap(0, 5, 5, game.Up, 2), snap(1, 6, 6, game.Up, 2), snap(3, 7, 7, game.Up, 2),
	}}

	err := DecodeTick(exampleFrame(), &got)

	require.NoError(t, err)
	require.Equal(t, exampleTick(), got)
}

func TestDecodeTick_DoesNotAllocate(t *testing.T) {
	// Bots decode 30 snapshots a second: once t.Players has room for four
	// players, decoding must not allocate.
	frame := AppendTick(nil, &Tick{Tick: 9, AckSeq: 7, Players: []PlayerSnap{
		snap(0, 1, 1, game.Right, 3), snap(1, 19, 19, game.Up, 0),
		snap(2, 19, 1, game.Left, 8), snap(3, 1, 19, game.Down, 1),
	}})
	tick := Tick{Players: make([]PlayerSnap, 0, game.MaxPlayers)}

	allocs := testing.AllocsPerRun(1000, func() {
		_ = DecodeTick(frame, &tick)
	})

	require.Zero(t, allocs)
	require.Len(t, tick.Players, 4, "the frame was really decoded")
}

func TestDecodeTick_RejectsBadFrames(t *testing.T) {
	// Each case breaks exactly one rule; most start from exampleFrame.
	twoPlayers := func(slotA, slotB byte) []byte {
		return []byte{
			0x80, 0, 0, 0, 0, 0, 0, 0, 0, 0x01,
			0x02,
			slotA, 0x01, 0x01, 0x00, 0x00, 0x03, 0x02, 0x01, 0x00, 0x01,
			slotB, 0x13, 0x13, 0x00, 0x00, 0x03, 0x02, 0x01, 0x00, 0x01,
			0x00,
		}
	}
	fivePlayers := []byte{0x80, 0, 0, 0, 0, 0, 0, 0, 0, 0x01, 0x05}
	for slot := range byte(5) {
		fivePlayers = append(fivePlayers, slot, 0x01, 0x01, 0x00, 0x00, 0x03, 0x02, 0x01, 0x00, 0x01)
	}
	fivePlayers = append(fivePlayers, 0x00)

	tests := []struct {
		name  string
		frame []byte
	}{
		// Length and type.
		{"empty", []byte{}},
		{"nil", nil},
		{"only the type", []byte{0x80}},
		{"header cut short: 9 bytes", exampleFrame()[:9]},
		{"type 0x00", withByte(0, 0x00)},
		{"client type CMD", withByte(0, 0x01)},
		{"unknown server type 0x81", withByte(0, 0x81)},
		{"nAliens missing: 21 bytes", exampleFrame()[:21]},
		{"one byte too long: 23 bytes", append(exampleFrame(), 0x00)},
		{"nPlayers 0 but one record follows", withByte(10, 0x00)},
		{"nPlayers 2 but one record follows", withByte(10, 0x02)},
		{"nPlayers 5", fivePlayers},

		// TICK flags.
		{"flags 0: no snapshot", withByte(9, 0x00)},
		{"flags: events bit (reserved in v0)", withByte(9, 0x03)},
		{"flags: reserved bit 7", withByte(9, 0x81)},

		// Slots.
		{"slot 4", withByte(11, 0x04)},
		{"slots out of order", twoPlayers(1, 0)},
		{"same slot twice", twoPlayers(2, 2)},

		// dirMoving and progress.
		{"direction 5", withByte(14, 0x0D)},
		{"direction 7", withByte(14, 0x0F)},
		{"dirMoving reserved bit 4", withByte(14, 0x1C)},
		{"dirMoving reserved bit 7", withByte(14, 0x8C)},
		{"moving bit with progress 0", withByte(15, 0x00)},
		{"progress 3 without the moving bit", withByte(14, 0x04)},
		{"moving with direction none", withByte(14, 0x08)},
		{"progress = TicksPerTile", withByte(15, game.TicksPerTile)},
		{"progress 255", withByte(15, 0xFF)},

		// Player flags and aliens.
		{"player flags reserved bit 3", withByte(20, 0x09)},
		{"player flags reserved bit 7", withByte(20, 0x81)},
		{"nAliens 1 (always 0 in v0)", withByte(21, 0x01)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Start from a full Tick: an error must not leave old or
			// half-decoded data behind.
			got := exampleTick()

			err := DecodeTick(tt.frame, &got)

			require.ErrorIs(t, err, ErrInvalidFrame)
			require.Zero(t, got.Tick)
			require.Zero(t, got.AckSeq)
			require.Empty(t, got.Players)
		})
	}
}

// FuzzDecodeTick feeds random bytes to the decoder. It must never panic,
// and every frame it accepts must be exactly what AppendTick writes for
// the decoded Tick: each message has one valid encoding.
// Run longer with: go test -fuzz=FuzzDecodeTick -fuzztime=30s ./internal/proto
func FuzzDecodeTick(f *testing.F) {
	f.Add(exampleFrame())
	f.Add(AppendTick(nil, &Tick{Tick: 1}))
	f.Add(AppendTick(nil, &Tick{Tick: 4, AckSeq: 3, Players: []PlayerSnap{
		snap(0, 1, 1, game.Down, 0), snap(2, 19, 1, game.Left, 8),
	}}))
	f.Add([]byte{0x80, 0, 0, 0, 0, 0, 0, 0, 0, 0x01, 0xFF})
	f.Add([]byte{0x01})

	f.Fuzz(func(t *testing.T, frame []byte) {
		var tick Tick
		if err := DecodeTick(frame, &tick); err != nil {
			require.ErrorIs(t, err, ErrInvalidFrame)
			return
		}
		require.Equal(t, frame, AppendTick(nil, &tick))
	})
}
