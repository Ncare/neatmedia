package main

import (
	"log"
	"net/http"
	"os"

	"neatmedia/internal/config"
	"neatmedia/internal/organizer"
	"neatmedia/internal/server"
)

func main() {
	addr := os.Getenv("NEATMEDIA_ADDR")
	if addr == "" {
		addr = ":8090"
	}

	store, err := config.NewStore("")
	if err != nil {
		log.Fatalf("init config: %v", err)
	}
	engine := organizer.NewEngine(store)

	srv := server.New(server.Options{
		Mode:   "server",
		Store:  store,
		Engine: engine,
	})

	log.Printf("NeatMedia Web Server listening on http://0.0.0.0%s (config: %s)", addr, store.Path())
	if err := http.ListenAndServe(addr, srv.Handler()); err != nil {
		log.Fatal(err)
	}
}
