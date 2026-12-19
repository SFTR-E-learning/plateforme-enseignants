package main

import (
	"log"
	"net/http"
	"os"

	"plateforme/internal/server"
	"plateforme/internal/store"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	dataDir := os.Getenv("DATA_DIR")
	if dataDir == "" {
		dataDir = "./data"
	}
	st, err := store.Open(dataDir + "/db.json")
	if err != nil {
		log.Fatalf("store: %v", err)
	}
	app := server.NewApp(st, dataDir)
	if err := app.ValidateBoot(); err != nil {
		log.Fatalf("refus de demarrer: %v", err)
	}
	if os.Getenv("SEED_DEMO") == "true" {
		app.Seed()
	}
	srv := &http.Server{Addr: ":" + port, Handler: app.Routes()}
	log.Printf("plateforme dz a demarre sur le port %s", port)
	log.Fatal(srv.ListenAndServe())
}
