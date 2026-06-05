package main

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"

	_ "embed"

	"gopkg.in/yaml.v3"
)

// ---------------------------------------------------------------------------
// Config loading strategy
//
// 1. Start with DefaultConfig() (hardcoded defaults).
// 2. Load ~/.xor/config.yaml (global user config) — overrides defaults.
// 3. Load <project>/.xor/config.yaml (project-local config) — overrides global.
// 4. Apply CLI flag overrides — highest priority.
// 5. Interpolate ${VAR_NAME} and $VAR environment variables in all string fields.
// 6. Expand ~/ to $HOME/ in all path fields.
//
// The --config CLI flag overrides the project config path. If --config is
// provided, step 3 loads from that path instead of .xor/config.yaml.
// ---------------------------------------------------------------------------

// LoadConfig loads and merges configuration from all sources.
// It applies defaults, global config, project config, and CLI flag overrides
// in order, then interpolates environment variables and expands paths.
func LoadConfig(flags CLIFlags) (*Config, error) {
	// Step 1: Embedded defaults (single source of truth).
	cfg, err := DefaultConfigFromEmbed()
	if err != nil {
		return nil, fmt.Errorf("default config: %w", err)
	}

	// Step 2: Global config (~/.xor/config.yaml).
	home, err := os.UserHomeDir()
	if err == nil {
		globalPath := filepath.Join(home, ".xor", "config.yaml")
		if b, err := os.ReadFile(globalPath); err == nil {
			if err := mergeYAMLIntoConfig(&cfg, b, globalPath); err != nil {
				return nil, fmt.Errorf("global config %s: %w", globalPath, err)
			}
		}
	}

	// Step 3: Project-local config.
	localPath := ".xor/config.yaml"
	if flags.ConfigPath != "" {
		localPath = flags.ConfigPath
	}
	if b, err := os.ReadFile(localPath); err == nil {
		if err := mergeYAMLIntoConfig(&cfg, b, localPath); err != nil {
			return nil, fmt.Errorf("local config %s: %w", localPath, err)
		}
	}

	// Step 4: Apply CLI flag overrides (highest priority).
	applyCLIOverrides(&cfg, flags)

	// Step 5: Interpolate environment variables in all string fields.
	interpolateConfig(&cfg)

	// Step 6: Expand tilde (~) in path fields.
	expandConfigPaths(&cfg)

	return &cfg, nil
}

// ---------------------------------------------------------------------------
// YAML merging
// ---------------------------------------------------------------------------

// mergeYAMLIntoConfig unmarshals YAML bytes into a raw map, then merges
// it into the existing Config. This preserves existing fields that are
// not present in the YAML, while properly merging map fields (providers).
func mergeYAMLIntoConfig(cfg *Config, data []byte, source string) error {
	// First, unmarshal into a generic map to detect which fields are present.
	var raw map[string]any
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return fmt.Errorf("parse %s: %w", source, err)
	}

	// If nothing was parsed, skip.
	if len(raw) == 0 {
		return nil
	}

	// Unmarshal into a temporary Config to get typed values.
	var partial Config
	if err := yaml.Unmarshal(data, &partial); err != nil {
		return fmt.Errorf("parse %s: %w", source, err)
	}

	// Merge the partial config into the existing config.
	mergeConfigs(cfg, &partial, raw)

	return nil
}

