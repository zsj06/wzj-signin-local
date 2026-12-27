package main

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"wzj_signin/db"
	"wzj_signin/model"
	"wzj_signin/service"
)

func seedMonitors(t *testing.T, ids ...string) {
	t.Helper()
	t.Setenv("STORE_PATH", filepath.Join(t.TempDir(), "store.json"))
	if err := db.InitStore(); err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		if err := db.RegisterMonitor(id, "test@example.com", ""); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPollMonitorsConcurrent(t *testing.T) {
	seedMonitors(t, "user-a", "user-b", "user-c")
	const users = 3
	started := make(chan struct{}, users)
	release := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		pollMonitors(db.Monitors(), users, func(string) ([]model.SignData, error) {
			started <- struct{}{}
			<-release
			return nil, nil
		})
	}()
	defer func() { close(release); <-done }()
	for i := 0; i < users; i++ {
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			t.Fatalf("only %d user fetches started", i)
		}
	}
}

func TestPollMonitorsRespectsAccountChanges(t *testing.T) {
	seedMonitors(t, "a", "b", "c", "d", "e")
	if err := db.SetMonitorPaused("d", true); err != nil {
		t.Fatal(err)
	}
	pollMonitors(db.Monitors(), 1, func(id string) ([]model.SignData, error) {
		switch id {
		case "a":
			if err := db.SetMonitorPaused("b", true); err != nil {
				t.Error(err)
			}
			if err := db.RegisterMonitor("a", "new@example.com", ""); err != nil {
				t.Error(err)
			}
			return nil, service.ErrInvalidOpenID
		case "c":
			return nil, service.ErrInvalidOpenID
		case "e":
			return nil, errors.New("temporary outage")
		default:
			t.Errorf("polled paused monitor %q", id)
			return nil, nil
		}
	})
	got := db.Monitors()
	if len(got) != 4 || got[0].OpenID != "a" || !got[1].Paused || got[2].OpenID != "d" || got[3].OpenID != "e" {
		t.Fatalf("unexpected monitors: %+v", got)
	}
}
