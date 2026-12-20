//go:build darwin || linux

package lifecycle

import (
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"

	"github.com/jamesonstone/rungrid/internal/errs"
	"github.com/jamesonstone/rungrid/internal/generate"
	"github.com/jamesonstone/rungrid/internal/manifest"
	"github.com/jamesonstone/rungrid/internal/override"
	"github.com/jamesonstone/rungrid/internal/override/overridetest"
	"github.com/jamesonstone/rungrid/internal/serviceexec"
	"github.com/jamesonstone/rungrid/internal/session"
	"github.com/jamesonstone/rungrid/internal/state"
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
	script := `#!/bin/sh
printf '%s\n' "$@" > "$RUNGRID_TEST_KIT_LOG"
for arg in "$@"; do
  if [ "$arg" = "$RUNGRID_TEST_KIT_BAD" ]; then
    printf '%s\n' 'direnv checksum mismatch' >&2
    exit 1
  fi
done
`
	writeExecutable(t, filepath.Join(bin, "kit"), script)
	t.Setenv("RUNGRID_TEST_KIT_BAD", fixture.Lane)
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
		StateOverride: fixture.Layout.StateRoot, Headless: true, Overrides: []override.Entry{entry},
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

func TestWorktreeEnvReusedUpChecksEffectiveOverrides(t *testing.T) {
	fixture := overridetest.New(t)
	log := prepareDirenvTest(t, fixture)
	current := planOverride(t, fixture, "svc", "GH-1").Entry
	otherLane := filepath.Join(fixture.Root, "lanes", "GH-2")
	overridetest.Git(t, fixture.Other, "worktree", "add", "-q", "-b", "GH-2", otherLane)
	flag := planOverride(t, fixture, "other", "GH-2")
	active, requests := liveDirenvTestRuntime(t, fixture)
	if err := override.Save(active.Layout, active.Runtime.GenerationID, map[string]override.Entry{"svc": current}); err != nil {
		t.Fatal(err)
	}
	options := UpOptions{
		StateOverride: active.Layout.StateRoot, Headless: true,
		Overrides: []override.Entry{flag.Entry}, ReusedOverrides: []override.Planned{flag},
	}
	if _, err := Up(t.Context(), fixture.Loaded, options); errs.Diagnostic(err) != "RG1825" {
		t.Fatalf("reuse ignored the mismatched active override: %v", err)
	}
	if requests.Load() != 0 {
		t.Fatal("reuse entered readiness or restart before preflight")
	}
	assertLines(t, log, []string{"config", "worktree-env", "--", fixture.Other, otherLane, fixture.Service, fixture.Lane})

	// A declaration would seed a fresh process but does not apply to the
	// live runtime. An explicit clear excludes the old, now-unused checkout.
	clear := planOverride(t, fixture, "svc", "primary")
	options.Overrides = []override.Entry{current, flag.Entry}
	options.ReusedOverrides = []override.Planned{clear, flag}
	result, err := Up(t.Context(), fixture.Loaded, options)
	if err != nil || !result.Reused {
		t.Fatalf("reuse checked an override excluded from the effective plan: %#v, %v", result, err)
	}
	assertLines(t, log, []string{"config", "worktree-env", "--", fixture.Other, otherLane})
}

func TestWorktreeEnvMaintenanceRefusesBeforeStopping(t *testing.T) {
	fixture := overridetest.New(t)
	prepareDirenvTest(t, fixture)
	active, requests := liveDirenvTestRuntime(t, fixture)
	entry := planOverride(t, fixture, "svc", "GH-1").Entry
	if err := override.Save(active.Layout, active.Runtime.GenerationID, map[string]override.Entry{"svc": entry}); err != nil {
		t.Fatal(err)
	}
	update := NewUpdateCoordinator(fixture.Loaded, active.Layout, &active)
	if _, err := update.Pause(t.Context(), "alpha"); errs.Diagnostic(err) != "RG1825" {
		t.Fatalf("update accepted changed worktree: %v", err)
	}
	sync := NewMaintenanceCoordinator(active)
	service, _ := manifest.FindService(active.Manifest, "beta")
	if _, err := sync.pauseServices(t.Context(), []*manifest.Service{service}); errs.Diagnostic(err) != "RG1825" {
		t.Fatalf("sync accepted changed worktree: %v", err)
	}
	if requests.Load() != 0 {
		t.Fatal("maintenance made a Process Compose request before preflight")
	}
}

func liveDirenvTestRuntime(t *testing.T, fixture overridetest.Fixture) (Active, *atomic.Int32) {
	t.Helper()
	root, err := os.MkdirTemp("/tmp", "rg-env-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	effective, err := effectiveUpManifest(fixture.Loaded, true)
	if err != nil {
		t.Fatal(err)
	}
	generated, err := generate.Run(effective, root, "", false)
	if err != nil {
		t.Fatal(err)
	}
	layout, err := state.NewLayout(effective.Manifest.Project.ID, root)
	if err != nil {
		t.Fatal(err)
	}
	socket := filepath.Join(layout.ProjectDir, "runtime.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/live" {
			return
		}
		requests.Add(1)
		_, _ = w.Write([]byte(`[{"name":"alpha","status":"Running"},{"name":"beta","status":"Running"},{"name":"gamma","status":"Running"},{"name":"rungrid-resource-guard","status":"Running"}]`))
	})}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	info, err := os.Lstat(socket)
	if err != nil {
		t.Fatal(err)
	}
	socketStat := info.Sys().(*syscall.Stat_t)
	identity := "Mon Jan 1 00:00:00 2024"
	writeExecutable(t, filepath.Join(fixture.Root, "bin", "ps"), `#!/bin/sh
case "$2" in
 lstart=) echo "Mon Jan 1 00:00:00 2024" ;;
 command=) echo process-compose ;;
esac
`)
	runtime := supervisor.Runtime{
		APIVersion: "rungrid/output/v1", ProjectID: layout.ProjectID, GenerationID: generated.Plan.GenerationID,
		PID: os.Getpid(), ProcessIdentity: identity, ProcessCommand: "process-compose",
		Socket: socket, SocketDevice: uint64(socketStat.Dev), SocketInode: uint64(socketStat.Ino), WorkspaceRoot: effective.WorkspaceRoot,
	}
	completeRuntimeScope(t, layout, runtime.GenerationID, &runtime)
	if err := supervisor.Write(layout, runtime); err != nil {
		t.Fatal(err)
	}
	journal := workspace.NewJournal(layout.ProjectID, runtime.GenerationID, generated.Plan.ManifestSHA256, generated.Plan.LifecycleSHA256, effective.WorkspaceRoot, false)
	journal.State = workspace.StateActive
	attachRuntime(&journal, runtime)
	if err := workspace.WriteJournal(layout, journal); err != nil {
		t.Fatal(err)
	}
	return Active{Layout: layout, Runtime: runtime, Manifest: &effective.Manifest}, &requests
}

