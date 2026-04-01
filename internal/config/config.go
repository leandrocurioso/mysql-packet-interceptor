package config

import (
	"os"
	"gopkg.in/yaml.v3"
)

type ProxyConfig struct {
	ListenAddr  string `yaml:"listen_addr"`
	BackendAddr string `yaml:"backend_addr"`
	Enabled     bool   `yaml:"enabled"`
}

type Config struct {
	MySQL    ProxyConfig `yaml:"mysql"`
	Postgres ProxyConfig `yaml:"postgres"`
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cfg Config
	err = yaml.Unmarshal(data, &cfg)
	return &cfg, err
}
