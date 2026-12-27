package db

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAlertLifecycle(t *testing.T) {
	t.Setenv("STORE_PATH", filepath.Join(t.TempDir(), "store.json"))
	requireOK(t, InitStore())
	const id = "1234567890abcdef1234567890abcdef"
	const email = "sample@example.com"
	requireOK(t, RegisterMonitor(id, email, ""))
	m := Monitors()[0]
	masked, recipient, err := m.Invalidate()
	requireOK(t, err)
	if masked != "12345…cdef" || recipient != email || len(Monitors()) != 0 {
		t.Fatal("missing transition")
	}
	_, recipient, err = m.Invalidate()
	requireOK(t, err)
	if recipient != "" {
		t.Fatal("duplicate notification")
	}
	got := MonitorAlerts()
	if len(got) != 1 || got[0].Reason != "invalid" || got[0].Account != masked {
		t.Fatalf("wrong alert: %+v", got)
	}
	requireOK(t, InitStore())
	if reloaded := MonitorAlerts(); len(reloaded) != 1 || reloaded[0] != got[0] {
		t.Fatal("alert lost on restart")
	}
	requireOK(t, RegisterMonitor(id, email, ""))
	if len(MonitorAlerts()) != 0 {
		t.Fatal("stale alert after new registration")
	}
	_, _, err = Monitors()[0].Invalidate()
	requireOK(t, err)
	requireOK(t, DismissMonitorAlert(got[0].ID))
	newAlerts := MonitorAlerts()
	if len(newAlerts) != 1 {
		t.Fatal("dismissed a newer alert")
	}
	requireOK(t, DismissMonitorAlert(newAlerts[0].ID))
	requireOK(t, InitStore())
	if len(MonitorAlerts()) != 0 {
		t.Fatal("dismissed alert returned")
	}
}

func TestLocalExpiryAlert(t *testing.T) {
	t.Setenv("STORE_PATH", filepath.Join(t.TempDir(), "store.json"))
	requireOK(t, InitStore())
	for _, id := range []string{"recent", "old", "deleted"} {
		requireOK(t, RegisterMonitor(id, "test@example.com", ""))
	}
	requireOK(t, RemoveMonitor("deleted"))
	at := time.Now().Add(-time.Minute)
	data.Keys[userPrefix+"recent"].ExpireAt = at.UnixNano()
	data.Keys[userPrefix+"old"].ExpireAt = at.Add(-alertLifetime).UnixNano()
	requireOK(t, persistLocked())
	if len(Monitors()) != 0 {
		t.Fatal("expired monitors listed")
	}
	alerts := MonitorAlerts()
	if len(alerts) != 1 || alerts[0].Reason != "expired" || alerts[0].At != at.UnixMilli() {
		t.Fatal(alerts)
	}
	requireOK(t, InitStore())
	if got := MonitorAlerts(); len(got) != 1 || got[0] != alerts[0] {
		t.Fatal("expiry during shutdown not handled")
	}
	data.Keys[alertKey("recent")].ExpireAt = time.Now().Add(-time.Minute).UnixNano()
	if len(MonitorAlerts()) != 0 {
		t.Fatal("expired alert still visible")
	}
}

func TestStaleOrFailedInvalidation(t *testing.T) {
	t.Setenv("STORE_PATH", filepath.Join(t.TempDir(), "store.json"))
	requireOK(t, InitStore())
	requireOK(t, RegisterMonitor("one", "test@example.com", ""))
	old := Monitors()[0]
	requireOK(t, SetMonitorPaused("one", true))
	_, to, err := old.Invalidate()
	requireOK(t, err)
	if len(MonitorAlerts()) != 0 || to != "" {
		t.Fatal("alert on paused monitor")
	}
	requireOK(t, SetMonitorPaused("one", false))
	requireOK(t, os.Mkdir(storePath+".tmp", 0700))
	current := Monitors()[0]
	_, to, err = current.Invalidate()
	if err == nil || to != "" || !current.Active() || len(MonitorAlerts()) != 0 {
		t.Fatal("failed change was not rolled back")
	}
}
