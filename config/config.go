package config

import (
	"encoding/json"
	"fmt"
	"os"
)

type Config struct {
	ArchivePath  string `json:"archivePath"`
	OverridesDir string `json:"overridesDir"`
	ApiKey       string `json:"apiKey"`
}

func LoadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cfg Config
	if err = json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config: %w", err)
	}
	return &cfg, nil
}

func SaveConfig(path string, cfg *Config) error {
	data, err := json.MarshalIndent(cfg, "", " ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}
