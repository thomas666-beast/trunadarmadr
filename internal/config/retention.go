package config

import (
	"log"
	"os"
	"strconv"
)

// envInt reads a non-negative integer from the environment, or returns def when unset.
func envInt(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		log.Fatalf("%s must be a non-negative integer, got %q", key, v)
	}
	return n
}
