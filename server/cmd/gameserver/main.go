package main

import (
	"context"
	"flag"
	"log"
	"math/rand/v2"
	"net/http"
	"os"
	"time"

	"github.com/KarpinskyAndrew/bomberman/server/internal/arena"
	"github.com/KarpinskyAndrew/bomberman/server/internal/game"
	"github.com/KarpinskyAndrew/bomberman/server/internal/transport/static"
	"github.com/KarpinskyAndrew/bomberman/server/internal/transport/ws"
)

// Sprint 2 runs one fixed arena: its map is generated once at startup.
const (
	mapSize          = 17
	softWallPermille = 650
)

func main() {
	addr := flag.String("addr", ":8081", "address to listen on")
	webDir := flag.String("web", "", "folder with the built web app (web/dist); empty: serve only /play, as with the Vite dev server")
	flag.Parse()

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
	if *webDir != "" {
		if _, err := os.Stat(*webDir + "/index.html"); err != nil {
			log.Fatalf("-web %s: no built app there (run npm run build in web/): %v", *webDir, err)
		}
		mux.Handle("GET /", static.Handler(os.DirFS(*webDir))) // everything except /play
		log.Printf("serving the web app from %s", *webDir)
	}

	log.Printf("gameserver listening on %s (map seed %d)", *addr, seed)
	log.Fatal(http.ListenAndServe(*addr, mux))
}
