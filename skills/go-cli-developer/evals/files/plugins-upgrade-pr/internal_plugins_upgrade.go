// File: internal/plugins/upgrade.go
package plugins

import (
	"errors"
	"fmt"
	"log/slog"

	"github.com/example/forge/pkg/plugins"
)

// Upgrader upgrades installed plugins to the latest version in their source.
type Upgrader struct {
	log      *slog.Logger
	store    *plugins.Store
	latest   func(entry plugins.PluginEntry) (string, error)
	download func(entry plugins.PluginEntry, version string) error
}

// NewUpgrader returns an Upgrader backed by the plugin store in cfgDir.
func NewUpgrader(log *slog.Logger, cfgDir, token string) *Upgrader {
	return &Upgrader{
		log:   log,
		store: plugins.NewStore(cfgDir),
		latest: func(entry plugins.PluginEntry) (string, error) {
			return plugins.LatestVersion(entry, token)
		},
		download: func(entry plugins.PluginEntry, version string) error {
			return plugins.Download(entry, version, token)
		},
	}
}

// UpgradeResult summarizes an upgrade run.
type UpgradeResult struct {
	Upgraded []string
	Current  []string
	Failed   []string
}

// UpgradeAll upgrades every installed plugin, reporting progress as it goes.
func (u *Upgrader) UpgradeAll() (UpgradeResult, error) {
	var result UpgradeResult
	entries, err := u.store.List()
	if err != nil {
		return result, fmt.Errorf("listing installed plugins: %w", err)
	}

	var errs []error
	for _, entry := range entries {
		u.log.Info("checking plugin", "name", entry.Name, "version", entry.Version)
		version, err := u.latest(entry)
		if err != nil {
			err = fmt.Errorf("resolving latest %s: %w", entry.Name, err)
			u.log.Error("resolving latest version", "err", err)
			errs = append(errs, err)
			result.Failed = append(result.Failed, entry.Name)
			continue
		}
		if version == entry.Version {
			result.Current = append(result.Current, entry.Name)
			continue
		}
		if err := u.download(entry, version); err != nil {
			err = fmt.Errorf("downloading %s %s: %w", entry.Name, version, err)
			u.log.Error("downloading plugin", "err", err)
			errs = append(errs, err)
			result.Failed = append(result.Failed, entry.Name)
			continue
		}
		entry.Version = version
		if err := u.store.Set(entry); err != nil {
			return result, fmt.Errorf("recording %s %s: %w", entry.Name, version, err)
		}
		u.log.Info("upgraded plugin", "name", entry.Name, "version", version)
		result.Upgraded = append(result.Upgraded, entry.Name)
	}
	return result, errors.Join(errs...)
}
