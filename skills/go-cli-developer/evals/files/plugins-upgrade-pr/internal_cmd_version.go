// File: internal/cmd/version.go
package cmd

import (
	"fmt"
	"runtime"

	"github.com/spf13/cobra"
)

const versionDesc = `Print the forge CLI version along with the Go runtime and platform it was built for.`

func newVersionCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "version",
		Short: "Print the forge CLI version",
		Long:  versionDesc,
		Example: `  # Print the version
  forge version

  # Print the version in a script
  forge version 2>/dev/null`,
		Args: cobra.NoArgs,
		RunE: newVersionCmdRun,
	}
	return c
}

func newVersionCmdRun(cmd *cobra.Command, _ []string) error {
	cmd.SilenceErrors = true
	_, _ = fmt.Fprintf(cmd.OutOrStdout(), "forge %s (%s, %s/%s)\n", Version, runtime.Version(), runtime.GOOS, runtime.GOARCH)
	return nil
}
