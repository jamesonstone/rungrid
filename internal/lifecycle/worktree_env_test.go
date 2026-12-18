//go:build darwin || linux

package lifecycle

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jamesonstone/rungrid/internal/errs"
	"github.com/jamesonstone/rungrid/internal/manifest"
	"github.com/jamesonstone/rungrid/internal/override"
	"github.com/jamesonstone/rungrid/internal/override/overridetest"
	"github.com/jamesonstone/rungrid/internal/supervisor"
	"github.com/jamesonstone/rungrid/internal/workspace"
)

func prepareDirenvTest(t *testing.T, fixture overridetest.Fixture) string {
	t.Helper()
	config := filepath.Join(fixture.Root, "config")
	bin := filepath.Join(fixture.Root, "bin")
	if err := os.MkdirAll(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	overridetest.WriteFile(t, filepath.Join(config, "kit", "direnv-trust.json"), "{}\n")
	log := filepath.Join(fixture.Root, "kit-arguments")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$RUNGRID_TEST_KIT_LOG\"\nprintf '%s\\n' 'direnv checksum mismatch' >&2\nexit 1\n"
	if err := os.WriteFile(filepath.Join(bin, "kit"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("RUNGRID_TEST_KIT_LOG", log)
	return log
}

func TestWorktreeEnvRefusesStartupBeforeHooks(t *testing.T) {
	fixture := overridetest.New(t)
	log := prepareDirenvTest(t, fixture)
	hook := filepath.Join(fixture.Root, "before-up-ran")
	fixture.Loaded.Manifest.Lifecycle.BeforeUp = []manifest.LifecycleCommand{{
		Name: "test-hook", WorkingDirectory: ".", Run: manifest.Command{Argv: []string{"touch", hook}},
	}}
	entry := planOverride(t, fixture, "svc", "GH-1").Entry
	_, err := Up(t.Context(), fixture.Loaded, UpOptions{
		StateOverride: filepath.Dir(fixture.Layout.ProjectDir), Headless: true, Overrides: []override.Entry{entry},
	})
	if errs.Diagnostic(err) != "RG1825" || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("up should fail direnv preflight, got %v", err)
	}
	if _, err := os.Stat(hook); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("before_up ran or its marker could not be checked: %v", err)
	}
	if _, exists, err := workspace.ReadJournalIfPresent(fixture.Layout); err != nil || exists {
		t.Fatalf("a refused startup recorded lifecycle state: exists=%v, err=%v", exists, err)
	}
	output, err := os.ReadFile(log)
	want := strings.Join([]string{"config", "worktree-env", "--", fixture.Service, fixture.Lane, ""}, "\n")
	if err != nil || string(output) != want {
		t.Fatalf("Kit arguments = %q, %v, want %q", output, err, want)
	}
}

func TestWorktreeEnvRefusesOverrideBeforeRecordingIt(t *testing.T) {
	fixture := overridetest.New(t)
	prepareDirenvTest(t, fixture)
	active := overrideActive(t, fixture)
	if err := supervisor.Write(active.Layout, active.Runtime); err != nil {
		t.Fatal(err)
	}
	change := OverrideChange{Operation: "set", Set: []override.Planned{planOverride(t, fixture, "svc", "GH-1")}}
	_, err := ApplyOverrides(t.Context(), active, change)
	if errs.Diagnostic(err) != "RG1825" {
		t.Fatalf("override should fail direnv preflight, got %v", err)
	}
	if entries, err := override.Load(active.Layout, overrideGeneration); err != nil || len(entries) != 0 {
		t.Fatalf("a refused override was recorded: %#v, %v", entries, err)
	}
}