// mergeConfigs merges fields from src into dst. For scalar fields, src
// overwrites dst if src's value is non-zero. For map fields, entries from
// src are added to dst (overwriting matching keys). Nested structs are
// merged recursively. The raw map indicates which top-level keys were
// actually present in the YAML, so we can distinguish "explicitly set to
// zero value" from "not present".
func mergeConfigs(dst *Config, src *Config, raw map[string]any) {
	if hasKey(raw, "provider") {
		dst.Provider = src.Provider
	}
	if hasKey(raw, "model") {
		dst.Model = src.Model
	}
	if hasKey(raw, "maxTokens") {
		dst.MaxTokens = src.MaxTokens
	}
	if hasKey(raw, "session") {
		mergeSession(&dst.Session, &src.Session, rawMap(raw, "session"))
	}
	if hasKey(raw, "agent") {
		mergeAgent(&dst.Agent, &src.Agent, rawMap(raw, "agent"))
	}
	if hasKey(raw, "providers") {
		if dst.Providers == nil {
			dst.Providers = make(map[string]ProviderConfig)
		}
		for k, v := range src.Providers {
			if existing, ok := dst.Providers[k]; ok {
				// Merge individual fields for each provider.
				if v.BaseURL != "" {
					existing.BaseURL = v.BaseURL
				}
				if v.APIKey != "" {
					existing.APIKey = v.APIKey
				}
				if v.APIType != "" {
					existing.APIType = v.APIType
				}
				if v.Options != nil {
					if existing.Options == nil {
						existing.Options = make(map[string]any)
					}
					for ok, ov := range v.Options {
						existing.Options[ok] = ov
					}
				}
				dst.Providers[k] = existing
			} else {
				dst.Providers[k] = v
			}
		}
	}
	if hasKey(raw, "verbose") {
		dst.Verbose = src.Verbose
	}
}

func mergeSession(dst *SessionConfig, src *SessionConfig, raw map[string]any) {
	if hasKey(raw, "dir") {
		dst.Dir = src.Dir
	}
	if hasKey(raw, "autoSave") {
		dst.AutoSave = src.AutoSave
	}
}

func mergeAgent(dst *AgentConfig, src *AgentConfig, raw map[string]any) {
	if hasKey(raw, "maxTokens") {
		dst.MaxTokens = src.MaxTokens
	}
	if hasKey(raw, "temperature") {
		dst.Temperature = src.Temperature
	}
	if hasKey(raw, "systemPrompt") {
		dst.SystemPrompt = src.SystemPrompt
	}
	if hasKey(raw, "maxToolIterations") {
		dst.MaxToolIterations = src.MaxToolIterations
	}
}

// ---------------------------------------------------------------------------
// CLI flag overrides
// ---------------------------------------------------------------------------

// applyCLIOverrides applies CLI flag values that were explicitly set.
// Each flag value is applied only if the flag was actually provided on the
// command line.
func applyCLIOverrides(cfg *Config, flags CLIFlags) {
	if flags.Provider != "" {
		cfg.Provider = flags.Provider
	}
	if flags.Model != "" {
		cfg.Model = flags.Model
	}
	if flags.MaxTokensSet {
		cfg.MaxTokens = flags.MaxTokens
	}
	if flags.TemperatureSet {
		cfg.Agent.Temperature = flags.Temperature
	}
	if flags.SessionDir != "" {
		cfg.Session.Dir = flags.SessionDir
	}
	if flags.SystemPrompt != "" {
		cfg.Agent.SystemPrompt = flags.SystemPrompt
	}
	if flags.Verbose {
		cfg.Verbose = true
	}
}

// ---------------------------------------------------------------------------
// Environment variable interpolation
// ---------------------------------------------------------------------------

// interpolateConfig walks the Config struct and replaces ${VAR} and $VAR
// patterns in every string field using ExpandEnv.
func interpolateConfig(cfg *Config) {
	v := reflect.ValueOf(cfg).Elem()
	interpolateValue(v)
}

// interpolateValue recursively walks a reflect.Value and interpolates
// all string fields, including nested structs and map values.
func interpolateValue(v reflect.Value) {
	switch v.Kind() {
	case reflect.String:
		if v.CanSet() {
			expanded := ExpandEnv(v.String())
			// Only set if it actually changed to avoid false diffs.
			if expanded != v.String() {
				v.SetString(expanded)
			}
		}

	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			field := v.Field(i)
			if field.CanSet() {
				interpolateValue(field)
			}
		}

	case reflect.Map:
		iter := v.MapRange()
		// Collect keys first to avoid concurrent map modification issues.
		type entry struct {
			key   reflect.Value
			value reflect.Value
		}
		var entries []entry
		for iter.Next() {
			entries = append(entries, entry{iter.Key(), iter.Value()})
		}
		for _, e := range entries {
			// Interpolate string keys.
			newKey := e.key
			if e.key.Kind() == reflect.String {
				expanded := ExpandEnv(e.key.String())
				if expanded != e.key.String() {
					newKey = reflect.ValueOf(expanded)
				}
			}

				// MapRange returns copies — make an addressable copy for struct values
			// so interpolateValue can SetString on nested fields.
			val := e.value
			if val.Kind() == reflect.Struct {
				copy := reflect.New(val.Type()).Elem()
				copy.Set(val)
				val = copy
			}

			// Interpolate string values, recurse into nested values.
			interpolateValue(val)

			// Always re-set: value may have changed from env interpolation
			v.SetMapIndex(newKey, val)

			// Remove old key if it was expanded to a different value
			if newKey.String() != e.key.String() {
				v.SetMapIndex(e.key, reflect.Value{})
			}
		}

	case reflect.Ptr:
		if !v.IsNil() {
			interpolateValue(v.Elem())
		}

	case reflect.Slice:
		for i := 0; i < v.Len(); i++ {
			interpolateValue(v.Index(i))
		}
	}
}

