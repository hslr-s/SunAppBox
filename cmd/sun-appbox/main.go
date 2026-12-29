package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"sun-appbox/internal/config"
	"sun-appbox/internal/server"
)

func main() {
	cfg := config.Load()
	if cfg.WebDir != "" {
		if _, err := os.Stat(filepath.Join(cfg.WebDir, "index.html")); err != nil {
			log.Fatal(err)
		}
	}
	router, err := server.NewWithDatabase(cfg.WebDir, cfg.DataDir, cfg.MySQLDSN)
	if err != nil {
		log.Fatal(err)
	}
	srv := http.Server{Addr: cfg.Address, Handler: router, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 5 * time.Minute, IdleTimeout: time.Minute}
	log.Printf("Sun-AppBox http://%s", cfg.Address)
	err = srv.ListenAndServe()
	router.Close()
	log.Fatal(err)
}
