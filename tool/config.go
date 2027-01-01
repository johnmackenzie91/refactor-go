package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const configFile = ".go-refactor.json"

// Config is the optional, committed per-repository configuration. Empty
// fields mean "auto-detect": the hooks find the right module directories
// themselves.
type Config struct {
	// Build replaces the refactor-phase `go build ./...` after production edits.
	Build string `json:"build,omitempty"`
	// Test replaces the stop hook's `go test <session packages>`.
	Test string `json:"test,omitempty"`
}

func configPath() string { return filepath.Join(projectDir(), configFile) }

// loadConfig reads .go-refactor.json at the repository root. A missing file
// is not an error and yields the zero Config.
func loadConfig() (Config, error) {
	var cfg Config
	b, err := os.ReadFile(configPath())
	if os.IsNotExist(err) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return Config{}, fmt.Errorf("%s: %w", configPath(), err)
	}
	return cfg, nil
}

// hookConfig is loadConfig for hooks: a broken file is reported but never
// blocks, and the hooks fall back to auto-detection.
func hookConfig() Config {
	cfg, err := loadConfig()
	if err != nil {
		fmt.Fprintf(os.Stderr, "go-refactor: ignoring invalid config, using auto-detection: %v\n", err)
	}
	return cfg
}

// runShell runs a configured command through sh from the repository root.
func runShell(d time.Duration, command string) (string, error) {
	return runTimeout(d, projectDir(), "sh", "-c", command)
}
