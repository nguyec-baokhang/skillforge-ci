// Package helmrelease deploys service charts to the shared EKS clusters.
package helmrelease

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// ReleaseOpts describes a single chart release.
type ReleaseOpts struct {
	Name       string
	Chart      string
	Namespace  string
	Values     []string
	Kubeconfig string
}

// HelmInstalled reports whether the helm binary is available.
func HelmInstalled(ctx context.Context) (bool, error) {
	out, err := exec.CommandContext(ctx, "which", "helm").CombinedOutput()
	if err != nil {
		return false, fmt.Errorf("checking for helm: %v: %s", err, out)
	}
	return true, nil
}

// Upgrade runs helm upgrade --install for the release and returns the helm output.
func Upgrade(ctx context.Context, opts ReleaseOpts) (string, error) {
	args := []string{"upgrade", "--install", opts.Name, opts.Chart, "--namespace", opts.Namespace, "--wait"}
	for _, v := range opts.Values {
		args = append(args, "-f", v)
	}

	cmd := exec.CommandContext(ctx, "sh", "-c", "helm "+strings.Join(args, " "))
	cmd.Env = []string{"KUBECONFIG=" + opts.Kubeconfig}
	out, err := cmd.CombinedOutput()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return string(out), fmt.Errorf("helm upgrade exited %d: %s", exitErr.ExitCode(), out)
		}
		return "", fmt.Errorf("running helm: %w", err)
	}
	return string(out), nil
}

// Rollback rolls the release back to the previous revision.
func Rollback(ctx context.Context, opts ReleaseOpts) error {
	cmd := exec.CommandContext(ctx, "helm", "rollback", opts.Name, "--namespace", opts.Namespace)
	cmd.Env = []string{"KUBECONFIG=" + opts.Kubeconfig}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("helm rollback: %w: %s", err, out)
	}
	return nil
}
