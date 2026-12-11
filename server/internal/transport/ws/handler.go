package ws

import (
	"context"
	"net/http"
	"time"

	"github.com/KarpinskyAndrew/bomberman/server/internal/arena"
	"github.com/KarpinskyAndrew/bomberman/server/internal/proto"
	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

// writeTimeout is how long one frame may take to reach the client. A client
// that is slower than this is dropped (S&N §3.4).
const writeTimeout = 2 * time.Second

// Handler seats every WebSocket client in one shared arena.
type Handler struct {
	arena *arena.Arena
}

// NewHandler returns a Handler for arena a.
func NewHandler(a *arena.Arena) *Handler {
	return &Handler{arena: a}
}

// writeLoop sends the seat's snapshots to the client until ctx is cancelled
// or a write fails.
func writeLoop(ctx context.Context, conn *websocket.Conn, seat *arena.Seat) error {
	buf := make([]byte, 0, proto.MaxTickSize) // reused for every frame: no allocation per frame

	for {
		select {
		case <-ctx.Done():
			return ctx.Err() // the connection is ending
		case <-seat.Ready():
		}

		var ok bool
		buf, ok = seat.Take(buf)
		if !ok {
			continue // a wake-up whose frame an earlier Take already copied
		}

		writeCtx, cancel := context.WithTimeout(ctx, writeTimeout)
		err := conn.Write(writeCtx, websocket.MessageBinary, buf)
		cancel() // free the timer now: a defer would wait for the function to end
		if err != nil {
			return err
		}
	}
}

// ServeHTTP upgrades the request, joins the arena and sends arena_state with
// the client's slot and the map from its Seat. The client keeps its seat until
// it disconnects.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer func() { _ = conn.CloseNow() }()

	seat, err := h.arena.Join(r.Context())
	if err != nil {
		// 1013: the browser sees it as event.code in onclose.
		_ = conn.Close(websocket.StatusTryAgainLater, "arena full")
		return
	}
	defer seat.Leave()

	state := NewArenaState(seat.Grid(), seat.Slot())
	if err := wsjson.Write(r.Context(), conn, state); err != nil {
		return // the client is gone: the defers give the slot back and close
	}

	// Placeholder until the reader (6c): CloseRead reads and drops everything
	// in the background, and its ctx is cancelled when the connection closes.
	ctx, cancel := context.WithCancel(conn.CloseRead(r.Context()))
	defer cancel()

	writerDone := make(chan struct{})
	go func() {
		defer close(writerDone)
		defer cancel() // the writer failed (slow client): end the connection
		_ = writeLoop(ctx, conn, seat)
	}()

	<-ctx.Done() // client gone, or the writer failed
	<-writerDone // wait: no goroutine outlives the handler
}
