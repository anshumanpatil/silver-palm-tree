package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var configEnvironmentKeys = []string{
	"HTTP_ADDR",
	"APP_ENV",
	"EPHEMERIS_PATH",
	"SHUTDOWN_TIMEOUT",
	"READ_HEADER_TIMEOUT",
	"READ_TIMEOUT",
	"WRITE_TIMEOUT",
	"IDLE_TIMEOUT",
}

func clearConfigEnvironment(t *testing.T) {
	t.Helper()

	for _, key := range configEnvironmentKeys {
		value, existed := os.LookupEnv(key)
		if err := os.Unsetenv(key); err != nil {
			t.Fatalf("unset %s: %v", key, err)
		}
		t.Cleanup(func() {
			if existed {
				if err := os.Setenv(key, value); err != nil {
					t.Errorf("restore %s: %v", key, err)
				}
				return
			}
			if err := os.Unsetenv(key); err != nil {
				t.Errorf("restore %s: %v", key, err)
			}
		})
	}
}

func TestLoadDefaults(t *testing.T) {
	clearConfigEnvironment(t)

	cfg, err := load(filepath.Join(t.TempDir(), "missing.env"))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.HTTPAddr != ":8080" || cfg.Environment != "development" {
		t.Fatalf("unexpected defaults: address=%q environment=%q", cfg.HTTPAddr, cfg.Environment)
	}
	if cfg.EphemerisPath != "./swiss--eph/swetest/sweph" {
		t.Fatalf("ephemeris path = %q, want %q", cfg.EphemerisPath, "./swiss--eph/swetest/sweph")
	}
	if cfg.ShutdownTimeout != 10*time.Second ||
		cfg.ReadHeaderTimeout != 5*time.Second ||
		cfg.ReadTimeout != 15*time.Second ||
		cfg.WriteTimeout != 2*time.Minute ||
		cfg.IdleTimeout != 60*time.Second {
		t.Fatalf("unexpected timeout defaults: %+v", cfg)
	}
}

func TestLoadEnvironmentFile(t *testing.T) {
	clearConfigEnvironment(t)
	path := filepath.Join(t.TempDir(), ".env")
	content := "HTTP_ADDR=:9000\nAPP_ENV=production\nEPHEMERIS_PATH=./data\n" +
		"SHUTDOWN_TIMEOUT=11s\nREAD_HEADER_TIMEOUT=6s\nREAD_TIMEOUT=16s\n" +
		"WRITE_TIMEOUT=3m\nIDLE_TIMEOUT=61s\n"
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HTTP_ADDR", ":9001")

	cfg, err := load(path)
	if err != nil {
		t.Fatalf("load() error = %v", err)
	}
	if cfg.HTTPAddr != ":9001" || cfg.Environment != "production" || cfg.EphemerisPath != "./data" ||
		cfg.ShutdownTimeout != 11*time.Second || cfg.ReadHeaderTimeout != 6*time.Second ||
		cfg.ReadTimeout != 16*time.Second || cfg.WriteTimeout != 3*time.Minute || cfg.IdleTimeout != 61*time.Second {
		t.Fatalf("unexpected configuration: %+v", cfg)
	}
	if _, ok := os.LookupEnv("APP_ENV"); ok {
		t.Fatal("loading the file unexpectedly modified the process environment")
	}
}

func TestLoadRejectsInvalidEnvironmentFile(t *testing.T) {
	clearConfigEnvironment(t)
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte("INVALID LINE\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := load(path); err == nil || !strings.Contains(err.Error(), "read environment file") {
		t.Fatalf("load() error = %v, want environment file error", err)
	}
}

func TestLoadRejectsInvalidFileDuration(t *testing.T) {
	clearConfigEnvironment(t)
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte("READ_TIMEOUT=invalid\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := load(path); err == nil || !strings.Contains(err.Error(), "READ_TIMEOUT") {
		t.Fatalf("load() error = %v, want invalid READ_TIMEOUT error", err)
	}
}

func TestLoadRejectsInvalidDuration(t *testing.T) {
	clearConfigEnvironment(t)
	t.Setenv("READ_TIMEOUT", "not-a-duration")

	if _, err := Load(); err == nil {
		t.Fatal("Load() error = nil, want invalid duration error")
	}
}

func TestLoadRejectsNonPositiveDuration(t *testing.T) {
	clearConfigEnvironment(t)
	t.Setenv("READ_TIMEOUT", "0s")

	if _, err := Load(); err == nil {
		t.Fatal("Load() error = nil, want non-positive duration error")
	}
}
