package db

import (
	"crypto/sha256"
	"fmt"
	"sort"
	"strings"
	"time"
)

const (
	alertPrefix   = "wzj:monitor-alert:"
	alertLifetime = 24 * time.Hour
)

// Alerts live outside the active account list. Reading them never consumes
// them, so one tab cannot hide a login failure from another.
type MonitorAlert struct {
	ID      string `json:"id"`
	Account string `json:"account"`
	Reason  string `json:"reason"`
	At      int64  `json:"at"`
}

func alertKey(id string) string {
	return fmt.Sprintf("%s%x", alertPrefix, sha256.Sum256([]byte(id)))
}

func newAlert(id, reason string, at time.Time) *entry {
	runes := []rune(id)
	label := "•••"
	if len(runes) > 10 {
		label = string(runes[:5]) + "…" + string(runes[len(runes)-4:])
	} else if len(runes) > 2 {
		label += string(runes[len(runes)-2:])
	}
	return &entry{Kind: reason, Value: label, ExpireAt: at.Add(alertLifetime).UnixNano()}
}

// Use the original expiry time, even when the process was offline. If the
// next store write has not happened yet, a restart recreates the same alert.
func discardExpiredLocked(key string, e *entry, now int64) {
	delete(data.Keys, key)
	id, ok := strings.CutPrefix(key, userPrefix)
	if !ok || id == "" || e.Kind != kindString || now-e.ExpireAt >= int64(alertLifetime) {
		return
	}
	data.Keys[alertKey(id)] = newAlert(id, "expired", time.Unix(0, e.ExpireAt))
}

func alertID(key string, e *entry) string {
	// A delayed dismissal must never erase a later alert for the same account.
	return fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%s:%d", key, e.ExpireAt))))
}

func MonitorAlerts() []MonitorAlert {
	mu.Lock()
	defer mu.Unlock()
	now := time.Now().UnixNano()
	for key, e := range data.Keys {
		if expired(e, now) {
			discardExpiredLocked(key, e, now)
		}
	}
	out := make([]MonitorAlert, 0)
	for key, e := range data.Keys {
		if !strings.HasPrefix(key, alertPrefix) || e == nil {
			continue
		}
		out = append(out, MonitorAlert{ID: alertID(key, e), Account: e.Value, Reason: e.Kind, At: time.Unix(0, e.ExpireAt).Add(-alertLifetime).UnixMilli()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].At > out[j].At })
	return out
}

func DismissMonitorAlert(id string) error {
	mu.Lock()
	defer mu.Unlock()
	for key, e := range data.Keys {
		if strings.HasPrefix(key, alertPrefix) && e != nil && alertID(key, e) == id {
			return commitLocked(map[string]*entry{key: nil})
		}
	}
	return nil
}

// Invalidate atomically stops only the registration which failed and records
// one alert. Return the recipient only for the winning transition.
func (m Monitor) Invalidate() (account, recipient string, err error) {
	mu.Lock()
	defer mu.Unlock()
	if !m.activeLocked() {
		return "", "", nil
	}
	a := newAlert(m.OpenID, "invalid", time.Now())
	if err := commitLocked(map[string]*entry{
		userPrefix + m.OpenID: nil,
		alertKey(m.OpenID):    a,
	}); err != nil {
		return "", "", err
	}
	return a.Value, m.registration.Value, nil
}
