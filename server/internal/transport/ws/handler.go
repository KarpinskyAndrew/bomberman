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

// maxFrameSize is the largest frame a client may send (S&N §3.4). A bigger
// one closes the connection with 1009.
const maxFrameSize = 1024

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

// readLoop reads the client's CMD frames and pushes their commands into the
// seat's ring until ctx is cancelled or a read fails. It drops commands whose
// seq is not newer than the last one it pushed (PROTOCOL.md §2.1).
func readLoop(ctx context.Context, conn *websocket.Conn, seat *arena.Seat) error {
	var lastSeq uint32

	for {
		typ, frame, err := conn.Read(ctx)
		if err != nil {
			return err // client gone, frame too big or ctx cancelled
		}
		if typ != websocket.MessageBinary {
			continue // v0: drop it
		}
		cmds, n, err := proto.DecodeCmd(frame)
		if err != nil {
			continue // invalid frame: drop it the same way
		}
		for _, c := range cmds[:n] { // oldest first
			if c.Seq <= lastSeq {
				continue // a duplicate or an old command
			}
			if !seat.Push(c) {
				break // ring full: the client sends faster than 1 command per tick
			}
			lastSeq = c.Seq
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

	conn.SetReadLimit(maxFrameSize)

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

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	writerDone := make(chan struct{})
	go func() {
		defer close(writerDone)
		defer cancel() // the writer failed (slow client): end the connection
		_ = writeLoop(ctx, conn, seat)
	}()

	_ = readLoop(ctx, conn, seat) // the reader runs on the handler goroutine
	cancel()                      // reader done: stop the writer
	<-writerDone                  // wait: no goroutine outlives the handler
} // the deferred seat.Leave runs now: nothing touches the seat anymore
