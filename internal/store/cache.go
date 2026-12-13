package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/gcg/ghp/internal/model"
)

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
	data, err := json.Marshal(snap)
	if err != nil {
		return err
	}
	return atomicWriteFile(s.cacheDir, "cache.*.json", s.cachePath(repoKey), data)
}

func (s *Store) notificationsCachePath() string {
	return filepath.Join(s.cacheDir, "notifications.json")
}

// LoadNotificationsCache loads the shared notifications snapshot from disk.
func (s *Store) LoadNotificationsCache() (model.NotificationsSnapshot, bool, error) {
	data, err := os.ReadFile(s.notificationsCachePath())
	if err != nil {
		if os.IsNotExist(err) {
			return model.NotificationsSnapshot{}, false, nil
		}
		return model.NotificationsSnapshot{}, false, err
	}

	var snap model.NotificationsSnapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return model.NotificationsSnapshot{}, false, nil
	}
	return snap, true, nil
}

// SaveNotificationsCache atomically persists the shared notifications snapshot to disk.
func (s *Store) SaveNotificationsCache(snap model.NotificationsSnapshot) error {
	data, err := json.Marshal(snap)
	if err != nil {
		return err
	}
	return atomicWriteFile(s.cacheDir, "notifications.*.json", s.notificationsCachePath(), data)
}
