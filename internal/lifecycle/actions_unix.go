//go:build darwin || linux

package lifecycle

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jamesonstone/rungrid/internal/errs"
	"github.com/jamesonstone/rungrid/internal/guardstate"
	"github.com/jamesonstone/rungrid/internal/manifest"
	"github.com/jamesonstone/rungrid/internal/override"
	"github.com/jamesonstone/rungrid/internal/processcompose"
	"github.com/jamesonstone/rungrid/internal/serviceexec"
	"github.com/jamesonstone/rungrid/internal/state"
	"github.com/jamesonstone/rungrid/internal/supervisor"
	"github.com/jamesonstone/rungrid/internal/terminalshell"
	"github.com/jamesonstone/rungrid/internal/warp"
)

func Open(ctx context.Context, active Active, service string) error {
	if active.Manifest.Terminal.Mode != "warp" {
		return errs.New(errs.ExitUsage, "RG1108", "workspace is configured for headless mode")
	}
	executable, err := processcompose.ExecutablePath()
	if err != nil {
		return err
	}
	record, err := warp.Install(active.Layout, active.Manifest, active.Runtime.GenerationID, executable)
	if err != nil {
		return err
	}
	return warp.Open(ctx, record, service)
}

func Start(ctx context.Context, active Active, serviceName string, resetResourceCircuit bool) (string, error) {
	service, exists := manifest.FindService(active.Manifest, serviceName)
	if !exists {
		return "", errs.New(errs.ExitUsage, "RG1109", "unknown service: "+serviceName)
	}
	if service.Source == "external" {
		if resetResourceCircuit {
			return "", errs.New(errs.ExitUsage, "RG1128", "external services do not have a Rungrid resource circuit")
		}
		waitContext, cancel := context.WithTimeout(ctx, active.Manifest.Runtime.StartupTimeout.Duration)
		defer cancel()
		if err := serviceexec.WaitExternal(waitContext, active.Manifest, active.Runtime.WorkspaceRoot, service); err != nil {
			return "", err
		}
		return "external service is ready; lifecycle remains external", nil
	}
	if err := override.PrepareDirenvForServices(ctx, active.Layout, active.Runtime.GenerationID, serviceName); err != nil {
		return "", err
	}
	if err := prepareResourceCircuit(active, serviceName, resetResourceCircuit); err != nil {
		return "", err
	}
	if err := clearStopIntent(active.Layout, active.Runtime.GenerationID, serviceName); err != nil {
		return "", err
	}
	if service.Activation == "tab" {
		if _, live := terminalshell.ActiveTab(active.Layout, active.Runtime.GenerationID, serviceName); live {
			return fmt.Sprintf("tab already exists; run %s there", formatArgv(service.Terminal.TriggerArgv)), nil
		}
		if active.Manifest.Terminal.Mode != "warp" {
			return "", errs.New(errs.ExitUsage, "RG1110", "headless tab-owned services start with rungrid session "+serviceName)
		}
		if err := Open(ctx, active, serviceName); err != nil {
			return "", err
		}
		return "opened the absent service tab; its managed shell is acquiring ownership", nil
	}
	client := supervisor.Client(active.Layout, active.Runtime)
	if resetResourceCircuit {
		stopContext, cancel := context.WithTimeout(ctx, active.Manifest.Runtime.ShutdownTimeout.Duration)
		err := waitForServiceStopped(stopContext, client.Get, serviceName)
		cancel()
		if err != nil {
			return "", err
		}
	}
	if err := client.Start(ctx, serviceName); err != nil {
		return "", err
	}
	waitContext, cancel := context.WithTimeout(ctx, active.Manifest.Runtime.StartupTimeout.Duration)
	defer cancel()
	if err := waitForService(waitContext, client, active.Layout, active.Runtime.GenerationID, service); err != nil {
		return "", err
	}
	return "service started", nil
}

func waitForServiceStopped(ctx context.Context, get func(context.Context, string) (processcompose.ProcessState, error), serviceName string) error {
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		stateValue, err := get(ctx, serviceName)
		status := strings.ToLower(stateValue.Status)
		if err == nil && !shouldStop(status) && !strings.Contains(status, "stop") {
			return nil
		}
		select {
		case <-ctx.Done():
			return errs.Wrap(errs.ExitNotReady, "RG1119", "service did not finish resource containment: "+serviceName, ctx.Err())
		case <-ticker.C:
		}
	}
}

func prepareResourceCircuit(active Active, serviceName string, reset bool) error {
	scope := supervisor.AuthorityScope(active.Layout, active.Runtime)
	status, exists, err := guardstate.ReadStatus(active.Layout)
	if err != nil {
		return err
	}
	if reset {
		return guardstate.ResetCircuit(active.Layout, scope, serviceName)
	}
	if !exists || status.Scope != scope {
		return nil
	}
	for _, service := range status.Services {
		if service.Name == serviceName && service.CircuitState == "open" {
			return errs.New(errs.ExitConflict, "RG1129", "resource circuit is open; retry with --reset-resource-circuit after reviewing the latest incident")
		}
	}
	return nil
}

func Stop(ctx context.Context, active Active, serviceName string) error {
	service, exists := manifest.FindService(active.Manifest, serviceName)
	if !exists {
		return errs.New(errs.ExitUsage, "RG1111", "unknown service: "+serviceName)
	}
	if service.Source == "external" {
		return errs.New(errs.ExitUsage, "RG1112", "Rungrid does not own external service lifecycle")
	}
	if err := supervisor.Client(active.Layout, active.Runtime).Stop(ctx, serviceName); err != nil {
		return err
	}
	return recordStopIntent(active.Layout, active.Runtime.GenerationID, serviceName)
}

func waitForService(ctx context.Context, client processcompose.Client, layout state.Layout, generationID string, service *manifest.Service) error {
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		if service.Activation == "tab" {
			if _, live := terminalshell.ActiveTab(layout, generationID, service.Name); live {
				return nil
			}
		}
		stateValue, err := client.Get(ctx, service.Name)
		if err == nil {
			normalized := strings.ToLower(stateValue.Status)
			if strings.Contains(normalized, "running") || strings.Contains(normalized, "healthy") {
				if service.Health == nil || processcompose.HealthReady(stateValue.Health) {
					return nil
				}
			}
		}
		select {
		case <-ctx.Done():
			return errs.Wrap(errs.ExitNotReady, "RG1119", "service did not report ready state: "+service.Name, ctx.Err())
		case <-ticker.C:
		}
	}
}

func isAlreadyStopped(err error) bool {
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "not running") || strings.Contains(message, "disabled") || strings.Contains(message, "already stopped")
}

// Stoppable reports whether shutdown will actually act on a service in this
// state. Presentation reuses the runtime's own predicate so an announcement can
// never claim work that stopRuntime will skip.
func Stoppable(status string) bool { return shouldStop(status) }

func shouldStop(status string) bool {
	normalized := strings.ToLower(status)
	return strings.Contains(normalized, "running") || strings.Contains(normalized, "launch") || strings.Contains(normalized, "pending") || strings.Contains(normalized, "waiting")
}

func formatArgv(argv []string) string {
	parts := make([]string, len(argv))
	for i, value := range argv {
		if strings.ContainsAny(value, " \t\n\"'") {
			parts[i] = fmt.Sprintf("%q", value)
		} else {
			parts[i] = value
		}
	}
	return strings.Join(parts, " ")
}
