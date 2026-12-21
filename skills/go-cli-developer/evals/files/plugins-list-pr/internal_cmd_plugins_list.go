// File: internal/cmd/plugins_list.go
package cmd

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/example/forge/internal/plugins"
	"github.com/example/forge/pkg/output"
)

var (
	pluginsListSource string
	pluginsListOutput string
)

func newPluginsListCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "list [installed|available]",
		Short: "List plugins",
		RunE:  newPluginsListRunE,
	}
	c.Flags().StringVarP(&pluginsListSource, "source", "s", "", "Only list plugins from this source")
	c.Flags().StringVarP(&pluginsListOutput, "output", "o", "table", "Output format: table or json")
	return c
}

func newPluginsListRunE(_ *cobra.Command, args []string) error {
	if len(args) != 1 {
		return errors.New("expected exactly one argument: installed or available")
	}
	return runPluginsList(args[0])
}

// runPluginsList does the actual work so the RunE stays small.
func runPluginsList(mode string) error {
	rows, err := plugins.List(plugins.ListOpts{
		Mode:   mode,
		Source: pluginsListSource,
		Token:  cmdToken,
	})
	if err != nil {
		log.Error("listing plugins", "err", err)
		return err
	}
	if pluginsListOutput == "json" {
		b, _ := json.Marshal(rows)
		fmt.Println(string(b))
		return nil
	}
	_ = output.PrintTable(nil, []string{"NAME", "VERSION", "SOURCE"}, toTableRows(rows))
	return nil
}

func toTableRows(rows []plugins.Row) [][]string {
	out := make([][]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, []string{r.Name, r.Version, r.Source})
	}
	return out
}
