// Package config reads the configuration from environment variables.
package config

import (
	"log/slog"

	"github.com/angelospanag/companies-house-neo4j-go/internal/companieshouse"
	"github.com/caarlos0/env/v11"
)

type Config struct {
	CompaniesHouseAPIKey  string     `env:"COMPANIES_HOUSE_API_KEY,required"`
	CompaniesHouseBaseURL string     `env:"COMPANIES_HOUSE_BASE_URL"`
	Neo4jURI              string     `env:"NEO4J_URI"                        envDefault:"neo4j://localhost:7687"`
	Neo4jUser             string     `env:"NEO4J_USER"                       envDefault:"neo4j"`
	Neo4jPassword         string     `env:"NEO4J_PASSWORD,required"`
	LogLevel              slog.Level `env:"LOG_LEVEL"                        envDefault:"INFO"`
	RateLimitRPS          float64    `env:"RATE_LIMIT_RPS"                   envDefault:"2"`
	RateLimitBurst        int        `env:"RATE_LIMIT_BURST"                 envDefault:"10"`
}

// Load reads the configuration from environ, a list of KEY=value pairs such as os.Environ
// returns.
func Load(environ []string) (*Config, error) {
	cfg, err := env.ParseAsWithOptions[Config](env.Options{
		Environment: env.ToMap(environ),
	})
	if err != nil {
		return nil, err
	}
	if cfg.CompaniesHouseBaseURL == "" {
		cfg.CompaniesHouseBaseURL = companieshouse.DefaultBaseURL
	}
	return &cfg, nil
}
