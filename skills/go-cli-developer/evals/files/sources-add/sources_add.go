// File: internal/cmd/sources_add.go
package cmd

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	"github.com/example/forge/pkg/credentials"
	"github.com/example/forge/pkg/plugins"
)

var (
	sourcesAddURL      string
	sourcesAddPriority int
	sourcesAddForce    bool
)

func newSourcesAddCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "add NAME",
		Short: "Add a remote source",
		Long:  "Add a remote source to ~/.forge/sources.d so its packages can be installed.",
		Example: `  forge sources add team-tools --url https://registry.example.com/team-tools
  forge sources add team-tools --url https://registry.example.com/team-tools --priority 10 --force`,
		Args: cobra.ExactArgs(1),
		RunE: newSourcesAddCmdRun,
	}
	c.Flags().StringVarP(&sourcesAddURL, "url", "u", "", "Source index URL")
	c.Flags().IntVarP(&sourcesAddPriority, "priority", "p", 50, "Resolution priority (lower wins)")
	c.Flags().BoolVarP(&sourcesAddForce, "force", "f", false, "Overwrite an existing source with the same name")
	_ = c.MarkFlagRequired("url")
	return c
}

func newSourcesAddCmdRun(cmd *cobra.Command, args []string) error {
	cmd.SilenceErrors = true

	token, err := credentials.Resolve(cmd.Context(), credentials.ResolveOpts{
		FlagValue: cmdToken,
		EnvVar:    "FORGE_TOKEN",
		KeyName:   "api-token",
		Prompt:    "API token: ",
	})
	if err != nil {
		log.Error("resolving credentials", "err", err)
		return err
	}

	name := strings.ToLower(strings.TrimSpace(args[0]))
	if name == "" {
		err := errors.New("source name is required")
		log.Error("validating source name", "err", err)
		return err
	}
	if strings.ContainsAny(name, "/\\ ") {
		err := fmt.Errorf("source name %q may not contain slashes or spaces", name)
		log.Error("validating source name", "err", err)
		return err
	}

	u, err := url.Parse(sourcesAddURL)
	if err != nil {
		err = fmt.Errorf("parsing source url: %w", err)
		log.Error("parsing url", "err", err)
		return err
	}
	if u.Scheme != "https" {
		err = fmt.Errorf("source url must use https, got %q", u.Scheme)
		log.Error("validating url scheme", "err", err)
		return err
	}

	if sourcesAddPriority < 0 || sourcesAddPriority > 100 {
		err = fmt.Errorf("priority must be between 0 and 100, got %d", sourcesAddPriority)
		log.Error("validating priority", "err", err)
		return err
	}

	dir := filepath.Join(initCfgDir, "sources.d")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		err = fmt.Errorf("creating sources directory: %w", err)
		log.Error("creating directory", "err", err)
		return err
	}

	path := filepath.Join(dir, name+".yaml")
	if _, err := os.Stat(path); err == nil {
		if !sourcesAddForce {
			err = fmt.Errorf("source %q already exists; use --force to overwrite", name)
			log.Error("source exists", "err", err)
			return err
		}
		log.Warn("overwriting existing source", "name", name)
	} else if !errors.Is(err, os.ErrNotExist) {
		err = fmt.Errorf("checking existing source: %w", err)
		log.Error("checking existing source", "err", err)
		return err
	}

	idx, err := plugins.FetchIndex(u.String(), token)
	if err != nil {
		err = fmt.Errorf("fetching source index: %w", err)
		log.Error("fetching index", "err", err)
		return err
	}
	if len(idx.Plugins) == 0 {
		log.Warn("source has no plugins", "name", name)
	}

	src := plugins.PluginSource{Name: name, URL: u.String(), Priority: sourcesAddPriority}
	b, err := yaml.Marshal(src)
	if err != nil {
		err = fmt.Errorf("encoding source: %w", err)
		log.Error("encoding source", "err", err)
		return err
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		err = fmt.Errorf("writing source file: %w", err)
		log.Error("writing source file", "err", err)
		return err
	}

	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Added source %s (%d plugins, priority %d)\n", name, len(idx.Plugins), sourcesAddPriority)
	return nil
}
