// Package config reads service configuration from the environment.
package config

import "os"

// Config holds runtime configuration.
type Config struct {
	Addr      string
	DBPath    string
	StaticDir string
}

// Load reads configuration from environment variables with sensible defaults.
func Load() Config {
	return Config{
		Addr:      getenv("ADDR", ":8080"),
		DBPath:    getenv("DB_PATH", "resolver.db"),
		StaticDir: getenv("STATIC_DIR", "./web"),
	}
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
