package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const (
	phaseSafetyNet = "safety-net"
	phaseRefactor  = "refactor"
)

// State marks an active guarded refactor. Its presence switches the hooks on.
type State struct {
	Target   string   `json:"target"`
	Packages []string `json:"packages"`
	Phase    string   `json:"phase"`
	Started  string   `json:"started"`
	Updated  string   `json:"updated"`
}

func statePath() string { return filepath.Join(stateDir(), "state.json") }

func loadState() (*State, bool) {
	var st State
	if err := readJSONFile(statePath(), &st); err != nil {
		return nil, false
	}
	return &st, true
}

func saveState(st *State) error {
	st.Updated = time.Now().UTC().Format(time.RFC3339)
	if err := os.MkdirAll(stateDir(), 0o755); err != nil {
		return err
	}
	// Keep session artefacts out of version control.
	_ = os.WriteFile(filepath.Join(stateDir(), ".gitignore"), []byte("*\n"), 0o644)
	return writeJSONFile(statePath(), st)
}

func cmdState(args []string) error {
	if len(args) == 0 {
		return errors.New("state needs a subcommand: start, phase, show or end")
	}
	switch args[0] {
	case "start":
		return stateStart(args[1:])
	case "phase":
		return statePhase(args[1:])
	case "show":
		return stateShow()
	case "end":
		return stateEnd()
	default:
		return fmt.Errorf("unknown state subcommand %q", args[0])
	}
}

func stateStart(args []string) error {
	fs := flag.NewFlagSet("state start", flag.ContinueOnError)
	target := fs.String("target", "", "function id or package being refactored")
	pkgs := fs.String("packages", "./...", "comma-separated package patterns the stop hook tests")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *target == "" {
		return errors.New("state start needs -target")
	}
	if _, err := loadConfig(); err != nil {
		return fmt.Errorf("invalid config: %w", err)
	}
	if st, ok := loadState(); ok {
		return fmt.Errorf("a session for %q is already active (phase %s); run 'state end' first", st.Target, st.Phase)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	st := &State{Target: *target, Packages: splitList(*pkgs), Phase: phaseSafetyNet, Started: now}
	if err := saveState(st); err != nil {
		return err
	}
	fmt.Printf("refactor session started for %s in phase %s (state: %s)\n", st.Target, st.Phase, statePath())
	return nil
}

func statePhase(args []string) error {
	if len(args) != 1 || (args[0] != phaseSafetyNet && args[0] != phaseRefactor) {
		return fmt.Errorf("usage: state phase %s|%s", phaseSafetyNet, phaseRefactor)
	}
	st, ok := loadState()
	if !ok {
		return errors.New("no active refactor session")
	}
	st.Phase = args[0]
	if err := saveState(st); err != nil {
		return err
	}
	fmt.Printf("phase is now %s\n", st.Phase)
	return nil
}

func stateShow() error {
	st, ok := loadState()
	if !ok {
		fmt.Println("no active refactor session")
		return nil
	}
	return writeJSON(os.Stdout, st)
}

func stateEnd() error {
	if err := os.Remove(statePath()); err != nil && !os.IsNotExist(err) {
		return err
	}
	fmt.Printf("refactor session ended; reports remain in %s\n", stateDir())
	return nil
}
