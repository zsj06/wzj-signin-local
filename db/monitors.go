package db

import (
	"sort"
	"strings"
	"time"
)

const userPrefix = "wzj:user:"

// Monitor is a snapshot. Its entry identity prevents tasks from an earlier
// registration from acting on a newly registered or resumed account.
type Monitor struct {
	OpenID           string `json:"openId"`
	Paused           bool   `json:"paused"`
	RemainingSeconds int64  `json:"remainingSeconds"`
	registration     *entry
}

func Monitors() []Monitor {
	mu.Lock()
	defer mu.Unlock()
	now := time.Now().UnixNano()
	list := make([]Monitor, 0)
	for key := range data.Keys {
		id, match := strings.CutPrefix(key, userPrefix)
		if !match || strings.TrimSpace(id) == "" {
			continue
		}
		e, ok := getLocked(key, now)
		if !ok || e.Kind != kindString {
			continue
		}
		seconds := int64(-1)
		if e.ExpireAt > 0 {
			seconds = 1 + (e.ExpireAt-now-1)/int64(time.Second)
		}
		list = append(list, Monitor{OpenID: id, Paused: e.Paused, RemainingSeconds: seconds, registration: e})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].OpenID < list[j].OpenID })
	return list
}

// commitLocked changes a few keys in one store write. Roll back the in-memory
// view on failure, so that the UI and the poller always see the same state.
func commitLocked(changes map[string]*entry) error {
	previous := make(map[string]*entry, len(changes))
	for k, e := range changes {
		previous[k] = data.Keys[k]
		if e == nil {
			delete(data.Keys, k)
		} else {
			data.Keys[k] = e
		}
	}
	if err := persistLocked(); err != nil {
		for k, e := range previous {
			if e == nil {
				delete(data.Keys, k)
			} else {
				data.Keys[k] = e
			}
		}
		return err
	}
	for _, e := range previous {
		if e != nil && e.stopped != nil {
			close(e.stopped)
		}
	}
	return nil
}

func RegisterMonitor(id, email, location string) error {
	mu.Lock()
	defer mu.Unlock()
	changes := map[string]*entry{
		userPrefix + id: {Kind: kindString, Value: email, ExpireAt: expireAt(4 * time.Hour)},
	}
	if location != "" {
		changes["wzj:gps:"+id] = &entry{Kind: kindString, Value: location}
	}
	return commitLocked(changes)
}

func SetMonitorPaused(id string, paused bool) error {
	mu.Lock()
	defer mu.Unlock()
	key := userPrefix + id
	e, ok := getLocked(key, time.Now().UnixNano())
	if !ok {
		return ErrNotFound
	}
	if e.Paused == paused {
		return nil
	}
	next := *e
	next.Paused = paused
	next.stopped = nil
	return commitLocked(map[string]*entry{key: &next})
}

func RemoveMonitor(id string) error {
	mu.Lock()
	defer mu.Unlock()
	if _, ok := getLocked(userPrefix+id, time.Now().UnixNano()); !ok {
		return ErrNotFound
	}
	return commitLocked(map[string]*entry{
		userPrefix + id:        nil,
		"wzj:gps:" + id:        nil,
		"wzj:qr:pending:" + id: nil,
		"wzj:evt:" + id:        nil,
	})
}

func (m Monitor) activeLocked() bool {
	e, ok := getLocked(userPrefix+m.OpenID, time.Now().UnixNano())
	return ok && !e.Paused && e == m.registration
}

func (m Monitor) Active() bool {
	mu.Lock()
	defer mu.Unlock()
	return m.activeLocked()
}

// Wait returns early on pause or removal, releasing the in-flight lock.
func (m Monitor) Wait(delay time.Duration) bool {
	mu.Lock()
	if !m.activeLocked() {
		mu.Unlock()
		return false
	}
	e := m.registration
	if e.stopped == nil {
		e.stopped = make(chan struct{})
	}
	done := e.stopped
	mu.Unlock()
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return m.Active()
	case <-done:
		return false
	}
}

// Invalidate is only used when a poll reports an expired login.
func (m Monitor) Invalidate() error {
	mu.Lock()
	defer mu.Unlock()
	if !m.activeLocked() {
		return nil
	}
	return commitLocked(map[string]*entry{userPrefix + m.OpenID: nil})
}

func (m Monitor) SetPendingQR(value string) error {
	mu.Lock()
	defer mu.Unlock()
	if !m.activeLocked() {
		return ErrNotFound
	}
	return commitLocked(map[string]*entry{
		"wzj:qr:pending:" + m.OpenID: {Kind: kindString, Value: value, ExpireAt: expireAt(10 * time.Minute)},
	})
}

func (m Monitor) AddEvent(value string) error {
	mu.Lock()
	defer mu.Unlock()
	if !m.activeLocked() {
		return ErrNotFound
	}
	key := "wzj:evt:" + m.OpenID
	list := []string{value}
	if e, ok := getLocked(key, time.Now().UnixNano()); ok {
		list = append(list, e.List...)
		if len(list) > 50 {
			list = list[:50]
		}
	}
	return commitLocked(map[string]*entry{key: {Kind: kindList, List: list, ExpireAt: expireAt(24 * time.Hour)}})
}
