package proto

import (
	"testing"

	"github.com/KarpinskyAndrew/bomberman/server/internal/game"
	"github.com/stretchr/testify/require"
)

// Every CMD frame below is: type 0x01, count 0x01, seq (u32 LE), bits.
// bits = direction (bits 0–2) | bomb (bit 3, 0x08).
func TestAppendCmd(t *testing.T) {
	tests := []struct {
		name string
		cmd  game.Command
		want []byte
	}{
		{"no key, no bomb", game.Command{},
			[]byte{0x01, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00}},

		// Directions without a bomb: bits is just the direction value.
		{"up", game.Command{Seq: 258, Dir: game.Up},
			[]byte{0x01, 0x01, 0x02, 0x01, 0x00, 0x00, 0x01}},
		{"down", game.Command{Seq: 258, Dir: game.Down},
			[]byte{0x01, 0x01, 0x02, 0x01, 0x00, 0x00, 0x02}},
		{"left", game.Command{Seq: 258, Dir: game.Left},
			[]byte{0x01, 0x01, 0x02, 0x01, 0x00, 0x00, 0x03}},
		{"right", game.Command{Seq: 258, Dir: game.Right},
			[]byte{0x01, 0x01, 0x02, 0x01, 0x00, 0x00, 0x04}},

		// With a bomb: bit 3 (0x08) is OR-ed onto the direction.
		{"up with bomb", game.Command{Seq: 258, Dir: game.Up, Bomb: true},
			[]byte{0x01, 0x01, 0x02, 0x01, 0x00, 0x00, 0x09}},
		{"down with bomb", game.Command{Seq: 258, Dir: game.Down, Bomb: true},
			[]byte{0x01, 0x01, 0x02, 0x01, 0x00, 0x00, 0x0A}},
		{"left with bomb", game.Command{Seq: 258, Dir: game.Left, Bomb: true},
			[]byte{0x01, 0x01, 0x02, 0x01, 0x00, 0x00, 0x0B}},
		{"right with bomb", game.Command{Seq: 258, Dir: game.Right, Bomb: true},
			[]byte{0x01, 0x01, 0x02, 0x01, 0x00, 0x00, 0x0C}},
		{"bomb with no direction", game.Command{Seq: 258, Bomb: true},
			[]byte{0x01, 0x01, 0x02, 0x01, 0x00, 0x00, 0x08}},

		// All four seq bytes differ, so a wrong byte order or a cut-off
		// number cannot pass.
		{"seq is little-endian", game.Command{Seq: 0xA1B2C3D4},
			[]byte{0x01, 0x01, 0xD4, 0xC3, 0xB2, 0xA1, 0x00}},
		{"largest seq", game.Command{Seq: 0xFFFFFFFF, Dir: game.Left},
			[]byte{0x01, 0x01, 0xFF, 0xFF, 0xFF, 0xFF, 0x03}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, AppendCmd(nil, tt.cmd))
		})
	}
}

func TestAppendCmd_AppendsToTheBuffer(t *testing.T) {
	// What is already in buf stays; the frame is added after it.
	buf := []byte{0xFF}

	got := AppendCmd(buf, game.Command{Seq: 1, Dir: game.Right})

	require.Equal(t, []byte{0xFF, 0x01, 0x01, 0x01, 0x00, 0x00, 0x00, 0x04}, got)
}

func TestDecodeCmd_RoundTrip(t *testing.T) {
	// Every command AppendCmd can write decodes back to itself.
	cmds := []game.Command{
		{},
		{Seq: 258, Dir: game.Up},
		{Seq: 258, Dir: game.Down, Bomb: true},
		{Seq: 7, Dir: game.Left},
		{Seq: 0xA1B2C3D4, Dir: game.Right, Bomb: true},
		{Seq: 0xFFFFFFFF, Bomb: true},
	}
	for _, cmd := range cmds {
		got, n, err := DecodeCmd(AppendCmd(nil, cmd))

		require.NoError(t, err)
		require.Equal(t, []game.Command{cmd}, got[:n])
	}
}

func TestDecodeCmd_ThreeCommandsComeBackOldestFirst(t *testing.T) {
	// count = 3 (WebTransport redundancy): the frame lists the newest
	// command first; the decoder returns them oldest first, the order the
	// arena applies them in.
	frame := []byte{
		0x01, 0x03,
		0x0A, 0x00, 0x00, 0x00, 0x0C, // seq 10, right + bomb (newest)
		0x09, 0x00, 0x00, 0x00, 0x04, // seq 9, right
		0x08, 0x00, 0x00, 0x00, 0x00, // seq 8, no key
	}

	got, n, err := DecodeCmd(frame)

	require.NoError(t, err)
	require.Equal(t, []game.Command{
		{Seq: 8},
		{Seq: 9, Dir: game.Right},
		{Seq: 10, Dir: game.Right, Bomb: true},
	}, got[:n])
}

