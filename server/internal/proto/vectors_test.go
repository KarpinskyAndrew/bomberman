package proto

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/KarpinskyAndrew/bomberman/server/internal/game"
	"github.com/stretchr/testify/require"
)

// vectorDir is protocol/testdata/codec as seen from this folder:
// go test runs each package's tests in the package's own folder.
const vectorDir = "../../../protocol/testdata/codec"

// cmdVector is one entry of cmd.json (PROTOCOL.md §5).
type cmdVector struct {
	Name string         `json:"name"`
	Hex  string         `json:"hex"`
	Cmds []game.Command `json:"cmds"`
}

type cmdVectorFile struct {
	Valid   []cmdVector `json:"valid"`
	Invalid []cmdVector `json:"invalid"`
}

// tickVector is one entry of tick.json (PROTOCOL.md §5). The player keys
// ("slot", "ackSeq", "bombsActive", …) match PlayerSnap's and Tick's
// fields case-insensitively, so PlayerSnap needs no JSON tags.
type tickVector struct {
	Name    string       `json:"name"`
	Hex     string       `json:"hex"`
	Tick    uint32       `json:"tick"`
	AckSeq  uint32       `json:"ackSeq"`
	Players []PlayerSnap `json:"players"` // in slot order; empty for invalid entries
}

type tickVectorFile struct {
	Valid   []tickVector `json:"valid"`
	Invalid []tickVector `json:"invalid"`
}

// loadVectors reads protocol/testdata/codec/<name> into v. A key that
// matches no field (a typo such as "sqe") fails the test instead of
// silently leaving that field at zero.
func loadVectors(t *testing.T, name string, v any) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(vectorDir, name))
	require.NoError(t, err)

	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()

	require.NoError(t, dec.Decode(v))
}

// hexBytes turns "01 01 0c" into []byte{0x01, 0x01, 0x0c}.
func hexBytes(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(strings.ReplaceAll(s, " ", ""))
	require.NoError(t, err)
	return b
}

func TestCmdVectors(t *testing.T) {
	var file cmdVectorFile
	loadVectors(t, "cmd.json", &file)

	// A misspelled "valid" key would leave the list empty and the test
	// would pass having checked nothing.
	require.NotEmpty(t, file.Valid)
	require.NotEmpty(t, file.Invalid)

	for _, v := range file.Valid {
		t.Run("valid/"+v.Name, func(t *testing.T) {
			frame := hexBytes(t, v.Hex)

			cmds, n, err := DecodeCmd(frame)
			require.NoError(t, err)
			// The file lists commands newest first; DecodeCmd returns oldest first.
			want := slices.Clone(v.Cmds)
			slices.Reverse(want)
			require.Equal(t, want, cmds[:n])

			// AppendCmd writes one command only, so longer frames are decode-only.
			if len(v.Cmds) == 1 {
				require.Equal(t, frame, AppendCmd(nil, v.Cmds[0]))
			}
		})
	}

	for _, v := range file.Invalid {
		t.Run("invalid/"+v.Name, func(t *testing.T) {
			_, n, err := DecodeCmd(hexBytes(t, v.Hex))
			require.ErrorIs(t, err, ErrInvalidFrame)
			require.Zero(t, n)
		})
	}
}

func TestTickVectors(t *testing.T) {
	var file tickVectorFile
	loadVectors(t, "tick.json", &file)
	// A misspelled "valid" key would leave the list empty and the test
	// would pass having checked nothing.
	require.NotEmpty(t, file.Valid)
	require.NotEmpty(t, file.Invalid)

	for _, v := range file.Valid {
		t.Run("valid/"+v.Name, func(t *testing.T) {
			frame := hexBytes(t, v.Hex)
			want := Tick{Tick: v.Tick, AckSeq: v.AckSeq, Players: v.Players}

			// Decode the way bots and the client do: into a Tick whose
			// Players already has room. That also keeps "no players" an
			// empty slice, not nil, like JSON's "players": [].
			got := Tick{Players: make([]PlayerSnap, 0, game.MaxPlayers)}
			require.NoError(t, DecodeTick(frame, &got))
			require.Equal(t, want, got)

			require.Equal(t, frame, AppendTick(nil, &want))
		})
	}

	for _, v := range file.Invalid {
		t.Run("invalid/"+v.Name, func(t *testing.T) {
			var got Tick
			err := DecodeTick(hexBytes(t, v.Hex), &got)
			require.ErrorIs(t, err, ErrInvalidFrame)
		})
	}
}
