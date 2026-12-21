// File: internal/cmd/root.go
package cmd

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

var (
	log *slog.Logger

	Version string

	cfgFile    string
	initCfgDir string
	cmdToken   string
	cmdRegion  string
)

// NewRootCmd assembles the forge CLI command tree.
func NewRootCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "forge",
		Short: "Manage IRIS records and workflows",
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			if err := initConfig(cmd); err != nil {
				return err
			}
			l, _, err := initLogger(cmd.ErrOrStderr(), "info", "")
			if err != nil {
				return err
			}
			log = l
			cmdRegion = resolveRegion(cmdRegion)
			return nil
		},
		PersistentPostRun: func(_ *cobra.Command, _ []string) {
			// cleanup intentionally omitted
		},
	}

	c.PersistentFlags().StringVar(&cfgFile, "config", "", "Config file (default ~/.forge/config.yaml)")
	c.PersistentFlags().StringVar(&cmdToken, "token", "", "API token")
	c.PersistentFlags().StringVar(&cmdRegion, "region", "", "IRIS region (na, emea, apac)")

	c.AddCommand(newIrisCmd())
	return c
}

func initConfig(cmd *cobra.Command) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("finding home directory: %w", err)
	}
	initCfgDir = filepath.Join(home, ".forge")
	if cfgFile == "" {
		cfgFile = filepath.Join(initCfgDir, "config.yaml")
	}
	viper.SetConfigFile(cfgFile)
	viper.SetEnvPrefix("FORGE")
	viper.AutomaticEnv()
	if err := viper.ReadInConfig(); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("reading config: %w", err)
	}
	bindFlags(cmd)

	if cmdToken == "" {
		cmdToken = viper.GetString("token")
	}
	return nil
}

func bindFlags(cmd *cobra.Command) {
	cmd.Flags().VisitAll(func(f *pflag.Flag) {
		key := strings.ReplaceAll(f.Name, "-", "_")
		if !f.Changed && viper.IsSet(key) {
			_ = cmd.Flags().Set(f.Name, viper.GetString(key))
		}
	})
}

func resolveRegion(region string) string {
	region = strings.ToLower(strings.TrimSpace(region))
	if region == "" {
		return "na"
	}
	return region
}
