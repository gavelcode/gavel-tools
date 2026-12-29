package dddcheck

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/gavelcode/gavel-tools/lint/archtest"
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
	Application    []string
	Infrastructure []string
	Published      []string
	ContextFree    []string
	Messages       []string
	UserInterface  []string
	EntryMethods   []string
	Loaders        []string
	Contexts       []Context
	Allow          []Allowance
}

type Context struct {
	Name   string
	Path   string
	Tables []string
}

type Allowance struct {
	Rule   string
	Path   string
	Symbol string
	Reason string
}

func DefaultMessages() []string {
	return []string{"Command", "Query"}
}

func DefaultEntryMethods() []string {
	return []string{"Execute", "Handle"}
}

func DefaultLoaders() []string {
	return []string{"Reconstitute", "reconstitute", "Restore", "restore", "Rehydrate", "rehydrate"}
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
	if config.Messages == nil {
		config.Messages = DefaultMessages()
	}
	if config.EntryMethods == nil {
		config.EntryMethods = DefaultEntryMethods()
	}
	if config.Loaders == nil {
		config.Loaders = DefaultLoaders()
	}
	return config
}

func (config Config) Enabled() bool {
	return len(config.Domain) > 0 || len(config.Contexts) > 0 || len(config.Application) > 0 || len(config.ContextFree) > 0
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

type contextSection struct {
	Path   string   `yaml:"path"`
	Tables []string `yaml:"tables"`
}

type allowSection struct {
	Rule   string `yaml:"rule"`
	Path   string `yaml:"path"`
	Symbol string `yaml:"symbol"`
	Reason string `yaml:"reason"`
}

type section struct {
	Domain         []string                  `yaml:"domain"`
	Kernel         []string                  `yaml:"kernel"`
	Roles          map[string][]string       `yaml:"roles"`
	BannedSuffixes []string                  `yaml:"banned_suffixes"`
	Factories      []string                  `yaml:"factories"`
	Disable        []string                  `yaml:"disable"`
	Application    []string                  `yaml:"application"`
	Infrastructure []string                  `yaml:"infrastructure"`
	Published      []string                  `yaml:"published"`
	ContextFree    []string                  `yaml:"context_free"`
	Messages       []string                  `yaml:"messages"`
	UserInterface  []string                  `yaml:"userinterface"`
	EntryMethods   []string                  `yaml:"entry_methods"`
	Loaders        []string                  `yaml:"loaders"`
	Contexts       map[string]contextSection `yaml:"contexts"`
	Allow          []allowSection            `yaml:"allow"`
}

func LoadConfig(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}
	return parseConfig(data)
}

