package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	HTTPAddr          string
	Environment       string
	EphemerisPath     string
	ShutdownTimeout   time.Duration
	ReadHeaderTimeout time.Duration
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
	IdleTimeout       time.Duration
	DBHost            string
	DBUser            string
	DBPassword        string
	DBName            string
	AuthCookieSecure  bool
}

func Load() (Config, error) {
	return load(".env")
}

func load(path string) (Config, error) {
	fileEnv, err := godotenv.Read(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Config{}, fmt.Errorf("read environment file %q: %w", path, err)
	}
	lookup := func(key string) (string, bool) {
		if value, ok := os.LookupEnv(key); ok {
			return value, true
		}
		value, ok := fileEnv[key]
		return value, ok
	}
	envString := func(key, fallback string) string {
		if value, ok := lookup(key); ok {
			return value
		}
		return fallback
	}
	cfg := Config{
		HTTPAddr:          envString("HTTP_ADDR", ":8080"),
		Environment:       envString("APP_ENV", "development"),
		EphemerisPath:     envString("EPHEMERIS_PATH", "./swiss--eph/swetest/sweph"),
		ShutdownTimeout:   10 * time.Second,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      2 * time.Minute,
		IdleTimeout:       60 * time.Second,
		DBHost:            envString("DB_HOST", ""),
		DBUser:            envString("DB_USER", "jyotish"),
		DBPassword:        envString("DB_PASSWORD", ""),
		DBName:            envString("DB_NAME", "jyotish"),
	}
	if value, ok := lookup("AUTH_COOKIE_SECURE"); ok {
		cfg.AuthCookieSecure, err = strconv.ParseBool(value)
		if err != nil {
			return Config{}, fmt.Errorf("AUTH_COOKIE_SECURE must be true or false: %w", err)
		}
	}
	if cfg.DBHost != "" && (cfg.DBUser == "" || cfg.DBPassword == "" || cfg.DBName == "") {
		return Config{}, fmt.Errorf("DB_USER, DB_PASSWORD and DB_NAME must not be empty when DB_HOST is set")
	}

	if cfg.ShutdownTimeout, err = envDuration(lookup, "SHUTDOWN_TIMEOUT", cfg.ShutdownTimeout); err != nil {
		return Config{}, err
	}
	if cfg.ReadHeaderTimeout, err = envDuration(lookup, "READ_HEADER_TIMEOUT", cfg.ReadHeaderTimeout); err != nil {
		return Config{}, err
	}
	if cfg.ReadTimeout, err = envDuration(lookup, "READ_TIMEOUT", cfg.ReadTimeout); err != nil {
		return Config{}, err
	}
	if cfg.WriteTimeout, err = envDuration(lookup, "WRITE_TIMEOUT", cfg.WriteTimeout); err != nil {
		return Config{}, err
	}
	if cfg.IdleTimeout, err = envDuration(lookup, "IDLE_TIMEOUT", cfg.IdleTimeout); err != nil {
		return Config{}, err
	}

	if cfg.HTTPAddr == "" {
		return Config{}, fmt.Errorf("HTTP_ADDR must not be empty")
	}
	if cfg.Environment == "" {
		return Config{}, fmt.Errorf("APP_ENV must not be empty")
	}

	return cfg, nil
}

func envDuration(lookup func(string) (string, bool), key string, fallback time.Duration) (time.Duration, error) {
	value, ok := lookup(key)
	if !ok {
		return fallback, nil
	}

	duration, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("%s must be a valid duration: %w", key, err)
	}
	if duration <= 0 {
		return 0, fmt.Errorf("%s must be greater than zero", key)
	}
	return duration, nil
}
