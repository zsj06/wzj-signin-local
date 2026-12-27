package db

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestStoreSemantics(t *testing.T) {
	t.Setenv("STORE_PATH", filepath.Join(t.TempDir(), "store.json"))
	if err := InitStore(); err != nil {
		t.Fatal(err)
	}

	if _, err := Get("missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing key: got %v", err)
	}

	// 模拟手工编辑产生的 null 节点，确认读取时不会 panic
	data.Keys["broken"] = nil
	if _, err := Get("broken"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("nil entry: got %v", err)
	}

	if err := Set("a", "1", 0); err != nil {
		t.Fatal(err)
	}
	if v, err := Get("a"); err != nil || v != "1" {
		t.Fatalf("get a: %q %v", v, err)
	}

	if ok, err := SetNX("a", "2", 0); err != nil || ok {
		t.Fatalf("setnx existing: ok=%v err=%v", ok, err)
	}
	if ok, err := SetNX("b", "2", time.Minute); err != nil || !ok {
		t.Fatalf("setnx new: ok=%v err=%v", ok, err)
	}

	if err := Set("exp", "v", 50*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	time.Sleep(80 * time.Millisecond)
	if _, err := Get("exp"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expired key: got %v", err)
	}

	_ = Set("u1", "e", 0)
	_ = Set("u2", "e", 0)
	_ = Set("x", "y", 0)
	if keys := GetAllMatchedKeys("u*"); len(keys) != 2 {
		t.Fatalf("scan u*: %v", keys)
	}

	_, _ = LPush("l", "a")
	_, _ = LPush("l", "b")
	if vals, _ := LRange("l", 0, -1); len(vals) != 2 || vals[0] != "b" || vals[1] != "a" {
		t.Fatalf("lpush order: %v", vals)
	}
	if v, err := RPop("l"); err != nil || v != "a" {
		t.Fatalf("rpop: %q %v", v, err)
	}

	_, _ = LPush("l2", "a", "b", "c")
	if vals, _ := LRange("l2", 0, -1); len(vals) != 3 || vals[0] != "c" {
		t.Fatalf("multi lpush: %v", vals)
	}
	_ = LTrim("l2", 0, 1)
	if vals, _ := LRange("l2", 0, -1); len(vals) != 2 || vals[0] != "c" || vals[1] != "b" {
		t.Fatalf("ltrim: %v", vals)
	}
}
