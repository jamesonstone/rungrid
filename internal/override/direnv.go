package override

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/jamesonstone/rungrid/internal/errs"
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
	args := []string{"config", "worktree-env", "--"}
	for _, entry := range entries {
		args = append(args, entry.OriginalPath, entry.Path)
	}
	check, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	output, err := exec.CommandContext(check, "kit", args...).CombinedOutput()
	if err == nil {
		return nil
	}
	message := "check the selected worktree environments with Kit"
	if detail := strings.TrimSpace(string(output)); detail != "" {
		message += ": " + detail
	}
	return errs.Wrap(errs.ExitConflict, "RG1825", message, err)
}
