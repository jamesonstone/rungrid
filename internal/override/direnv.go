package override

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/jamesonstone/rungrid/internal/errs"
	"github.com/jamesonstone/rungrid/internal/state"
)

// PrepareDirenv hands the resolved checkout pairs to Kit only when the
// operator has installed a local trust policy. Manifests cannot grant trust.
func PrepareDirenv(ctx context.Context, entries []Entry) error {
	if len(entries) == 0 {
		return nil
	}
	configRoot := os.Getenv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(configRoot) {
		home, err := os.UserHomeDir()
		if err != nil {
			return errs.Wrap(errs.ExitDependency, "RG1825", "locate the Kit direnv trust policy", err)
		}
		configRoot = filepath.Join(home, ".config")
	}
	policy := filepath.Join(configRoot, "kit", "direnv-trust.json")
	// Use Lstat so a dangling link is reported by Kit instead of disabling
	// the configured preflight.
	if _, err := os.Lstat(policy); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return errs.Wrap(errs.ExitDependency, "RG1825", "inspect the Kit direnv trust policy", err)
	}
	check, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	args := []string{"config", "worktree-env", "--"}
	primaries := make(map[string]string)
	for _, entry := range entries {
		primary, ok := primaries[entry.OriginalPath]
		if !ok {
			var err error
			primary, err = direnvPrimary(check, entry.OriginalPath)
			if err != nil {
				return errs.Wrap(errs.ExitConflict, "RG1825", "resolve the primary checkout for Kit direnv trust", err)
			}
			primaries[entry.OriginalPath] = primary
		}
		args = append(args, primary, entry.Path)
	}
	command := exec.CommandContext(check, "kit", args...)
	command.WaitDelay = time.Second
	output, err := command.CombinedOutput()
	if err == nil {
		return nil
	}
	message := "check the selected worktree environments with Kit"
	if detail := strings.TrimSpace(string(output)); detail != "" {
		message += ": " + detail
	}
	return errs.Wrap(errs.ExitConflict, "RG1825", message, err)
}

// Kit enrolls only the Git primary checkout; an override's OriginalPath
// is the manifest's declared checkout and can itself be a linked worktree.
func direnvPrimary(ctx context.Context, declared string) (string, error) {
	output, err := exec.CommandContext(ctx, "git", "-C", declared, "worktree", "list", "--porcelain", "-z").Output()
	if err != nil {
		return "", fmt.Errorf("list worktrees of %s: %w", declared, err)
	}
	first, _, _ := bytes.Cut(output, []byte{0})
	path, ok := bytes.CutPrefix(first, []byte("worktree "))
	if !ok || !filepath.IsAbs(string(path)) {
		return "", fmt.Errorf("no primary checkout found for %s", declared)
	}
	return physicalPath(string(path))
}

// PrepareDirenvForServices checks only overrides used by the selected
// services, before a user-initiated start or maintenance pause.
func PrepareDirenvForServices(ctx context.Context, layout state.Layout, generationID string, services ...string) error {
	entries, err := Load(layout, generationID)
	if err != nil || len(entries) == 0 {
		return err
	}
	serviceNames := make(map[string]bool, len(services))
	for _, name := range services {
		serviceNames[name] = true
	}
	var selected []Entry
	for _, entry := range Sorted(entries) {
		for _, name := range entry.Services {
			if serviceNames[name] {
				selected = append(selected, entry)
				break
			}
		}
	}
	return PrepareDirenv(ctx, selected)
}