func TestWorktreeEnvUsesPrimaryForLinkedDeclaration(t *testing.T) {
	fixture := overridetest.New(t)
	log := prepareDirenvTest(t, fixture)
	selected := filepath.Join(fixture.Root, "lanes", "GH-2")
	overridetest.Git(t, fixture.Service, "worktree", "add", "-q", "-b", "GH-2", selected)
	if err := override.PrepareDirenv(t.Context(), []override.Entry{
		{Repository: "svc", OriginalPath: fixture.Lane, Path: selected},
	}); err != nil {
		t.Fatal(err)
	}
	assertLines(t, log, []string{"config", "worktree-env", "--", fixture.Service, selected})
}

func TestWorktreeEnvWithoutPolicySkipsKit(t *testing.T) {
	fixture := overridetest.New(t)
	log := prepareDirenvTest(t, fixture)
	if err := os.Remove(filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "kit", "direnv-trust.json")); err != nil {
		t.Fatal(err)
	}
	entry := planOverride(t, fixture, "svc", "GH-1").Entry
	if err := override.PrepareDirenv(t.Context(), []override.Entry{entry}); err != nil {
		t.Fatalf("missing policy changed override behavior: %v", err)
	}
	if _, err := os.Stat(log); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("Kit ran or its marker could not be checked: %v", err)
	}
}

