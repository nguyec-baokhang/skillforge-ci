// File: internal/cmd/iris.go
package cmd

import "github.com/spf13/cobra"

func newIrisCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "forge-iris",
		Short: "Query and manage IRIS records",
		Long:  "Query and manage IRIS application records, owners, and support groups.",
	}
	c.AddCommand(newIrisQueryCmd())
	c.AddCommand(newIrisOwnersCmd())
	return c
}
