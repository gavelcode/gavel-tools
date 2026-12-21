package dddcheck

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

var ErrInvalidConfig = errors.New("invalid ddd config")

type Role string

const (
	RoleAggregates   Role = "aggregates"
	RoleValueObjects Role = "valueobjects"
	RoleRepositories Role = "repositories"
	RoleServices     Role = "services"
)

func allRoles() []Role {
	return []Role{RoleAggregates, RoleValueObjects, RoleRepositories, RoleServices}
}

type Config struct {
	Domain         []string
	Kernel         []string
	Roles          map[Role][]string
	BannedSuffixes []string
	Factories      []string
	Disable        []string
}

func DefaultBannedSuffixes() []string {
	return []string{"Service", "Util", "Utils", "Helper", "Manager", "Input", "Snapshot", "Search", "Dto"}
}

func DefaultFactories() []string {
	return []string{"new", "New", "create", "Create", "from", "From", "parse", "Parse"}
}

func (config Config) WithDefaults() Config {
	if config.BannedSuffixes == nil {
		config.BannedSuffixes = DefaultBannedSuffixes()
	}
	if config.Factories == nil {
		config.Factories = DefaultFactories()
	}
	return config
}

func (config Config) Enabled() bool {
	return len(config.Domain) > 0
}

func (config Config) hasRoleDirectories() bool {
	for _, directories := range config.Roles {
		if len(directories) > 0 {
			return true
		}
	}
	return false
}

func (config Config) disabled(rule string) bool {
	return slices.Contains(config.Disable, rule)
}

type section struct {
	Domain         []string            `yaml:"domain"`
	Kernel         []string            `yaml:"kernel"`
	Roles          map[string][]string `yaml:"roles"`
	BannedSuffixes []string            `yaml:"banned_suffixes"`
	Factories      []string            `yaml:"factories"`
	Disable        []string            `yaml:"disable"`
}

func LoadConfig(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}
	return parseConfig(data)
}

func parseConfig(data []byte) (Config, error) {
	var document struct {
		DDD yaml.Node `yaml:"ddd"`
	}
	if err := yaml.Unmarshal(data, &document); err != nil {
		return Config{}, fmt.Errorf("parse YAML: %w", err)
	}
	if document.DDD.Kind == 0 {
		return Config{}, nil
	}
	parsed, err := decodeStrict(&document.DDD)
	if err != nil {
		return Config{}, err
	}
	return buildConfig(parsed)
}

func decodeStrict(node *yaml.Node) (section, error) {
	encoded, _ := yaml.Marshal(node)
	decoder := yaml.NewDecoder(bytes.NewReader(encoded))
	decoder.KnownFields(true)
	var parsed section
	if err := decoder.Decode(&parsed); err != nil {
		return section{}, fmt.Errorf("%w: %w", ErrInvalidConfig, err)
	}
	return parsed, nil
}

func buildConfig(parsed section) (Config, error) {
	if len(parsed.Domain) == 0 {
		return Config{}, fmt.Errorf("%w: ddd.domain needs at least one pattern", ErrInvalidConfig)
	}
	if slices.ContainsFunc(parsed.Domain, blank) {
		return Config{}, fmt.Errorf("%w: ddd.domain holds a blank pattern", ErrInvalidConfig)
	}
	if slices.ContainsFunc(parsed.Kernel, blank) {
		return Config{}, fmt.Errorf("%w: ddd.kernel holds a blank pattern", ErrInvalidConfig)
	}
	roles, err := buildRoles(parsed.Roles)
	if err != nil {
		return Config{}, err
	}
	for _, rule := range parsed.Disable {
		if !knownRule(rule) {
			return Config{}, fmt.Errorf("%w: ddd.disable names unknown rule %q", ErrInvalidConfig, rule)
		}
	}
	return Config{
		Domain:         parsed.Domain,
		Kernel:         parsed.Kernel,
		Roles:          roles,
		BannedSuffixes: parsed.BannedSuffixes,
		Factories:      parsed.Factories,
		Disable:        parsed.Disable,
	}.WithDefaults(), nil
}

func buildRoles(declared map[string][]string) (map[Role][]string, error) {
	roles := map[Role][]string{}
	for roleName, directories := range declared {
		parsedRole := Role(roleName)
		if !slices.Contains(allRoles(), parsedRole) {
			return nil, fmt.Errorf("%w: ddd.roles names unknown role %q", ErrInvalidConfig, roleName)
		}
		if slices.ContainsFunc(directories, blank) {
			return nil, fmt.Errorf("%w: ddd.roles.%s holds a blank directory", ErrInvalidConfig, roleName)
		}
		roles[parsedRole] = directories
	}
	return roles, nil
}

func blank(text string) bool {
	return strings.TrimSpace(text) == ""
}
