package main

import (
	"log"
	"net/http"

	"maptrix/internal/app"
	"maptrix/internal/db"
)

func main() {
	cfg := app.LoadConfig()

	dbConn, err := db.Open(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db open: %v", err)
	}
	defer dbConn.Close()

	srv, err := app.NewServer(cfg, dbConn)
	if err != nil {
		log.Fatalf("server init: %v", err)
	}

	log.Printf("listening on %s", cfg.Addr)
	if err := http.ListenAndServe(cfg.Addr, srv.Routes()); err != nil {
		log.Fatalf("listen: %v", err)
	}
}
