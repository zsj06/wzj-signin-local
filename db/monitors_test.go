package db

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func requireOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestMonitorLifecycle(t *testing.T) {
	t.Setenv("STORE_PATH", filepath.Join(t.TempDir(), "store.json"))
	requireOK(t, InitStore())
	requireOK(t, RegisterMonitor("one", "test@example.com", "1,2"))
	requireOK(t, RegisterMonitor("two", "test2@example.com", "3,4"))
	list := Monitors()
	if len(list) != 2 || list[0].RemainingSeconds < 14395 || list[0].RemainingSeconds > 14400 {
		t.Fatal(list)
	}
	old := list[0]
	expiry := old.registration.ExpireAt
	requireOK(t, old.SetPendingQR("qr"))
	requireOK(t, old.AddEvent("event"))
	done := make(chan bool, 1)
	go func() { done <- old.Wait(time.Hour) }()
	requireOK(t, SetMonitorPaused("one", true))
	select {
	case active := <-done:
		if active {
			t.Error("paused task was allowed to proceed")
		}
	case <-time.After(time.Second):
		t.Fatal("delayed task not cancelled")
	}
	if !list[1].Active() {
		t.Error("paused another account")
	}
	requireOK(t, InitStore())
	if !Monitors()[0].Paused {
		t.Fatal("pause lost on restart")
	}
	requireOK(t, SetMonitorPaused("one", false))
	current := Monitors()[0]
	if old.Active() || !current.Active() || current.registration.ExpireAt != expiry {
		t.Fatal("invalid resume")
	}
	requireOK(t, RemoveMonitor("one"))
	if !errors.Is(current.AddEvent("late"), ErrNotFound) || !errors.Is(current.SetPendingQR("late"), ErrNotFound) {
		t.Fatal("accepted stale event")
	}
	requireOK(t, InitStore())
	for _, prefix := range []string{userPrefix, "wzj:gps:", "wzj:qr:pending:", "wzj:evt:"} {
		if _, ok := data.Keys[prefix+"one"]; ok {
			t.Errorf("left %s data after removal", prefix)
		}
	}
	if got := Monitors(); len(got) != 1 || got[0].OpenID != "two" {
		t.Fatal(got)
	}
}

func TestMonitorLegacyAndExpiredEntries(t *testing.T) {
	t.Setenv("STORE_PATH", filepath.Join(t.TempDir(), "store.json"))
	requireOK(t, InitStore())
	for _, id := range []string{"", "   ", "a", "b"} {
		requireOK(t, Set(userPrefix+id, "x", 0))
	}
	requireOK(t, Set("wzj:gps:else", "x", 0))
	data.Keys[userPrefix+"b"].ExpireAt = time.Now().Add(-time.Second).UnixNano()
	got := Monitors()
	if len(got) != 1 || got[0].OpenID != "a" || got[0].Paused || got[0].RemainingSeconds != -1 {
		t.Fatal(got)
	}
	if !errors.Is(SetMonitorPaused("b", false), ErrNotFound) {
		t.Fatal("revived expired monitor")
	}
}

func TestMonitorWriteFailureRollsBack(t *testing.T) {
	t.Setenv("STORE_PATH", filepath.Join(t.TempDir(), "store.json"))
	requireOK(t, InitStore())
	requireOK(t, RegisterMonitor("a", "test@example.com", "1,2"))
	m := Monitors()[0]
	requireOK(t, os.Mkdir(storePath+".tmp", 0700))
	if SetMonitorPaused("a", true) == nil || RemoveMonitor("a") == nil || RegisterMonitor("a", "other@example.com", "4,5") == nil {
		t.Fatal("expected write errors")
	}
	if !m.Active() {
		t.Fatal("write failure changed monitor")
	}
	if loc, _ := Get("wzj:gps:a"); loc != "1,2" {
		t.Fatal("write failure changed GPS")
	}
}
