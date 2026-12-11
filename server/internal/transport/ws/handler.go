package ws

import (
	"net/http"

	"github.com/KarpinskyAndrew/bomberman/server/internal/arena"
	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

// Handler seats every WebSocket client in one shared arena.
type Handler struct {
	arena *arena.Arena
}

// NewHandler returns a Handler for arena a.
func NewHandler(a *arena.Arena) *Handler {
	return &Handler{arena: a}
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

	ctx := conn.CloseRead(r.Context())
	<-ctx.Done()
}
