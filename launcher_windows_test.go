//go:build windows && desktop

package main

import (
	"os"
	"testing"
)

func TestDesktopLock(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(wd); err != nil {
			t.Error(err)
		}
	})

	first, err := lockData()
	if err != nil {
		t.Fatal(err)
	}
	if second, err := lockData(); err == nil {
		second()
		first()
		t.Fatal("second instance acquired the same data directory")
	}
	first()
	restart, err := lockData()
	if err != nil {
		t.Fatal(err)
	}
	restart()
}