func parseConfig(source []byte) (Config, error) {
	var document struct {
		DDD yaml.Node `yaml:"ddd"`
	}
	if err := yaml.Unmarshal(source, &document); err != nil {
		return Config{}, fmt.Errorf("parse YAML: %w", err)
	}
	if err := rejectUnknownTopLevelKeys(source); err != nil {
		return Config{}, err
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

func rejectUnknownTopLevelKeys(source []byte) error {
	var root yaml.Node
	if err := yaml.Unmarshal(source, &root); err != nil || len(root.Content) == 0 || root.Content[0].Kind != yaml.MappingNode {
		return nil
	}
	known := archtest.KnownTopLevelKeys()
	pairs := root.Content[0].Content
	for position := 0; position+1 < len(pairs); position += 2 {
		key := pairs[position]
		if !slices.Contains(known, key.Value) {
			return fmt.Errorf("%w: line %d: key %q is not read by archtest or dddcheck", ErrInvalidConfig, key.Line, key.Value)
		}
	}
	return nil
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
	if len(parsed.Domain) == 0 && len(parsed.Contexts) == 0 && len(parsed.Application) == 0 && len(parsed.ContextFree) == 0 {
		return Config{}, fmt.Errorf("%w: ddd.domain needs at least one pattern", ErrInvalidConfig)
	}
	if err := rejectBlankPatterns(parsed); err != nil {
		return Config{}, err
	}
	roles, err := buildRoles(parsed.Roles)
	if err != nil {
		return Config{}, err
	}
	if err := rejectUnknownDisabled(parsed.Disable); err != nil {
		return Config{}, err
	}
	contexts, err := buildContexts(parsed.Contexts)
	if err != nil {
		return Config{}, err
	}
	allow, err := buildAllowances(parsed.Allow)
	if err != nil {
		return Config{}, err
	}
	return Config{
		Domain:         parsed.Domain,
		Kernel:         parsed.Kernel,
		Roles:          roles,
		BannedSuffixes: parsed.BannedSuffixes,
		Factories:      parsed.Factories,
		Disable:        parsed.Disable,
		Application:    parsed.Application,
		Infrastructure: parsed.Infrastructure,
		Published:      parsed.Published,
		ContextFree:    parsed.ContextFree,
		Messages:       parsed.Messages,
		UserInterface:  parsed.UserInterface,
		EntryMethods:   parsed.EntryMethods,
		Loaders:        parsed.Loaders,
		Contexts:       contexts,
		Allow:          allow,
	}.WithDefaults(), nil
}

func rejectUnknownDisabled(disabled []string) error {
	for _, rule := range disabled {
		if !knownRule(rule) {
			return fmt.Errorf("%w: ddd.disable names unknown rule %q", ErrInvalidConfig, rule)
		}
	}
	return nil
}

func rejectBlankPatterns(parsed section) error {
	lists := []struct {
		key      string
		patterns []string
	}{
		{"domain", parsed.Domain},
		{"kernel", parsed.Kernel},
		{"application", parsed.Application},
		{"infrastructure", parsed.Infrastructure},
		{"published", parsed.Published},
		{"context_free", parsed.ContextFree},
		{"messages", parsed.Messages},
		{"userinterface", parsed.UserInterface},
		{"entry_methods", parsed.EntryMethods},
		{"loaders", parsed.Loaders},
	}
	for _, list := range lists {
		if slices.ContainsFunc(list.patterns, blank) {
			return fmt.Errorf("%w: ddd.%s holds a blank pattern", ErrInvalidConfig, list.key)
		}
	}
	return nil
}

func buildContexts(declared map[string]contextSection) ([]Context, error) {
	owners := map[string]string{}
	paths := map[string]string{}
	contexts := make([]Context, 0, len(declared))
	for _, contextName := range slices.Sorted(maps.Keys(declared)) {
		entry := declared[contextName]
		if blank(entry.Path) {
			return nil, fmt.Errorf("%w: ddd.contexts.%s needs a path", ErrInvalidConfig, contextName)
		}
		if owner, taken := paths[entry.Path]; taken {
			return nil, fmt.Errorf("%w: path %q is declared by contexts %s and %s", ErrInvalidConfig, entry.Path, owner, contextName)
		}
		paths[entry.Path] = contextName
		tables := make([]string, 0, len(entry.Tables))
		for _, table := range entry.Tables {
			if blank(table) {
				return nil, fmt.Errorf("%w: ddd.contexts.%s holds a blank table", ErrInvalidConfig, contextName)
			}
			normalised := NormaliseTable(table)
			if owner, taken := owners[normalised]; taken {
				return nil, fmt.Errorf("%w: table %q is declared by contexts %s and %s", ErrInvalidConfig, normalised, owner, contextName)
			}
			owners[normalised] = contextName
			tables = append(tables, normalised)
		}
		slices.Sort(tables)
		contexts = append(contexts, Context{Name: contextName, Path: entry.Path, Tables: tables})
	}
	return contexts, nil
}

func buildAllowances(declared []allowSection) ([]Allowance, error) {
	var allowances []Allowance
	for position, entry := range declared {
		if !knownRule(entry.Rule) {
			return nil, fmt.Errorf("%w: ddd.allow[%d] names unknown rule %q", ErrInvalidConfig, position, entry.Rule)
		}
		if blank(entry.Path) {
			return nil, fmt.Errorf("%w: ddd.allow[%d] needs a path", ErrInvalidConfig, position)
		}
		if blank(entry.Reason) {
			return nil, fmt.Errorf("%w: ddd.allow[%d] needs a reason", ErrInvalidConfig, position)
		}
		allowances = append(allowances, Allowance(entry))
	}
	return allowances, nil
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
