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
	"github.com/KarpinskyAndrew/bomberman/server/internal/proto"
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

func TestHandler_SendsTickFramesAfterArenaState(t *testing.T) {
	url, g := startArenaServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn := dialArena(ctx, t, url)
	var state ArenaState
	require.NoError(t, wsjson.Read(ctx, conn, &state))
	spawn := game.SpawnPoint(g.Size, state.Slot)

	// Two frames: the writer keeps sending, not just once. A snapshot comes
	// every 2nd tick (33 ms), so a second per frame is plenty.
	var prevTick uint32
	for i := range 2 {
		readCtx, cancelRead := context.WithTimeout(ctx, time.Second)
		typ, frame, err := conn.Read(readCtx)
		cancelRead()
		require.NoError(t, err, "frame %d", i)

		require.Equal(t, websocket.MessageBinary, typ)
		var msg proto.Tick
		require.NoError(t, proto.DecodeTick(frame, &msg))
		require.Greater(t, msg.Tick, prevTick, "ticks go forward")
		prevTick = msg.Tick
		require.Len(t, msg.Players, 1, "only this client is in the arena")
		require.Equal(t, uint8(state.Slot), msg.Players[0].Slot)
		require.Equal(t, uint8(spawn.X), msg.Players[0].X, "standing on its spawn")
		require.Equal(t, uint8(spawn.Y), msg.Players[0].Y)
	}
}

// joinArena dials one client and reads its arena_state.
func joinArena(ctx context.Context, t *testing.T, url string) (*websocket.Conn, ArenaState) {
	t.Helper()
	conn := dialArena(ctx, t, url)
	var state ArenaState
	require.NoError(t, wsjson.Read(ctx, conn, &state))
	return conn, state
}

// sendCmd sends one command as a CMD frame.
func sendCmd(ctx context.Context, t *testing.T, conn *websocket.Conn, c game.Command) {
	t.Helper()
	require.NoError(t, conn.Write(ctx, websocket.MessageBinary, proto.AppendCmd(nil, c)))
}

// readTickUntil reads TICK frames until one satisfies done and returns it. It
// fails if none does within a second (30 snapshots).
func readTickUntil(ctx context.Context, t *testing.T, conn *websocket.Conn, done func(proto.Tick) bool) proto.Tick {
	t.Helper()
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	for {
		typ, frame, err := conn.Read(ctx)
		require.NoError(t, err, "no matching TICK arrived")
		require.Equal(t, websocket.MessageBinary, typ)
		var msg proto.Tick
		require.NoError(t, proto.DecodeTick(frame, &msg))
		if done(msg) {
			return msg
		}
	}
}

// acked reports whether a TICK acknowledges seq.
func acked(seq uint32) func(proto.Tick) bool {
	return func(msg proto.Tick) bool { return msg.AckSeq == seq }
}

func TestHandler_CommandMovesThePlayer(t *testing.T) {
	url, g := startArenaServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, state := joinArena(ctx, t, url)
	spawn := game.SpawnPoint(g.Size, state.Slot) // slot 0: (1,1), and (2,1) is always free

	sendCmd(ctx, t, conn, game.Command{Seq: 1, Dir: game.Right})

	msg := readTickUntil(ctx, t, conn, acked(1))
	p := msg.Players[0]
	require.Equal(t, game.Right, p.Dir)
	require.True(t, p.Progress > 0 || int(p.X) > spawn.X, "the player walks right: %+v", p)
}

func TestHandler_StaleSeqIsDropped(t *testing.T) {
	// The arena never checks seq: each tick it pops one command, holds it and
	// reports its seq as ackSeq. So the reader must drop every seq at or below
	// the last one it pushed (PROTOCOL.md §2.1).
	url, _ := startArenaServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, _ := joinArena(ctx, t, url)

	sendCmd(ctx, t, conn, game.Command{Seq: 5, Dir: game.Right})
	sendCmd(ctx, t, conn, game.Command{Seq: 3, Dir: game.Down})
	sendCmd(ctx, t, conn, game.Command{Seq: 5, Dir: game.Down}) // a duplicate

	readTickUntil(ctx, t, conn, acked(5))
	for range 10 { // ~330 ms: the arena has long consumed anything in the ring
		msg := readTickUntil(ctx, t, conn, func(proto.Tick) bool { return true })
		require.Equal(t, uint32(5), msg.AckSeq)
		require.Equal(t, game.Right, msg.Players[0].Dir)
	}
}

func TestHandler_InvalidFramesAreDropped(t *testing.T) {
	// v0 drops a bad frame and keeps the connection. Closing for repeated
	// offenses comes with rate limits (S&N §3.4).
	url, _ := startArenaServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, _ := joinArena(ctx, t, url)

	require.NoError(t, conn.Write(ctx, websocket.MessageText, []byte(`{"type":"hello"}`)))
	require.NoError(t, conn.Write(ctx, websocket.MessageBinary, []byte{0x7F})) // unknown type
	sendCmd(ctx, t, conn, game.Command{Seq: 1, Dir: game.Right})

	readTickUntil(ctx, t, conn, acked(1))
}

func TestHandler_OversizedFrameClosesTheConnection(t *testing.T) {
	// S&N §3.4: frames are at most 1 KiB. The library enforces the limit and
	// closes with 1009 "message too big".
	url, _ := startArenaServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, _ := joinArena(ctx, t, url)

	_ = conn.Write(ctx, websocket.MessageBinary, make([]byte, 2048)) // may fail once the server closes

	var err error
	for err == nil { // skip the TICKs sent before the close
		_, _, err = conn.Read(ctx)
	}
	require.Equal(t, websocket.StatusMessageTooBig, websocket.CloseStatus(err))
}

func TestHandler_DisconnectFreesTheSlot(t *testing.T) {
	url, _ := startArenaServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	a, stateA := joinArena(ctx, t, url)
	b, _ := joinArena(ctx, t, url)
	require.Equal(t, 0, stateA.Slot)

	require.NoError(t, a.Close(websocket.StatusNormalClosure, "bye"))

	// No sleep: B's snapshots show when the arena has handled A's leave. A
	// client that dialed before that could get slot 2 instead.
	readTickUntil(ctx, t, b, func(msg proto.Tick) bool {
		return len(msg.Players) == 1 && msg.Players[0].Slot == 1
	})
	_, stateC := joinArena(ctx, t, url)
	require.Equal(t, 0, stateC.Slot, "the next client gets A's slot")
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
