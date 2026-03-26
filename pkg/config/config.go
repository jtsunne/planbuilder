package config

import (
	"bufio"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Config holds all configuration values for PlanBuilder.
type Config struct {
	MaxIterations       int
	MaxVerifyIterations int
	OutputDir           string
	ClaudeCommand       string
	CodexCommand        string
	ClaudeArgs          string
	CodexArgs           string
	IterationDelay      time.Duration
}

// CLIOverrides holds values from CLI flags that override config file settings.
// Zero values are treated as "not set" and do not override.
type CLIOverrides struct {
	ConfigDir           string
	OutputDir           string
	MaxIterations       int
	MaxVerifyIterations int
}

const (
	globalConfigDir = ".config/planbuilder"
	localConfigDir  = ".planbuilder"
	configFileName  = "config"
	promptsDir      = "prompts"
)

// Load builds a Config by merging: embedded defaults -> global config -> local config -> CLI overrides.
func Load(overrides CLIOverrides) (*Config, error) {
	cfg, err := loadEmbeddedDefaults()
	if err != nil {
		return nil, fmt.Errorf("load embedded defaults: %w", err)
	}

	homeDir, err := os.UserHomeDir()
	if err == nil {
		globalPath := filepath.Join(homeDir, globalConfigDir, configFileName)
		if err := mergeFromFile(cfg, globalPath); err != nil {
			return nil, fmt.Errorf("load global config: %w", err)
		}
	}

	localPath := filepath.Join(localConfigDir, configFileName)
	if err := mergeFromFile(cfg, localPath); err != nil {
		return nil, fmt.Errorf("load local config: %w", err)
	}

	if overrides.ConfigDir != "" {
		customPath := filepath.Join(overrides.ConfigDir, configFileName)
		if err := mergeFromFile(cfg, customPath); err != nil {
			return nil, fmt.Errorf("load custom config: %w", err)
		}
	}

	applyOverrides(cfg, overrides)

	if cfg.MaxIterations < 1 {
		return nil, fmt.Errorf("max_iterations must be >= 1, got %d", cfg.MaxIterations)
	}
	if cfg.MaxVerifyIterations < 1 {
		return nil, fmt.Errorf("max_verify_iterations must be >= 1, got %d", cfg.MaxVerifyIterations)
	}

	return cfg, nil
}

// LoadPrompt loads a prompt template by name, searching: local -> global -> embedded.
// The name should not include a file extension (e.g. "create_plan").
func LoadPrompt(name string, configDir string) (string, error) {
	filename := name + ".txt"

	if configDir != "" {
		path := filepath.Join(configDir, promptsDir, filename)
		if content, err := os.ReadFile(path); err == nil {
			return string(content), nil
		}
	}

	localPath := filepath.Join(localConfigDir, promptsDir, filename)
	if content, err := os.ReadFile(localPath); err == nil {
		return string(content), nil
	}

	homeDir, err := os.UserHomeDir()
	if err == nil {
		globalPath := filepath.Join(homeDir, globalConfigDir, promptsDir, filename)
		if content, err := os.ReadFile(globalPath); err == nil {
			return string(content), nil
		}
	}

	content, err := embeddedDefaults.ReadFile(path.Join("defaults", promptsDir, filename))
	if err != nil {
		return "", fmt.Errorf("prompt %q not found in any config location or embedded defaults", name)
	}
	return string(content), nil
}

// ReplaceVariables replaces {{KEY}} placeholders in a prompt template with provided values.
func ReplaceVariables(prompt string, vars map[string]string) string {
	result := prompt
	for key, value := range vars {
		placeholder := "{{" + key + "}}"
		result = strings.ReplaceAll(result, placeholder, value)
	}
	return result
}

func loadEmbeddedDefaults() (*Config, error) {
	data, err := embeddedDefaults.ReadFile(path.Join("defaults", configFileName))
	if err != nil {
		return nil, err
	}
	cfg := &Config{}
	if err := parseINI(string(data), cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}

func mergeFromFile(cfg *Config, path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	return parseINI(string(data), cfg)
}

func parseINI(data string, cfg *Config) error {
	scanner := bufio.NewScanner(strings.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "[") {
			continue
		}

		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}

		key := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(parts[1])
		if value == "" {
			continue
		}

		switch key {
		case "max_iterations":
			n, err := parseInt(value)
			if err != nil {
				return fmt.Errorf("invalid max_iterations: %w", err)
			}
			cfg.MaxIterations = n
		case "max_verify_iterations":
			n, err := parseInt(value)
			if err != nil {
				return fmt.Errorf("invalid max_verify_iterations: %w", err)
			}
			cfg.MaxVerifyIterations = n
		case "output_dir":
			cfg.OutputDir = value
		case "claude_command":
			cfg.ClaudeCommand = value
		case "codex_command":
			cfg.CodexCommand = value
		case "claude_args":
			cfg.ClaudeArgs = value
		case "codex_args":
			cfg.CodexArgs = value
		case "iteration_delay":
			d, err := time.ParseDuration(value)
			if err != nil {
				return fmt.Errorf("invalid iteration_delay: %w", err)
			}
			cfg.IterationDelay = d
		}
	}
	return scanner.Err()
}

func parseInt(s string) (int, error) {
	return strconv.Atoi(s)
}

func applyOverrides(cfg *Config, o CLIOverrides) {
	if o.OutputDir != "" {
		cfg.OutputDir = o.OutputDir
	}
	if o.MaxIterations > 0 {
		cfg.MaxIterations = o.MaxIterations
	}
	if o.MaxVerifyIterations > 0 {
		cfg.MaxVerifyIterations = o.MaxVerifyIterations
	}
}
