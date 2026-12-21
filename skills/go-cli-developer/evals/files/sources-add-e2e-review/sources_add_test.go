// File: test/e2e/sources_add_test.go
package e2e

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/example/forge/pkg/plugins"
)

func TestSourcesAdd(t *testing.T) {
	testCases := []struct {
		name       string
		args       func(dir string) []string
		wantExit   int
		wantStdout any
		wantStderr any
	}{
		{
			name: "Add registry source",
			args: func(_ string) []string {
				return []string{"sources", "add", "--name", "team-tools", "--repo", "team-generic", "--path", "plugins"}
			},
			wantExit:   0,
			wantStdout: "Added source: team-tools",
		},
		{
			name: "Positive - Added source is listed after default",
			args: func(_ string) []string {
				return []string{"sources", "ls"}
			},
			wantExit:   0,
			wantStdout: []string{"team-tools", "default"},
		},
		{
			name: "Positive - Add HTTP source",
			args: func(_ string) []string {
				return []string{"sources", "add", "--backend", "http", "--name", "tools", "--url", "https://registry.example.com/{name}/{version}/{os}/{arch}"}
			},
			wantExit:   0,
			wantStdout: AnyOrder{"Added source:", "tools"},
		},
		{
			name: "Negative - Missing name",
			args: func(_ string) []string {
				return []string{"sources", "add", "--repo", "team-generic"}
			},
			wantExit:   1,
			wantStderr: `required flag(s) "name" not set`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			exitCode, stdout, stderr := runCLI(t, tc.args(t.TempDir()), nil)
			assert.Equal(t, tc.wantExit, exitCode)
			assertOutput(t, "stdout", stdout, tc.wantStdout)
			assertOutput(t, "stderr", stderr, tc.wantStderr)
		})
	}
}

func TestSourcesAddOverwrite(t *testing.T) {
	exitCode, stdout, _ := runCLI(t, []string{"sources", "add", "--name", "team-tools", "--repo", "team-generic", "--path", "plugins-v2", "--force"}, nil)
	assert.Equal(t, 0, exitCode)
	assert.Contains(t, stdout, "Added source: team-tools")
}

func TestSourcesAddPersistsManifest(t *testing.T) {
	dir := t.TempDir()
	store := plugins.NewSourcesStore(dir)
	require.NoError(t, store.Set(plugins.PluginSource{Name: "team-tools", Repo: "team-generic", Path: "plugins"}))

	got, err := store.Get("team-tools")
	require.NoError(t, err)
	require.Equal(t, "team-generic", got.Repo)
}
