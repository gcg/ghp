package model

import (
	"testing"
	"time"
)

func TestMergeNotificationsSnapshot(t *testing.T) {
	t1 := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 12, 13, 11, 0, 0, 0, time.UTC)

	prev := NotificationsSnapshot{
		Notifications: []Notification{{ID: "1", Title: "Old"}},
		LastRefreshed: t1,
	}

	t.Run("success replaces notifications and updates timestamp", func(t *testing.T) {
		next := NotificationsSnapshot{
			Notifications: []Notification{{ID: "2", Title: "New"}},
			LastRefreshed: t2,
		}
		got := MergeNotificationsSnapshot(prev, next)
		if len(got.Notifications) != 1 || got.Notifications[0].ID != "2" {
			t.Fatalf("expected new notifications, got %+v", got.Notifications)
		}
		if !got.LastRefreshed.Equal(t2) {
			t.Errorf("expected LastRefreshed=%v, got %v", t2, got.LastRefreshed)
		}
		if got.Err != "" {
			t.Errorf("expected empty Err, got %q", got.Err)
		}
	})

	t.Run("error preserves previous notifications and timestamp", func(t *testing.T) {
		next := NotificationsSnapshot{
			LastRefreshed: t2,
			Err:           "network error",
		}
		got := MergeNotificationsSnapshot(prev, next)
		if len(got.Notifications) != 1 || got.Notifications[0].ID != "1" {
			t.Fatalf("expected previous notifications preserved, got %+v", got.Notifications)
		}
		if !got.LastRefreshed.Equal(t1) {
			t.Errorf("expected previous LastRefreshed=%v preserved, got %v", t1, got.LastRefreshed)
		}
		if got.Err != "network error" {
			t.Errorf("expected Err=%q, got %q", "network error", got.Err)
		}
	})
}
