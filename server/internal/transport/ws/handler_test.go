package ws

import (
	"context"
	"math/rand/v2"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/KarpinskyAndrew/bomberman/server/internal/arena"
	"github.com/KarpinskyAndrew/bomberman/server/internal/game"
	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/stretchr/testify/require"
)

// testGrid is a fixed 15×15 map with all four spawn corners free.
func testGrid() game.Grid {
	rng := rand.New(rand.NewPCG(1, 0))
	return game.GenerateMap(game.MapConfig{Size: 15, Players: game.MaxPlayers, SoftWallPermille: 650}, rng)
}

// startArenaServer runs an arena on testGrid and a test server with a Handler
// for it. It returns the server's ws:// URL and the grid the arena got, which
// is what every client's arena_state must show.
func startArenaServer(t *testing.T) (string, game.Grid) {
	t.Helper()
	g := testGrid()
	a := arena.New(g)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go a.Run(ctx)

	srv := httptest.NewServer(NewHandler(a))
	t.Cleanup(srv.Close)
	return "ws" + strings.TrimPrefix(srv.URL, "http"), g
}

// dialArena connects one client. The connection closes when the test ends
// (t.Cleanup), so the client keeps its seat for the whole test.
func dialArena(ctx context.Context, t *testing.T, url string) *websocket.Conn {
	t.Helper()
	conn, _, err := websocket.Dial(ctx, url, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.CloseNow() })
	return conn
}

func TestHandler_EachClientGetsTheMapAndItsOwnSlot(t *testing.T) {
	url, g := startArenaServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	want := NewArenaState(g, 0) // only its Tiles are compared

	// One client after the other, each reading its arena_state before the
	// next dials, so the joins reach the arena in this order.
	for slot := range game.MaxPlayers {
		conn := dialArena(ctx, t, url)

		var got ArenaState
		require.NoError(t, wsjson.Read(ctx, conn, &got))

		require.Equal(t, "arena_state", got.Type)
		require.Equal(t, slot, got.Slot, "client %d", slot)
		require.Equal(t, g.Size, got.Size)
		require.Equal(t, want.Tiles, got.Tiles, "every client gets the arena's map")
	}
}

func TestHandler_FullArenaClosesTheConnection(t *testing.T) {
	// The upgrade succeeds and then the server closes with 1013 "try again
	// later": a browser sees a close code, but never an HTTP error status.
	url, _ := startArenaServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for range game.MaxPlayers {
		var state ArenaState
		require.NoError(t, wsjson.Read(ctx, dialArena(ctx, t, url), &state))
	}

	fifth := dialArena(ctx, t, url)
	var state ArenaState
	err := wsjson.Read(ctx, fifth, &state)

	require.Error(t, err)
	require.Equal(t, websocket.StatusTryAgainLater, websocket.CloseStatus(err))
}
