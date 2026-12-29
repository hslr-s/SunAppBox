package config

import "os"

type Config struct {
	MySQLDSN string
	Address  string
	WebDir   string
	DataDir  string
}

func Load() Config {
	addr := os.Getenv("APPBOX_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	root := os.Getenv("APPBOX_DATA")
	if root == "" {
		root = "data"
	}
	return Config{MySQLDSN: os.Getenv("APPBOX_MYSQL_DSN"), DataDir: root, Address: addr, WebDir: os.Getenv("APPBOX_WEB_DIR")}
}
