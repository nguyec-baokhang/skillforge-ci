// File: internal/plugins/list.go
package plugins

import (
	"fmt"
	"log/slog"

	pkgplugins "github.com/example/forge/pkg/plugins"
)

var log = slog.New(slog.DiscardHandler)

// ListOpts configures List.
type ListOpts struct {
	Mode   string
	Source string
	Token  string
}

// Row is one line of plugins list output.
type Row struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Source  string `json:"source"`
}

// List returns installed or available plugins.
func List(opts ListOpts) ([]Row, error) {
	var entries []pkgplugins.PluginEntry
	var err error
	switch opts.Mode {
	case "installed":
		entries, err = pkgplugins.Installed()
	case "available":
		entries, err = pkgplugins.Available(opts.Token)
	default:
		err = fmt.Errorf("unknown mode %q", opts.Mode)
	}
	if err != nil {
		log.Error("listing plugins", "err", err)
		return nil, fmt.Errorf("listing plugins: %w", err)
	}

	rows := make([]Row, 0, len(entries))
	for _, e := range entries {
		if opts.Source != "" && e.Source != opts.Source {
			continue
		}
		rows = append(rows, Row{Name: e.Name, Version: e.Version, Source: e.Source})
	}
	return rows, nil
}
