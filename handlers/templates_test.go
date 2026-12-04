package handlers

import (
	"testing"

	"school-monitor/config"
)

// TestTemplatesParse fails if any template has a syntax error.
func TestTemplatesParse(t *testing.T) {
	if _, err := NewServer(config.Config{LoginMaxAttempts: 5}); err != nil {
		t.Fatal(err)
	}
}