func TestDecodeCmd_TwoCommandsComeBackOldestFirst(t *testing.T) {
	frame := []byte{
		0x01, 0x02,
		0x05, 0x00, 0x00, 0x00, 0x01, // seq 5, up (newest)
		0x04, 0x00, 0x00, 0x00, 0x02, // seq 4, down
	}

	got, n, err := DecodeCmd(frame)

	require.NoError(t, err)
	require.Equal(t, []game.Command{
		{Seq: 4, Dir: game.Down},
		{Seq: 5, Dir: game.Up},
	}, got[:n])
}

func TestDecodeCmd_RejectsBadFrames(t *testing.T) {
	tests := []struct {
		name  string
		frame []byte
	}{
		{"empty", []byte{}},
		{"nil", nil},
		{"only the type", []byte{0x01}},
		{"type 0x00", []byte{0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00}},
		{"server type TICK", []byte{0x80, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00}},
		{"too short: 6 bytes", []byte{0x01, 0x01, 0x00, 0x00, 0x00, 0x00}},
		{"too long: 8 bytes with count 1", []byte{0x01, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00}},
		{"count 0", []byte{0x01, 0x00}},
		{"count 4", append([]byte{0x01, 0x04}, make([]byte, 4*5)...)},
		{"count 3 but only one command", []byte{0x01, 0x03, 0x00, 0x00, 0x00, 0x00, 0x00}},
		{"direction 5", []byte{0x01, 0x01, 0x00, 0x00, 0x00, 0x00, 0x05}},
		{"direction 7 with bomb", []byte{0x01, 0x01, 0x00, 0x00, 0x00, 0x00, 0x0F}},
		{"reserved bit 4 set", []byte{0x01, 0x01, 0x00, 0x00, 0x00, 0x00, 0x10}},
		{"reserved bit 7 set", []byte{0x01, 0x01, 0x00, 0x00, 0x00, 0x00, 0x84}},
		{"bad bits in an older command", []byte{
			0x01, 0x02,
			0x02, 0x00, 0x00, 0x00, 0x04,
			0x01, 0x00, 0x00, 0x00, 0x06, // direction 6
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, n, err := DecodeCmd(tt.frame)

			require.ErrorIs(t, err, ErrInvalidFrame)
			require.Zero(t, n)
			require.Equal(t, [maxCmdCount]game.Command{}, got, "no half-decoded commands on error")
		})
	}
}

func TestDecodeCmd_DoesNotAllocate(t *testing.T) {
	// The server decodes 60 commands a second per player.
	frame := AppendCmd(nil, game.Command{Seq: 7, Dir: game.Up, Bomb: true})

	allocs := testing.AllocsPerRun(1000, func() {
		_, _, _ = DecodeCmd(frame)
	})

	require.Zero(t, allocs)
}

// FuzzDecodeCmd feeds random bytes to the decoder. It must never panic, it
// must return exactly count commands for every frame it accepts, and every
// accepted frame with count 1 must be exactly what AppendCmd writes for the
// decoded command.
// Run longer with: go test -fuzz=FuzzDecodeCmd -fuzztime=30s ./internal/proto
func FuzzDecodeCmd(f *testing.F) {
	f.Add(AppendCmd(nil, game.Command{}))
	f.Add(AppendCmd(nil, game.Command{Seq: 258, Dir: game.Right, Bomb: true}))
	f.Add([]byte{0x01, 0x03, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0})
	f.Add([]byte{0x80})

	f.Fuzz(func(t *testing.T, frame []byte) {
		cmds, n, err := DecodeCmd(frame)
		if err != nil {
			require.ErrorIs(t, err, ErrInvalidFrame)
			return
		}
		require.Equal(t, int(frame[1]), n)
		if n == 1 {
			require.Equal(t, frame, AppendCmd(nil, cmds[0]))
		}
	})
}

func TestAppendCmd_ReusedBufferDoesNotAllocate(t *testing.T) {
	// The client and the bots send 60 commands a second: reusing one
	// buffer with buf[:0] must not allocate.
	buf := make([]byte, 0, 16)
	cmd := game.Command{Seq: 7, Dir: game.Up, Bomb: true}

	allocs := testing.AllocsPerRun(1000, func() {
		buf = AppendCmd(buf[:0], cmd)
	})

	require.Zero(t, allocs)
}
