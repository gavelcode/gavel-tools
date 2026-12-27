package archtest

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"strings"

	"gopkg.in/yaml.v3"
)

var ErrInvalidConfig = errors.New("invalid architecture config")

type Config struct {
	Layers       map[string][]string
	Rules        []Rule
	DetectCycles bool
}

type Rule struct {
	Name   string
	Source string
	Deny   []string
}

type configDTO struct {
	Version      int                 `yaml:"version"`
	Module       string              `yaml:"module"`
	Layers       map[string][]string `yaml:"layers"`
	Rules        []ruleDTO           `yaml:"rules"`
	DetectCycles bool                `yaml:"detect_cycles"`
	Generic      genericDTO          `yaml:"generic"`
	DDD          yaml.Node           `yaml:"ddd"`
}

type ruleDTO struct {
	Name   string   `yaml:"name"`
	Source string   `yaml:"source"`
	Deny   []string `yaml:"deny"`
}

type genericDTO struct {
	NoCyclicalDeps bool `yaml:"no_circular_deps"`
}

func KnownTopLevelKeys() []string {
	configType := reflect.TypeFor[configDTO]()
	keys := make([]string, 0, configType.NumField())
	for position := range configType.NumField() {
		keys = append(keys, configType.Field(position).Tag.Get("yaml"))
	}
	return keys
}

func LoadConfig(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}

	return parseConfig(data)
}

func parseConfig(data []byte) (Config, error) {
	var parsedConfig configDTO
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&parsedConfig); err != nil && !errors.Is(err, io.EOF) {
		return Config{}, fmt.Errorf("%w: %w", ErrInvalidConfig, err)
	}

	if len(parsedConfig.Layers) == 0 {
		return Config{}, fmt.Errorf("%w: at least one layer is required", ErrInvalidConfig)
	}

	return buildConfig(parsedConfig)
}

func buildConfig(parsedConfig configDTO) (Config, error) {
	rules := make([]Rule, 0, len(parsedConfig.Rules))
	for position, ruleEntry := range parsedConfig.Rules {
		if err := validateRule(position, ruleEntry, parsedConfig.Layers); err != nil {
			return Config{}, err
		}
		rules = append(rules, Rule{
			Name:   ruleEntry.Name,
			Source: ruleEntry.Source,
			Deny:   append([]string{}, ruleEntry.Deny...),
		})
	}

	return Config{
		Layers:       copyLayers(parsedConfig.Layers),
		Rules:        rules,
		DetectCycles: parsedConfig.DetectCycles || parsedConfig.Generic.NoCyclicalDeps,
	}, nil
}

func validateRule(position int, ruleEntry ruleDTO, layers map[string][]string) error {
	if strings.TrimSpace(ruleEntry.Name) == "" {
		return fmt.Errorf("%w: rules[%d] needs a name", ErrInvalidConfig, position)
	}
	if strings.TrimSpace(ruleEntry.Source) == "" {
		return fmt.Errorf("%w: rules[%d] (%q) needs a source", ErrInvalidConfig, position, ruleEntry.Name)
	}
	if len(ruleEntry.Deny) == 0 {
		return fmt.Errorf("%w: rules[%d] (%q) needs a deny list", ErrInvalidConfig, position, ruleEntry.Name)
	}
	return validateRuleReferences(ruleEntry, layers)
}

func validateRuleReferences(ruleEntry ruleDTO, layers map[string][]string) error {
	if _, ok := layers[ruleEntry.Source]; !ok {
		return fmt.Errorf("%w: rule %q references undefined source layer %q", ErrInvalidConfig, ruleEntry.Name, ruleEntry.Source)
	}
	for _, deny := range ruleEntry.Deny {
		if _, ok := layers[deny]; !ok {
			return fmt.Errorf("%w: rule %q references undefined deny layer %q", ErrInvalidConfig, ruleEntry.Name, deny)
		}
	}
	return nil
}

func copyLayers(layers map[string][]string) map[string][]string {
	result := make(map[string][]string, len(layers))
	for name, patterns := range layers {
		result[name] = append([]string{}, patterns...)
	}
	return result
}
