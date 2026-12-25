package store

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

var RefreshOptions = []string{"1m", "2m", "5m", "10m", "15m", "30m", "off"}

// MaxItemsCap is both the default and the upper bound for Config.MaxItems.
const MaxItemsCap = 50

var MaxItemsOptions = []int{5, 10, 20, 30, MaxItemsCap}

type RepoConfig struct {
	IssuesRepo string `yaml:"issues_repo,omitempty"`
}

type Config struct {
	RefreshInterval string                `yaml:"refresh_interval,omitempty"`
	MaxItems        int                   `yaml:"max_items,omitempty"`
	Repos           map[string]RepoConfig `yaml:"repos,omitempty"`
}

type Store struct {
	configDir string
	cacheDir  string
}

func New(configDir, cacheDir string) *Store {
	return &Store{
		configDir: configDir,
		cacheDir:  cacheDir,
	}
}

func Default() (*Store, error) {
	cfgDir, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	cfgDir = filepath.Join(cfgDir, "ghp")

	cacheDir, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	cacheDir = filepath.Join(cacheDir, "ghp")

	return New(cfgDir, cacheDir), nil
}

func DefaultConfig() Config {
	return Config{
		RefreshInterval: "5m",
		MaxItems:        MaxItemsCap,
		Repos:           make(map[string]RepoConfig),
	}
}

// ItemLimit is the maximum number of items to fetch per dashboard section.
func (c Config) ItemLimit() int {
	if c.MaxItems <= 0 || c.MaxItems > MaxItemsCap {
		return MaxItemsCap
	}
	return c.MaxItems
}

func (c Config) RefreshDuration() time.Duration {
	interval := strings.TrimSpace(c.RefreshInterval)
	if interval == "" {
		return 5 * time.Minute
	}
	if interval == "off" || interval == "0" {
		return 0
	}
	d, err := time.ParseDuration(interval)
	if err != nil {
		return 5 * time.Minute
	}
	if d <= 0 {
		return 5 * time.Minute
	}
	return d
}

func (s *Store) configPath() string {
	return filepath.Join(s.configDir, "config.yaml")
}

func atomicWriteFile(dir, pattern, targetPath string, data []byte) error {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	tmpFile, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return err
	}
	tmpName := tmpFile.Name()

	closed := false
	defer func() {
		if !closed {
			tmpFile.Close()
		}
		if _, err := os.Stat(tmpName); err == nil {
			os.Remove(tmpName)
		}
	}()

	if _, err := tmpFile.Write(data); err != nil {
		tmpFile.Close()
		closed = true
		return err
	}
	if err := tmpFile.Sync(); err != nil {
		tmpFile.Close()
		closed = true
		return err
	}
	if err := tmpFile.Close(); err != nil {
		closed = true
		return err
	}
	closed = true

	return os.Rename(tmpName, targetPath)
}

func (s *Store) LoadConfig() (Config, error) {
	path := s.configPath()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return DefaultConfig(), nil
		}
		return DefaultConfig(), err
	}

	cfg := DefaultConfig()
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		// Corrupt YAML config falls back cleanly to default config
		return DefaultConfig(), nil
	}
	if cfg.RefreshInterval == "" {
		cfg.RefreshInterval = "5m"
	}
	if cfg.Repos == nil {
		cfg.Repos = make(map[string]RepoConfig)
	}
	return cfg, nil
}

func (s *Store) SaveConfig(cfg Config) error {
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}
	return atomicWriteFile(s.configDir, "config.*.yaml", s.configPath(), data)
}

func (s *Store) ResolveIssuesRepo(repoKey string) string {
	repoKey = strings.TrimSpace(repoKey)
	if repoKey == "" {
		return ""
	}
	cfg, err := s.LoadConfig()
	if err != nil {
		return ""
	}
	if rc, ok := cfg.Repos[repoKey]; ok {
		return strings.TrimSpace(rc.IssuesRepo)
	}
	return ""
}

func (s *Store) SetIssuesRepo(repoKey, issuesRepo string) error {
	repoKey = strings.TrimSpace(repoKey)
	if repoKey == "" {
		return fmt.Errorf("repoKey cannot be empty")
	}
	issuesRepo = strings.TrimSpace(issuesRepo)

	cfg, err := s.LoadConfig()
	if err != nil {
		return err
	}
	if cfg.Repos == nil {
		cfg.Repos = make(map[string]RepoConfig)
	}

	if issuesRepo == "" {
		delete(cfg.Repos, repoKey)
	} else {
		rc := cfg.Repos[repoKey]
		rc.IssuesRepo = issuesRepo
		cfg.Repos[repoKey] = rc
	}

	return s.SaveConfig(cfg)
}
