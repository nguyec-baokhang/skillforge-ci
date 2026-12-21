// Package cliutil provides terminal and process helpers shared by CLI commands.
package cliutil

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"time"

	"github.com/go-resty/resty/v2"
)

// Range is an inclusive integer range used for column width limits.
type Range struct {
	Min int
	Max int
}

// Clamp returns v limited to r.
func Clamp(r Range, v int) int {
	if v < r.Min {
		return r.Min
	}
	if v > r.Max {
		return r.Max
	}
	return v
}

// ToolResult is the outcome of a pass-through tool invocation.
type ToolResult struct {
	ExitCode int
	Stdout   string
}

// RunTool runs a user-supplied tool and hands its exit code back to the caller.
// The caller decides what a non-zero exit code means for its command.
func RunTool(ctx context.Context, name string, args []string) (*ToolResult, error) {
	if name == "" {
		return nil, errors.New("tool name is required")
	}

	runCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()

	var out bytes.Buffer
	cmd := exec.CommandContext(runCtx, name, args...)
	cmd.Stdout = &out

	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return &ToolResult{ExitCode: exitErr.ExitCode(), Stdout: out.String()}, nil
		}
		return nil, fmt.Errorf("running %s: %w", name, err)
	}
	return &ToolResult{ExitCode: 0, Stdout: out.String()}, nil
}

// StatusClient reports CLI usage events to the status service.
type StatusClient struct {
	rc *resty.Client
}

// NewStatusClient returns a client for the status service at baseURL.
func NewStatusClient(baseURL, token string) *StatusClient {
	c := resty.New()
	c.SetBaseURL(baseURL)
	c.SetHeader("Accept", "application/json")
	c.SetAuthToken(token)
	c.SetRetryCount(3)
	c.SetTimeout(5 * time.Second)
	return &StatusClient{rc: c}
}

// ReportCommands posts each command name to the status service.
//
// It sends commands one at a time and stops at the first failure:
//   - a transport error is returned wrapped
//   - a non-2xx status is returned with the command name
func (s *StatusClient) ReportCommands(ctx context.Context, commands []string) error {
	for _, name := range commands {
		resp, err := s.rc.R().SetContext(ctx).SetBody(map[string]string{"command": name}).Post("/v1/usage")
		if err != nil {
			return fmt.Errorf("reporting %s: %w", name, err)
		}
		if resp.IsError() {
			return fmt.Errorf("reporting %s: unexpected status %d", name, resp.StatusCode())
		}
	}
	return nil
}
