package main

import (
	"context"
	"log"
	"math/rand/v2"
	"net/http"
	"time"

	"github.com/KarpinskyAndrew/bomberman/server/internal/arena"
	"github.com/KarpinskyAndrew/bomberman/server/internal/game"
	"github.com/KarpinskyAndrew/bomberman/server/internal/transport/ws"
)

// Sprint 2 runs one fixed arena: its map is generated once at startup.
const (
	mapSize          = 17
	softWallPermille = 650
)

func main() {
	seed := uint64(time.Now().UnixNano())
	rng := rand.New(rand.NewPCG(seed, 0))
	grid := game.GenerateMap(game.MapConfig{
		Size:             mapSize,
		Players:          game.MaxPlayers, // keep all four spawn corners free
		SoftWallPermille: softWallPermille,
	}, rng)

	a := arena.New(grid)
	go a.Run(context.Background()) // runs until the process exits

	mux := http.NewServeMux()
	mux.Handle("GET /play", ws.NewHandler(a))

	log.Printf("gameserver listening on :8081 (map seed %d)", seed)
	log.Fatal(http.ListenAndServe(":8081", mux))
}
