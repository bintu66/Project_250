// Package app wires everything together. Both entry points use it:
// main.go (a normal server, used locally and in Docker) and api/index.go (Vercel).
package app

import (
	"fmt"
	"net/http"
	"time"

	"school-monitor/config"
	"school-monitor/db"
	"school-monitor/handlers"
)

// App is a ready-to-serve application.
type App struct {
	Config  config.Config
	Handler http.Handler
}

// New loads the configuration, connects to the database, applies migrations,
// makes sure an admin exists, loads demo data in demo mode, and builds the router.
func New() (*App, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
	return NewWithConfig(cfg)
}

// NewWithConfig is New with an explicit configuration (used by tests).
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