func TestWorktreeEnvStartPreservesOperatorStopOnRefusal(t *testing.T) {
	fixture := overridetest.New(t)
	prepareDirenvTest(t, fixture)
	active, requests := liveDirenvTestRuntime(t, fixture)
	entry := planOverride(t, fixture, "svc", "GH-1").Entry
	if err := override.Save(active.Layout, active.Runtime.GenerationID, map[string]override.Entry{"svc": entry}); err != nil {
		t.Fatal(err)
	}
	if err := recordStopIntent(active.Layout, active.Runtime.GenerationID, "alpha"); err != nil {
		t.Fatal(err)
	}
	if _, err := Start(t.Context(), active, "alpha", true); errs.Diagnostic(err) != "RG1825" {
		t.Fatalf("start accepted changed worktree: %v", err)
	}
	if !stopIntended(active.Layout, active.Runtime.GenerationID, "alpha") || requests.Load() != 0 {
		t.Fatal("refused start changed stop intent or made a Process Compose request")
	}
}

func TestWorktreeEnvSessionRefusesBeforeEveryProcessAction(t *testing.T) {
	fixture := overridetest.New(t)
	prepareDirenvTest(t, fixture)
	active, requests := liveDirenvTestRuntime(t, fixture)
	entry := planOverride(t, fixture, "svc", "GH-1").Entry
	if err := override.Save(active.Layout, active.Runtime.GenerationID, map[string]override.Entry{"svc": entry}); err != nil {
		t.Fatal(err)
	}
	service, _ := manifest.FindService(active.Manifest, "alpha")
	service.Activation = "tab"
	err := session.Run(t.Context(), session.Options{
		Layout: active.Layout, Runtime: active.Runtime, Manifest: active.Manifest, Service: "alpha",
	})
	if errs.Diagnostic(err) != "RG1825" || requests.Load() != 0 {
		t.Fatalf("session did not refuse before Process Compose actions: %v (%d)", err, requests.Load())
	}
}

func TestWorktreeEnvRefusesBeforeHealthOrExecRunsCode(t *testing.T) {
	fixture := overridetest.New(t)
	prepareDirenvTest(t, fixture)
	active, _ := liveDirenvTestRuntime(t, fixture)
	entry := planOverride(t, fixture, "svc", "GH-1").Entry
	if err := override.Save(active.Layout, active.Runtime.GenerationID, map[string]override.Entry{"svc": entry}); err != nil {
		t.Fatal(err)
	}
	service, _ := manifest.FindService(active.Manifest, "alpha")
	marker := filepath.Join(fixture.Root, "health-ran")
	service.Health = &manifest.Health{Command: &manifest.Command{Argv: []string{"touch", marker}}}
	runtimeContext := serviceexec.Context{Layout: active.Layout, GenerationID: active.Runtime.GenerationID, WorkspaceRoot: active.Runtime.WorkspaceRoot, Manifest: active.Manifest}
	if err := serviceexec.CheckHealth(t.Context(), runtimeContext, "alpha"); errs.Diagnostic(err) != "RG1825" {
		t.Fatalf("health command did not get direnv refusal: %v", err)
	}
	if err := serviceexec.Exec(t.Context(), runtimeContext, "alpha"); errs.Diagnostic(err) != "RG1825" {
		t.Fatalf("service exec did not get direnv refusal: %v", err)
	}
	if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("health command ran or its marker could not be checked: %v", err)
	}
}
