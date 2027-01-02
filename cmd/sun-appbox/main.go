package main

import (
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"sun-appbox/internal/admin"
	"sun-appbox/internal/cli"
	"sun-appbox/internal/config"
	"sun-appbox/internal/server"
	"sun-appbox/internal/version"
)

func main() {
	opts, err := cli.Parse(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		cli.Usage(os.Stderr, "")
		os.Exit(2)
	}
	switch opts.Command {
	case cli.Version:
		fmt.Println(version.Current())
		return
	case cli.Help:
		cli.Usage(os.Stdout, opts.Topic)
		return
	}
	cfgOpts := config.Options{
		ConfigDir:  opts.ConfigDir,
		ConfigPath: opts.ConfigFile,
	}
	switch opts.Command {
	case cli.Start:
		cfg, err := config.Prepare(cfgOpts)
		if err != nil {
			fatal(err)
		}
		start(cfg)
	case cli.ConfigCheck:
		cfg, err := config.Check(cfgOpts)
		if err != nil {
			fatal(err)
		}
		fmt.Print(config.Summary(cfg))
	case cli.ConfigReset:
		if _, err := config.ResetConfig(cfgOpts, os.Stdin, os.Stdout); err != nil {
			fatal(err)
		}
	case cli.AdminResetPassword:
		cfg, err := config.Load(cfgOpts)
		if err != nil {
			fatal(err)
		}
		if err := admin.ResetPassword(cfg, os.Stdin, os.Stdout); err != nil {
			fatal(err)
		}
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}

func start(cfg config.Config) {
	if cfg.Storage.WebDir != "" {
		if _, err := os.Stat(filepath.Join(cfg.Storage.WebDir, "index.html")); err != nil {
			fatal(err)
		}
	}
	router, err := server.NewWithConfig(cfg)
	if err != nil {
		fatal(err)
	}
	srv := http.Server{
		Addr:              cfg.Server.Address,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       5 * time.Minute,
		IdleTimeout:       time.Minute,
	}
	if cfg.Log.Level == "warn" || cfg.Log.Level == "error" {
		log.SetOutput(io.Discard)
	} else {
		if cfg.Log.Level == "debug" {
			log.Print(config.Summary(cfg))
		}
		log.Printf("SunAppBox http://%s", cfg.Server.Address)
	}
	err = srv.ListenAndServe()
	router.Close()
	fatal(err)
}
