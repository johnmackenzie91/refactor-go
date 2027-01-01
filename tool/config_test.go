package main

import (
	"testing"
)

func TestLoadConfig(t *testing.T) {
	tests := []struct {
		name    string
		files   map[string]string
		want    Config
		wantErr bool
	}{
		{"missing file", map[string]string{}, Config{}, false},
		{"valid", map[string]string{configFile: `{"build":"make build","test":"make test"}`}, Config{Build: "make build", Test: "make test"}, false},
		{"unknown field", map[string]string{configFile: `{"biuld":"make"}`}, Config{}, true},
		{"malformed", map[string]string{configFile: `{`}, Config{}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("CLAUDE_PROJECT_DIR", writeTree(t, tt.files))
			got, err := loadConfig()
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
			if tt.wantErr {
				if hc := hookConfig(); hc != (Config{}) {
					t.Errorf("hookConfig should fall back to zero config, got %+v", hc)
				}
			}
		})
	}
}

func TestStateStartRejectsInvalidConfig(t *testing.T) {
	t.Setenv("CLAUDE_PROJECT_DIR", writeTree(t, map[string]string{configFile: `{"nope":1}`}))
	if err := cmdState([]string{"start", "-target", "x"}); err == nil {
		t.Fatal("expected state start to fail on an invalid config")
	}
	if _, ok := loadState(); ok {
		t.Fatal("no session should have been started")
	}
}
