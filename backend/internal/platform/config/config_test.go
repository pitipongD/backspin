package config

import (
	"fmt"
	"strings"
	"testing"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

const testURL = "postgres://user:s3cret@localhost:5432/db"

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(env(map[string]string{"DATABASE_URL": testURL}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.AppEnv != "local" || cfg.APIAddr != "127.0.0.1:8080" || cfg.DatabaseURL != testURL {
		t.Fatalf("unexpected defaults: %v", cfg)
	}
}

func TestLoadOverrides(t *testing.T) {
	cfg, err := Load(env(map[string]string{
		"APP_ENV": "staging", "API_ADDR": " 0.0.0.0:9000 ", "DATABASE_URL": testURL,
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.AppEnv != "staging" || cfg.APIAddr != "0.0.0.0:9000" {
		t.Fatalf("unexpected config: %v", cfg)
	}
}

func TestLoadRejectsInvalidValues(t *testing.T) {
	cases := map[string]map[string]string{
		"unknown environment":  {"APP_ENV": "prod", "DATABASE_URL": testURL},
		"address without port": {"API_ADDR": "localhost", "DATABASE_URL": testURL},
		"missing database url": {},
	}
	for name, vars := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Load(env(vars)); err == nil {
				t.Fatalf("expected an error for %v", vars)
			}
		})
	}
}

func TestDatabaseURLOptionalInTestEnvironment(t *testing.T) {
	if _, err := Load(env(map[string]string{"APP_ENV": "test"})); err != nil {
		t.Fatalf("APP_ENV=test should not require DATABASE_URL: %v", err)
	}
}

func TestConfigNeverPrintsTheDatabaseURL(t *testing.T) {
	cfg, err := Load(env(map[string]string{"DATABASE_URL": testURL}))
	if err != nil {
		t.Fatal(err)
	}
	for _, out := range []string{fmt.Sprintf("%v", cfg), fmt.Sprintf("%+v", cfg), fmt.Sprintf("%s", cfg), fmt.Sprintf("%#v", cfg)} {
		if strings.Contains(out, "s3cret") || strings.Contains(out, "user:") {
			t.Fatalf("config output leaks the database URL: %s", out)
		}
	}
}

func TestPlayerMaxActiveHolds(t *testing.T) {
	cfg, err := Load(env(map[string]string{"DATABASE_URL": testURL}))
	if err != nil || cfg.PlayerMaxActiveHolds != 3 {
		t.Fatalf("default: %v %d", err, cfg.PlayerMaxActiveHolds)
	}
	cfg, err = Load(env(map[string]string{"DATABASE_URL": testURL, "PLAYER_MAX_ACTIVE_HOLDS": " 5 "}))
	if err != nil || cfg.PlayerMaxActiveHolds != 5 {
		t.Fatalf("override: %v %d", err, cfg.PlayerMaxActiveHolds)
	}
	for _, bad := range []string{"0", "21", "-1", "three", "2.5", "1e1"} {
		if _, err := Load(env(map[string]string{"DATABASE_URL": testURL, "PLAYER_MAX_ACTIVE_HOLDS": bad})); err == nil {
			t.Errorf("PLAYER_MAX_ACTIVE_HOLDS=%q was accepted", bad)
		}
	}
}
