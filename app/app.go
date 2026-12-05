// Package app puts everything together. used by main.go and api/index.go
package app

import (
	"fmt"
	"net/http"
	"time"

	"school-monitor/config"
	"school-monitor/db"
	"school-monitor/handlers"
)

type App struct {
	Config  config.Config
	Handler http.Handler
}

// New: read config, connect db, run migrations, make admin,
// load demo data (in demo mode) and make the router
func New() (*App, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
	return NewWithConfig(cfg)
}

// NewWithConfig is New but with a given config (tests use it)
func NewWithConfig(cfg config.Config) (*App, error) {
	if err := db.Open(cfg.DatabaseURL, cfg.Location.String(), cfg.DBMaxConns); err != nil {
		return nil, err
	}
	if err := db.Migrate(); err != nil {
		return nil, err
	}
	if err := db.EnsureAdmin(cfg.AdminUsername, cfg.AdminPassword); err != nil {
		return nil, fmt.Errorf("create admin: %w", err)
	}
	if cfg.DemoMode {
		today, _ := time.Parse(config.DateLayout, cfg.Today())
		if _, err := db.SeedDemo(today, cfg.SchoolDays); err != nil {
			return nil, err
		}
	}

	server, err := handlers.NewServer(cfg)
	if err != nil {
		return nil, err
	}
	return &App{Config: cfg, Handler: Routes(server)}, nil
}
