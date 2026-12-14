package main

import (
	"log"
	"net/http"

	"github.com/naman47vyas/faf-du-proxies/internal/fleet"
)

func main() {
	registry := fleet.NewRegistry()
	server := fleet.NewServer(registry)

	mux := http.NewServeMux()
	server.Routes(mux)

	addr := ":8080"
	log.Printf("fleet manager listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}
