package db

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// ErrNotFound 表示 key 不存在或已过期。
var ErrNotFound = errors.New("store: key not found")

const (
	kindString       = "string"
	kindList         = "list"
	defaultStorePath = "data/store.json"
)

// entry 是单个 key 的存储结构。ExpireAt 为 0 表示永不过期。
type entry struct {
	Paused   bool          `json:"paused,omitempty"`
	stopped  chan struct{} // Only used for canceling delayed tasks, never persisted.
	Kind     string        `json:"kind"`
	Value    string        `json:"value,omitempty"`
	List     []string      `json:"list,omitempty"`
	ExpireAt int64         `json:"expireAt,omitempty"` // UnixNano
}

type storeFile struct {
	Keys map[string]*entry `json:"keys"`
}

var (
	mu        sync.Mutex
	data      = storeFile{Keys: map[string]*entry{}}
	storePath = defaultStorePath
)

// InitStore 从本地 JSON 文件加载数据，并清理过期 key 与上次残留的 in-flight 锁。
func InitStore() error {
	mu.Lock()
	defer mu.Unlock()
	storePath = defaultStorePath
	data = storeFile{Keys: make(map[string]*entry)}
	if p := strings.TrimSpace(os.Getenv("STORE_PATH")); p != "" {
		storePath = p
	}
	if err := os.MkdirAll(filepath.Dir(storePath), 0o755); err != nil {
		return fmt.Errorf("create store dir: %w", err)
	}

	if raw, err := os.ReadFile(storePath); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("read store %s: %w", storePath, err)
		}
	} else if len(raw) > 0 {
		var f storeFile
		if err := json.Unmarshal(raw, &f); err != nil {
			return fmt.Errorf("parse store %s: %w", storePath, err)
		}
		if f.Keys != nil {
			data = f
		}
	}

	now := time.Now().UnixNano()
	changed := false
	for k, e := range data.Keys {
		if e == nil || strings.HasPrefix(k, "wzj:inflight:") {
			delete(data.Keys, k)
			changed = true
		} else if expired(e, now) {
			discardExpiredLocked(k, e, now)
			changed = true
		}
	}
	if changed {
		if err := persistLocked(); err != nil {
			log.Printf("store cleanup persist failed: %v", err)
		}
	}
	log.Printf("file store loaded: %s (%d keys)", storePath, len(data.Keys))
	return nil
}

func expired(e *entry, now int64) bool {
	return e != nil && e.ExpireAt > 0 && e.ExpireAt <= now
}

func expireAt(d time.Duration) int64 {
	if d <= 0 {
		return 0
	}
	return time.Now().Add(d).UnixNano()
}

// getLocked 读取未过期的 key；过期时顺手从内存中删除。调用方需持有 mu。
func getLocked(key string, now int64) (*entry, bool) {
	e, ok := data.Keys[key]
	if !ok {
		return nil, false
	}
	// 兼容手工编辑或异常写入产生的 null 节点，避免后续解引用 panic。
	if e == nil {
		delete(data.Keys, key)
		return nil, false
	}
	if expired(e, now) {
		discardExpiredLocked(key, e, now)
		return nil, false
	}
	return e, true
}

func persistLocked() error {
	b, err := json.MarshalIndent(storeFile{Keys: data.Keys}, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal store: %w", err)
	}
	b = append(b, '\n')

	tmp := storePath + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return fmt.Errorf("write temp store: %w", err)
	}
	if err := os.Rename(tmp, storePath); err != nil {
		return fmt.Errorf("replace store: %w", err)
	}
	return nil
}

// Set 写入字符串值。expiration <= 0 表示永不过期。
func Set(key string, value interface{}, expiration time.Duration) error {
	mu.Lock()
	defer mu.Unlock()

	data.Keys[key] = &entry{
		Kind:     kindString,
		Value:    fmt.Sprint(value),
		ExpireAt: expireAt(expiration),
	}
	return persistLocked()
}

// Get 读取字符串值，不存在或已过期时返回 ErrNotFound。
func Get(key string) (string, error) {
	mu.Lock()
	defer mu.Unlock()

	e, ok := getLocked(key, time.Now().UnixNano())
	if !ok || e.Kind != kindString {
		return "", ErrNotFound
	}
	return e.Value, nil
}

// SetNX 仅在 key 不存在时写入，返回是否写入成功。
func SetNX(key string, value interface{}, expiration time.Duration) (bool, error) {
	mu.Lock()
	defer mu.Unlock()

	now := time.Now().UnixNano()
	if _, ok := getLocked(key, now); ok {
		return false, nil
	}
	data.Keys[key] = &entry{
		Kind:     kindString,
		Value:    fmt.Sprint(value),
		ExpireAt: expireAt(expiration),
	}
	if err := persistLocked(); err != nil {
		return false, err
	}
	return true, nil
}

