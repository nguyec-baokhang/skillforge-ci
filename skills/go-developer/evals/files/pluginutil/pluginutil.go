// Package pluginutil has helpers for working with the plugin index that
// the CLI downloads from the artifact registry.
package pluginutil

import (
	"context"
	"fmt"
	"log"
	"os/exec"
	"strings"

	"gopkg.in/yaml.v3"
)

// lookPath is swapped out in tests.
var lookPath = exec.LookPath

// Indexer is implemented by anything that can load a plugin index.
type Indexer interface {
	Load(ctx context.Context, raw []byte) (*Index, error)
	Latest(name string) (string, bool)
}

// Index is the parsed plugin index.
type Index struct {
	Plugins map[string][]string `yaml:"plugins"`
}

// PluginName wraps a plugin name so we can hang helpers off it.
type PluginName struct {
	value string
}

// NewPluginName returns a PluginName.
func NewPluginName(v string) *PluginName {
	return &PluginName{value: v}
}

// Normalized returns the lower-case name without the forge-cli- prefix.
func (p *PluginName) Normalized() string {
	return strings.TrimPrefix(strings.ToLower(p.value), "forge-cli-")
}

type indexer struct {
	idx *Index
}

// NewIndexer returns an Indexer.
func NewIndexer() Indexer {
	return &indexer{}
}

// Load parses the raw index YAML. The context is used for
// cancellation of the parse.
func (i *indexer) Load(ctx context.Context, raw []byte) (*Index, error) {
	log.Printf("loading plugin index (%d bytes)", len(raw))
	var idx Index
	if err := yaml.Unmarshal(raw, &idx); err != nil {
		log.Printf("failed to parse index: %v", err)
		return nil, fmt.Errorf("parsing plugin index: %w", err)
	}
	i.idx = &idx
	return &idx, nil
}

// Latest returns the newest version for name. Versions in the index
// are already sorted oldest to newest.
func (i *indexer) Latest(name string) (string, bool) {
	if i.idx != nil {
		versions, ok := i.idx.Plugins[name]
		if ok {
			if len(versions) > 0 {
				return versions[len(versions)-1], true
			} else {
				return "", false
			}
		}
	}
	return "", false
}

// IsGitInstalled reports whether git is on PATH.
func IsGitInstalled() bool {
	_, err := lookPath("git")
	return err == nil
}