// ---------------------------------------------------------------------------
// Tilde expansion
// ---------------------------------------------------------------------------

// expandConfigPaths expands ~/ to $HOME/ in all config path fields.
func expandConfigPaths(cfg *Config) {
	cfg.Session.Dir = ExpandTilde(cfg.Session.Dir)
	cfg.Providers = expandProviderPaths(cfg.Providers)
}

func expandProviderPaths(providers map[string]ProviderConfig) map[string]ProviderConfig {
	if providers == nil {
		return nil
	}
	result := make(map[string]ProviderConfig, len(providers))
	for k, v := range providers {
		v.BaseURL = ExpandTilde(v.BaseURL)
		result[k] = v
	}
	return result
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// hasKey reports whether the raw map contains the given key.
func hasKey(m map[string]any, key string) bool {
	_, ok := m[key]
	return ok
}

// rawMap returns the sub-map for a nested key, or an empty map if missing.
func rawMap(m map[string]any, key string) map[string]any {
	if v, ok := m[key]; ok {
		if sub, ok := v.(map[string]any); ok {
			return sub
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Config file discovery
// ---------------------------------------------------------------------------

// FindConfigPath walks upward from cwd looking for .xor/config.yaml.
// Returns the path if found, or empty string if not.
func FindConfigPath() string {
	dir, err := os.Getwd()
	if err != nil {
		return ""
	}

	for {
		path := filepath.Join(dir, ".xor", "config.yaml")
		if _, err := os.Stat(path); err == nil {
			return path
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}

	return ""
}

// ProviderConfigPath returns the standard global config path.
func GlobalConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("home dir: %w", err)
	}
	return filepath.Join(home, ".xor", "config.yaml"), nil
}

// EnsureConfigDir creates ~/.xor and returns the path.
func EnsureConfigDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("home dir: %w", err)
	}
	dir := filepath.Join(home, ".xor")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", fmt.Errorf("mkdir %s: %w", dir, err)
	}
	return dir, nil
}

// WriteDefaultConfig writes the embedded defaults to the given path.
func WriteDefaultConfig(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("mkdir %s: %w", dir, err)
	}
	return os.WriteFile(path, defaultConfigYAML, 0644)
}

// ---------------------------------------------------------------------------
// Embedded default config
// ---------------------------------------------------------------------------

//go:embed default.yaml
var defaultConfigYAML []byte

// DefaultConfigFromEmbed returns a Config parsed from the embedded
// default.yaml. This is the canonical source of defaults; DefaultConfig()
// is kept in sync manually.
func DefaultConfigFromEmbed() (Config, error) {
	var cfg Config
	if err := yaml.Unmarshal(defaultConfigYAML, &cfg); err != nil {
		return cfg, fmt.Errorf("embedded default config: %w", err)
	}
	// Providers map needs special handling since YAML keys with hyphens
	// need explicit map merging.
	// Parse again into raw map to get provider entries.
	var raw map[string]any
	if err := yaml.Unmarshal(defaultConfigYAML, &raw); err == nil {
		if providersRaw, ok := raw["providers"].(map[string]any); ok {
			for name := range providersRaw {
				if _, exists := cfg.Providers[name]; !exists && cfg.Providers != nil {
					// Provider entry wasn't deserialized — skip, it'll be empty.
				}
			}
		}
	}
	return cfg, nil
}