// Expire 设置 key 的过期时间。expiration <= 0 等价于立即删除。
func Expire(key string, expiration time.Duration) (bool, error) {
	mu.Lock()
	defer mu.Unlock()

	if expiration <= 0 {
		if _, ok := getLocked(key, time.Now().UnixNano()); !ok {
			return false, nil
		}
		delete(data.Keys, key)
		return true, persistLocked()
	}

	e, ok := getLocked(key, time.Now().UnixNano())
	if !ok {
		return false, nil
	}
	e.ExpireAt = expireAt(expiration)
	if err := persistLocked(); err != nil {
		return false, err
	}
	return true, nil
}

// Del 删除 key，无论是否存在都不返回错误。
func Del(key string) error {
	mu.Lock()
	defer mu.Unlock()

	if _, ok := data.Keys[key]; !ok {
		return nil
	}
	delete(data.Keys, key)
	return persistLocked()
}

// GetAllMatchedKeys 返回匹配 glob 模式（如 "wzj:user:*"）且未过期的 key。
func GetAllMatchedKeys(pattern string) []string {
	mu.Lock()
	defer mu.Unlock()

	now := time.Now().UnixNano()
	keys := make([]string, 0)
	for k, e := range data.Keys {
		if expired(e, now) {
			discardExpiredLocked(k, e, now)
			continue
		}
		if ok, err := path.Match(pattern, k); err == nil && ok {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	return keys
}

// LPush 从左侧插入一个或多个值（与 Redis 语义一致，后插入的在更左侧）。
func LPush(key string, values ...interface{}) (int64, error) {
	mu.Lock()
	defer mu.Unlock()

	e, ok := getLocked(key, time.Now().UnixNano())
	if !ok || e.Kind != kindList {
		e = &entry{Kind: kindList}
		data.Keys[key] = e
	}
	for _, v := range values {
		e.List = append([]string{fmt.Sprint(v)}, e.List...)
	}
	if err := persistLocked(); err != nil {
		return 0, err
	}
	return int64(len(e.List)), nil
}

// RPop 从右侧弹出一个值；列表为空时删除 key。
func RPop(key string) (string, error) {
	mu.Lock()
	defer mu.Unlock()

	e, ok := getLocked(key, time.Now().UnixNano())
	if !ok || e.Kind != kindList || len(e.List) == 0 {
		return "", ErrNotFound
	}

	last := len(e.List) - 1
	value := e.List[last]
	e.List = e.List[:last]
	if len(e.List) == 0 {
		delete(data.Keys, key)
	}
	if err := persistLocked(); err != nil {
		return "", err
	}
	return value, nil
}

// LTrim 只保留 [start, stop] 区间（支持负数下标）。
func LTrim(key string, start, stop int64) error {
	mu.Lock()
	defer mu.Unlock()

	e, ok := getLocked(key, time.Now().UnixNano())
	if !ok || e.Kind != kindList {
		return nil
	}

	s, t, valid := rangeBounds(start, stop, int64(len(e.List)))
	if !valid {
		delete(data.Keys, key)
		return persistLocked()
	}

	trimmed := make([]string, t-s+1)
	copy(trimmed, e.List[s:t+1])
	e.List = trimmed
	return persistLocked()
}

// LRange 返回 [start, stop] 区间（支持负数下标），key 不存在时返回空切片。
func LRange(key string, start, stop int64) ([]string, error) {
	mu.Lock()
	defer mu.Unlock()

	e, ok := getLocked(key, time.Now().UnixNano())
	if !ok || e.Kind != kindList {
		return []string{}, nil
	}

	s, t, valid := rangeBounds(start, stop, int64(len(e.List)))
	if !valid {
		return []string{}, nil
	}

	out := make([]string, t-s+1)
	copy(out, e.List[s:t+1])
	return out, nil
}

// rangeBounds 按 Redis 规则把可能为负数的下标换算成合法区间。
func rangeBounds(start, stop, n int64) (int64, int64, bool) {
	if n == 0 {
		return 0, 0, false
	}
	if start < 0 {
		start += n
	}
	if stop < 0 {
		stop += n
	}
	if start < 0 {
		start = 0
	}
	if stop >= n {
		stop = n - 1
	}
	if stop < 0 || start > stop || start >= n {
		return 0, 0, false
	}
	return start, stop, true
}
