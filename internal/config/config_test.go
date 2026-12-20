package config

import (
	"log/slog"
	"testing"

	"github.com/angelospanag/companies-house-neo4j-go/internal/companieshouse"
)

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load([]string{"COMPANIES_HOUSE_API_KEY=key", "NEO4J_PASSWORD=secret"})
	if err != nil {
		t.Fatal(err)
	}
	want := Config{
		CompaniesHouseAPIKey:  "key",
		CompaniesHouseBaseURL: companieshouse.DefaultBaseURL,
		Neo4jURI:              "neo4j://localhost:7687",
		Neo4jUser:             "neo4j",
		Neo4jPassword:         "secret",
		LogLevel:              slog.LevelInfo,
		RateLimitRPS:          2,
		RateLimitBurst:        10,
	}
	if *cfg != want {
		t.Errorf("Load() = %+v, want %+v", *cfg, want)
	}
}

func TestLoadOverrides(t *testing.T) {
	cfg, err := Load([]string{
		"COMPANIES_HOUSE_API_KEY=key",
		"COMPANIES_HOUSE_BASE_URL=http://localhost:9999",
		"NEO4J_URI=bolt://db:7687",
		"NEO4J_PASSWORD=secret",
		"LOG_LEVEL=DEBUG",
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.CompaniesHouseBaseURL != "http://localhost:9999" || cfg.Neo4jURI != "bolt://db:7687" ||
		cfg.LogLevel != slog.LevelDebug {
		t.Errorf("Load() = %+v", *cfg)
	}
}

func TestLoadRequired(t *testing.T) {
	if _, err := Load(nil); err == nil {
		t.Error("Load() with no API key or Neo4j password: want an error")
	}
}
