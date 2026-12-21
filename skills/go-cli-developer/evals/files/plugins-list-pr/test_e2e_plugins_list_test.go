// File: test/e2e/plugins/list_test.go
package plugins

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPluginsListInstalled(t *testing.T) {
	exitCode, stdout, _ := runCLI(t, []string{"plugins", "list", "installed"}, nil)
	assert.Equal(t, 0, exitCode)
	assert.Contains(t, stdout, "NAME")
}

func TestPluginsListJSON(t *testing.T) {
	exitCode, stdout, _ := runCLI(t, []string{"plugins", "list", "installed", "--output", "json"}, nil)
	assert.Equal(t, 0, exitCode)
	assert.Contains(t, stdout, `"name"`)
}
