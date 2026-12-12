package config

import (
	"flag"
	"os"
)

// Config holds the runtime configuration for the class daemon.
type Config struct {
	Addr   string
	DBPath string
}

// Load reads flags first, then environment, then defaults.
//
//	losd -addr 0.0.0.0:8787 -db data/losd.db
//	LOSD_ADDR / LOSD_DB
func Load(args []string) Config {
	fs := flag.NewFlagSet("losd", flag.ContinueOnError)
	addr := fs.String("addr", env("LOSD_ADDR", "0.0.0.0:8787"), "listen address")
	dbPath := fs.String("db", env("LOSD_DB", "data/losd.db"), "sqlite database path")
	_ = fs.Parse(args)

	return Config{Addr: *addr, DBPath: *dbPath}
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
