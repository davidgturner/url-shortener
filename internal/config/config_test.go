package config

import (
	"net/http"
	"testing"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(env(map[string]string{"DATABASE_URL": "postgres://x"}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != "8080" || cfg.BaseURL.String() != "http://localhost:8080" ||
		cfg.RedirectStatus != http.StatusFound || !cfg.MigrateOnStart {
		t.Errorf("unexpected defaults: %+v", cfg)
	}
}

func TestLoadOverrides(t *testing.T) {
	cfg, err := Load(env(map[string]string{
		"DATABASE_URL":     "postgres://x",
		"PORT":             "9000",
		"BASE_URL":         "https://sho.rt/",
		"LOG_LEVEL":        "debug",
		"REDIRECT_STATUS":  "301",
		"MIGRATE_ON_START": "false",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != "9000" || cfg.BaseURL.String() != "https://sho.rt" ||
		cfg.RedirectStatus != http.StatusMovedPermanently || cfg.MigrateOnStart {
		t.Errorf("overrides not applied: %+v", cfg)
	}
}

func TestLoadErrors(t *testing.T) {
	for name, m := range map[string]map[string]string{
		"missing db":       {},
		"bad port":         {"DATABASE_URL": "x", "PORT": "http"},
		"bad base":         {"DATABASE_URL": "x", "BASE_URL": "sho.rt"},
		"bad level":        {"DATABASE_URL": "x", "LOG_LEVEL": "loud"},
		"bad redirect":     {"DATABASE_URL": "x", "REDIRECT_STATUS": "307"},
		"bad migrate flag": {"DATABASE_URL": "x", "MIGRATE_ON_START": "maybe"},
	} {
		if _, err := Load(env(m)); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}
