package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"

	"gopkg.in/yaml.v3"
)

// ConfigFile is the repository-level settings file, .backlog/config.yaml. It
// records the format version of the backlog as a whole, which is what
// `backlog migrate` reads to know which upgrades a backlog still needs, and
// it is the place future per-repository settings go.
const ConfigFile = "config.yaml"

// The repository format versions. A backlog with no config file is version
// 1: it predates the file, and its tasks are numbered sequentially.
const (
	// RepoVersionSequential is a backlog whose tasks carry sequential
	// numbers, as every backlog did before random identifiers.
	RepoVersionSequential = 1
	// RepoVersionRandomIDs is a backlog whose tasks all carry random
	// identifiers; see task.NewID.
	RepoVersionRandomIDs = 2
)

// RepoVersion is the repository format version this build writes and
// understands.
const RepoVersion = RepoVersionRandomIDs

// Config is the content of the config file.
type Config struct {
	// Version is the repository format version, see RepoVersion.
	Version int
	// Present reports whether the file exists at all.
	Present bool
}

// ConfigPath is where the config file lives.
func (s *Store) ConfigPath() string { return filepath.Join(s.Root, ConfigFile) }

// ReadConfig reads the config file. A missing file is not an error: it is a
// backlog older than the file, version RepoVersionSequential.
func (s *Store) ReadConfig() (Config, error) {
	data, err := os.ReadFile(s.ConfigPath())
	if errors.Is(err, fs.ErrNotExist) {
		return Config{Version: RepoVersionSequential}, nil
	}
	if err != nil {
		return Config{}, err
	}
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return Config{}, fmt.Errorf("%s/%s is not valid YAML: %w", DirName, ConfigFile, err)
	}
	cfg := Config{Present: true}
	if len(root.Content) == 0 {
		return Config{}, fmt.Errorf("%s/%s is empty; it must declare a version", DirName, ConfigFile)
	}
	m := root.Content[0]
	if m.Kind != yaml.MappingNode {
		return Config{}, fmt.Errorf("%s/%s must be a mapping", DirName, ConfigFile)
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value != "version" {
			continue // a setting from a newer build; not this one's to judge
		}
		v, err := strconv.Atoi(m.Content[i+1].Value)
		if err != nil || v <= 0 {
			return Config{}, fmt.Errorf("%s/%s: version must be a positive integer, found %q",
				DirName, ConfigFile, m.Content[i+1].Value)
		}
		cfg.Version = v
	}
	if cfg.Version == 0 {
		return Config{}, fmt.Errorf("%s/%s does not declare a version", DirName, ConfigFile)
	}
	return cfg, nil
}

// configHeader explains the file to whoever opens it.
const configHeader = `# Repository settings for backlog. version is the format of this backlog
# as a whole; 'backlog migrate' upgrades an older one and bumps it.
`

// WriteConfig writes the config file atomically, setting its version.
func (s *Store) WriteConfig(version int) error {
	data := fmt.Sprintf("%sversion: %d\n", configHeader, version)
	return WriteFileAtomic(s.ConfigPath(), []byte(data))
}
