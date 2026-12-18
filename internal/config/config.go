package config

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	DefaultBaseURL = "https://api.flashcat.cloud"
	configDirName  = ".flashduty"
	configFileName = "config.yaml"
)

// Config is the saved CLI configuration. It holds at most one credential:
// an App Key or an OAuth sign-in; saving one clears the other.
type Config struct {
	AppKey  string `yaml:"app_key,omitempty"`
	BaseURL string `yaml:"base_url"`
	OAuth   *OAuth `yaml:"oauth,omitempty"`
}

// OAuth is a browser sign-in made by `flashduty login`. Its tokens were
// issued for BaseURL and are only ever sent there.
type OAuth struct {
	BaseURL       string    `yaml:"base_url"`
	TokenEndpoint string    `yaml:"token_endpoint"`
	AccessToken   string    `yaml:"access_token"`
	RefreshToken  string    `yaml:"refresh_token"`
	Expiry        time.Time `yaml:"expiry"`
}

func ConfigDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, configDirName)
}

func ConfigPath() string {
	return filepath.Join(ConfigDir(), configFileName)
}

// Read returns the config file as saved, without environment overrides. Read
// it, change it and Save it to update the file.
func Read() (*Config, error) {
	cfg := &Config{}
	data, err := os.ReadFile(ConfigPath())
	if err == nil {
		if err := yaml.Unmarshal(data, cfg); err != nil {
			return nil, fmt.Errorf("failed to parse config file: %w", err)
		}
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = DefaultBaseURL
	}
	return cfg, nil
}

// Load reads config from file, then overlays environment variables.
// Flag overrides are applied by the caller.
func Load() (*Config, error) {
	cfg, err := Read()
	if err != nil {
		return nil, err
	}

	if v := os.Getenv("FLASHDUTY_APP_KEY"); v != "" {
		cfg.AppKey = v
	}
	if v := os.Getenv("FLASHDUTY_BASE_URL"); v != "" {
		cfg.BaseURL = v
	}

	return cfg, nil
}

// Save writes the config to disk with restricted permissions.
func Save(cfg *Config) error {
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}
	return writeFile(data)
}

// UpdateOAuth rewrites only the oauth block of the config file. It reads the
// file immediately before writing, passes the saved sign-in (nil when there is
// none) to update, and writes the sign-in update returns; an error from update
// leaves the file untouched. Every other key, including keys this version does
// not know, is written back as read, so a concurrent change to them (such as
// 'config set base_url') survives.
func UpdateOAuth(update func(saved *OAuth) (*OAuth, error)) error {
	var doc yaml.Node
	data, err := os.ReadFile(ConfigPath())
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to read config file: %w", err)
	}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("failed to parse config file: %w", err)
	}
	if doc.Kind == 0 {
		doc = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{{Kind: yaml.MappingNode, Tag: "!!map"}}}
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return fmt.Errorf("failed to parse config file: not a mapping")
	}

	var saved *OAuth
	value := -1
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == "oauth" {
			value = i + 1
			if err := root.Content[value].Decode(&saved); err != nil {
				return fmt.Errorf("failed to parse config file: %w", err)
			}
		}
	}
	next, err := update(saved)
	if err != nil {
		return err
	}

	node := &yaml.Node{}
	if err := node.Encode(next); err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}
	if value >= 0 {
		root.Content[value] = node
	} else {
		root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "oauth"}, node)
	}
	out, err := yaml.Marshal(&doc)
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}
	return writeFile(out)
}

// writeFile replaces the config file with data. It writes a temporary file and
// renames it over the config, so a concurrent reader (another CLI process
// refreshing the same sign-in) sees the old or the new file, never a partial
// one. A config file that is a symlink stays one: the file it points to is
// the one replaced.
func writeFile(data []byte) error {
	if err := os.MkdirAll(ConfigDir(), 0700); err != nil {
		return fmt.Errorf("failed to create config directory: %w", err)
	}
	target := ConfigPath()
	if resolved, err := filepath.EvalSymlinks(target); err == nil {
		target = resolved
	}

	tmp, err := os.CreateTemp(filepath.Dir(target), configFileName+".*")
	if err != nil {
		return fmt.Errorf("failed to write config file: %w", err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("failed to write config file: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("failed to write config file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("failed to write config file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("failed to write config file: %w", err)
	}
	// On Windows the rename fails while another process has the config open
	// for reading; such reads are brief, so retry for a moment.
	for attempt := 0; ; attempt++ {
		err = os.Rename(tmp.Name(), target)
		if err == nil {
			return nil
		}
		if attempt == 20 {
			return fmt.Errorf("failed to write config file: %w", err)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

// MaskKey partially masks an app key for display.
func MaskKey(key string) string {
	if len(key) <= 8 {
		return "****"
	}
	return key[:4] + "..." + key[len(key)-4:]
}

// ConfigSource returns the source of a config value for display.
func ConfigSource(key string) string {
	switch key {
	case "app_key":
		if os.Getenv("FLASHDUTY_APP_KEY") != "" {
			return "(from env FLASHDUTY_APP_KEY)"
		}
	case "base_url":
		if os.Getenv("FLASHDUTY_BASE_URL") != "" {
			return "(from env FLASHDUTY_BASE_URL)"
		}
	}
	if _, err := os.Stat(ConfigPath()); err == nil {
		return fmt.Sprintf("(from %s)", ConfigPath())
	}
	return "(default)"
}
