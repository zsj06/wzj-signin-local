package db

import (
	"reflect"
	"time"
)

const qrPrefix = "wzj:qr:pending:"

func qrSnapshot(keys []string) *entry {
	if len(keys) == 0 {
		return nil
	}
	return &entry{Kind: kindList, List: append([]string(nil), keys...), ExpireAt: expireAt(10 * time.Minute)}
}

// Only successful queries replace the snapshot. Avoid writing the whole store
// on every tick when the list hasn't changed.
func (m Monitor) SetActiveQRs(keys []string) error {
	mu.Lock()
	defer mu.Unlock()
	if !m.activeLocked() {
		return ErrNotFound
	}
	key := qrPrefix + m.OpenID
	now := time.Now()
	e, ok := getLocked(key, now.UnixNano())
	if !ok && len(keys) == 0 {
		return nil
	}
	if ok && e.Kind == kindList && reflect.DeepEqual(keys, e.List) && e.ExpireAt > now.Add(time.Minute).UnixNano() {
		return nil
	}
	return commitLocked(map[string]*entry{key: qrSnapshot(keys)})
}

// A background tab or a lost HTTP response must not consume another tab's reminder.
func ActiveQRs(id string) []string {
	mu.Lock()
	defer mu.Unlock()
	now := time.Now().UnixNano()
	user, ok := getLocked(userPrefix+id, now)
	if !ok || user.Paused {
		return nil
	}
	e, ok := getLocked(qrPrefix+id, now)
	if !ok {
		return nil
	}
	if e.Kind == kindString { // Legacy store held one pending QR.
		return []string{e.Value}
	}
	return append([]string(nil), e.List...)
}
