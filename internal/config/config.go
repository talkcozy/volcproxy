package config

import (
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server   ServerConfig   `yaml:"server"`
	Models   ModelsConfig   `yaml:"models"`
	APIKeys  []string       `yaml:"api_keys"`
	Database DatabaseConfig `yaml:"database"`
	Reset    ResetConfig    `yaml:"reset"`
	Auth     AuthConfig     `yaml:"auth"`
}

type ServerConfig struct {
	ProxyPort int    `yaml:"proxy_port"`
	WebPort   int    `yaml:"web_port"`
	BaseURL   string `yaml:"base_url"`
}

type ModelsConfig struct {
	Priority   []string `yaml:"priority"`
	DailyQuota int      `yaml:"daily_quota"`
}

type DatabaseConfig struct {
	Path string `yaml:"path"`
}

type ResetConfig struct {
	Timezone string `yaml:"timezone"`
}

type AuthConfig struct {
	AccessKey string `yaml:"access_key"`
	SecretKey string `yaml:"secret_key"`
}

func DefaultConfig() *Config {
	return &Config{
		Server: ServerConfig{
			ProxyPort: 9090,
			WebPort:   9091,
			BaseURL:   "https://ark.cn-beijing.volces.com/api/v3",
		},
		Models: ModelsConfig{
			Priority: []string{
				"doubao-seed-2-0-code-preview-260215",
				"doubao-seed-2-0-pro-260215",
				"doubao-seed-2-0-mini-260215",
				"doubao-seed-2-0-lite-260215",
				"doubao-seed-1-8-251228",
				"deepseek-v3-2-251201",
				"glm-4-7-251222",
			},
			DailyQuota: 500000,
		},
		Database: DatabaseConfig{
			Path: "./data/proxy.db",
		},
		Reset: ResetConfig{
			Timezone: "Asia/Shanghai",
		},
	}
}

func Load(path string) (*Config, error) {
	cfg := DefaultConfig()

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return nil, err
	}

	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, err
	}

	return cfg, nil
}

func (c *Config) Save(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	data, err := yaml.Marshal(c)
	if err != nil {
		return err
	}

	return os.WriteFile(path, data, 0644)
}
