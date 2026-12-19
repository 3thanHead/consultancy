// Package config loads service configuration from environment variables.
package config

import (
	"net"
	"os"
	"strconv"
	"time"
)

// Config holds settings shared by every service.
type Config struct {
	ServiceName     string
	Env             string
	ListenHost      string
	Port            int
	LogLevel        string
	DatabaseURL     Secret
	ShutdownTimeout time.Duration
}

// Load reads configuration from the environment, falling back to defaults.
// defaultPort is used when PORT is unset.
func Load(serviceName string, defaultPort int) Config {
	return Config{
		ServiceName:     serviceName,
		Env:             String("APP_ENV", "development"),
		ListenHost:      String("LISTEN_HOST", ""),
		Port:            Int("PORT", defaultPort),
		LogLevel:        String("LOG_LEVEL", "info"),
		DatabaseURL:     SecretString("DATABASE_URL", ""),
		ShutdownTimeout: Duration("SHUTDOWN_TIMEOUT", 10*time.Second),
	}
}

// Addr is the address the service listens on: LISTEN_HOST and the port.
// An empty LISTEN_HOST, the default, listens on every interface, as Cloud
// Run needs; a service that must not be reached from other machines sets
// it to a loopback address.
func (c Config) Addr() string {
	return net.JoinHostPort(c.ListenHost, strconv.Itoa(c.Port))
}

// String returns the env var value or def when unset/empty.
func String(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

// Int returns the env var parsed as int, or def when unset/invalid.
func Int(key string, def int) int {
	if v, err := strconv.Atoi(os.Getenv(key)); err == nil {
		return v
	}
	return def
}

// Duration returns the env var parsed as a time.Duration, or def when unset/invalid.
func Duration(key string, def time.Duration) time.Duration {
	if v, err := time.ParseDuration(os.Getenv(key)); err == nil {
		return v
	}
	return def
}
