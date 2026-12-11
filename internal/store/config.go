package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gcg/ghp/internal/model"
	"gopkg.in/yaml.v3"
)

var RefreshOptions = []string{"1m", "2m", "5m", "10m", "15m", "30m", "off"}

type RepoConfig struct {
	IssuesRepo string `yaml:"issues_repo,omitempty"`
}

type Config struct {
	RefreshInterval string                `yaml:"refresh_interval,omitempty"`
	Repos           map[string]RepoConfig `yaml:"repos,omitempty"`
}

type Store struct {
	configDir  string
	cacheDir   string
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
		cfgDir = ".config"
	}
	cfgDir = filepath.Join(cfgDir, "ghp")

	cacheDir, err := os.UserCacheDir()
	if err != nil {
		cacheDir = ".cache"
	}
	cacheDir = filepath.Join(cacheDir, "ghp")

	return New(cfgDir, cacheDir), nil
}

func DefaultConfig() Config {
	return Config{
		RefreshInterval: "5m",
		Repos:           make(map[string]RepoConfig),
	}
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
	return d
}

func (s *Store) configPath() string {
	return filepath.Join(s.configDir, "config.yaml")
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
	if err := os.MkdirAll(s.configDir, 0755); err != nil {
		return err
	}

	data, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}

	tmpFile, err := os.CreateTemp(s.configDir, "config.*.yaml")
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

	return os.Rename(tmpName, s.configPath())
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
		return nil
	}
	issuesRepo = strings.TrimSpace(issuesRepo)

	cfg, err := s.LoadConfig()
	if err != nil {
		cfg = DefaultConfig()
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

func (s *Store) cachePath(repoKey string) string {
	repoKey = strings.TrimSpace(repoKey)
	if repoKey == "" {
		repoKey = "default"
	}
	hash := sha256.Sum256([]byte(repoKey))
	filename := hex.EncodeToString(hash[:8]) + ".json"
	return filepath.Join(s.cacheDir, filename)
}

func (s *Store) LoadCache(repoKey string) (model.Snapshot, bool, error) {
	path := s.cachePath(repoKey)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return model.Snapshot{}, false, nil
		}
		return model.Snapshot{}, false, err
	}

	var snap model.Snapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		// Corrupt cache falls back cleanly
		return model.Snapshot{}, false, nil
	}
	return snap, true, nil
}

func (s *Store) SaveCache(repoKey string, snap model.Snapshot) error {
	if err := os.MkdirAll(s.cacheDir, 0755); err != nil {
		return err
	}

	data, err := json.Marshal(snap)
	if err != nil {
		return err
	}

	tmpFile, err := os.CreateTemp(s.cacheDir, "cache.*.json")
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

	return os.Rename(tmpName, s.cachePath(repoKey))
}
