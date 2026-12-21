// File: internal/cmd/plugins_upgrade.go
package cmd

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/example/forge/internal/plugins"
	"github.com/example/forge/pkg/credentials"
	"github.com/example/forge/pkg/output"
)

const pluginsUpgradeDesc = `Upgrade every installed plugin to the latest version published in the
source it was installed from. Plugins that are already current are left alone.`

func newPluginsUpgradeCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "upgrade",
		Short: "Upgrade all installed plugins",
		Long:  pluginsUpgradeDesc,
		Example: `  # Upgrade every installed plugin
  forge plugins upgrade

  # Upgrade with debug output for troubleshooting
  forge plugins upgrade --log-level debug`,
		Args: cobra.NoArgs,
		RunE: newPluginsUpgradeCmdRun,
	}
	return c
}

func newPluginsUpgradeCmdRun(cmd *cobra.Command, _ []string) error {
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

	upgrader := plugins.NewUpgrader(log, initCfgDir, token)
	result, err := upgrader.UpgradeAll()
	_ = output.PrintTable(
		cmd.OutOrStdout(),
		[]string{"Upgraded", "Current", "Failed"},
		[][]string{{
			strings.Join(result.Upgraded, ", "),
			strings.Join(result.Current, ", "),
			strings.Join(result.Failed, ", "),
		}},
	)
	if err != nil {
		log.Error("upgrading plugins", "err", err)
		return err
	}
	return nil
}
