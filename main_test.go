package main

import (
	"sync"
	"testing"
	"time"
	"wzj_signin/model"
)

func TestOpenIDFromUserKey(t *testing.T) {
	tests := []struct {
		name string
		key  string
		want string
	}{
		{name: "valid", key: "wzj:user:0123456789abcdef", want: "0123456789abcdef"},
		{name: "trims whitespace", key: "wzj:user:  abc  ", want: "abc"},
		{name: "other key", key: "wzj:gps:abc", want: "wzj:gps:abc"},
		{name: "prefix only", key: "wzj:user:", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := openIDFromUserKey(tt.key); got != tt.want {
				t.Fatalf("openIDFromUserKey(%q) = %q, want %q", tt.key, got, tt.want)
			}
		})
	}
}

func TestPollOpenIDsFetchesUsersConcurrently(t *testing.T) {
	const users = 3
	started := make(chan struct{}, users)
	release := make(chan struct{})
	var once sync.Once

	done := make(chan struct{})
	go func() {
		pollOpenIDs([]string{"user-a", "user-b", "user-c"}, users, func(string) ([]model.SignData, error) {
			started <- struct{}{}
			once.Do(func() { close(done) })
			<-release
			return nil, nil
		})
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("no user fetch started")
	}

	for i := 1; i < users; i++ {
		select {
		case <-started:
		case <-time.After(time.Second):
			t.Fatalf("only %d user fetches started; expected concurrent fetches", i+1)
		}
	}
	close(release)
}
