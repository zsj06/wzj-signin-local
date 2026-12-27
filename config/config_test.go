package config

import (
	"os"
	"sync"
	"testing"

	"github.com/spf13/viper"
)

func TestRuntimeSettings(t *testing.T) {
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
		viper.Reset()
		loadOnce = sync.Once{}
		loadErr = nil
		current = AppConfig{}
	})

	if err := Load(); err != nil {
		t.Fatal(err)
	}
	if Current().Mail.NotifyInvalid {
		t.Fatal("login email must be opt-in")
	}
	if Current().NormalDelay != 20 {
		t.Fatal("unexpected default delay")
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 1000; i++ {
			_ = Current()
		}
	}()
	form := AppConfig{NormalDelay: 0, Mail: MailConfig{Password: "test-only", NotifyInvalid: true}}
	reply, err := UpdateFromUI(form)
	<-done
	if err != nil || reply.NormalDelay != 0 || !reply.PasswordSet || reply.Mail.Password != "" {
		t.Fatalf("unexpected UI settings or error: %v", err)
	}
	form.Mail.Password = ""
	if _, err := UpdateFromUI(form); err != nil {
		t.Fatal(err)
	}
	stored, err := readOverrides()
	if err != nil || stored.Mail.Password != "" || stored.NormalDelay != 0 {
		t.Fatalf("unexpected persisted settings or error: %v", err)
	}
	viper.Reset()
	loadOnce = sync.Once{}
	if err := Load(); err != nil {
		t.Fatal(err)
	}
	if got := Current(); !got.Mail.NotifyInvalid || got.NormalDelay != 0 || got.Mail.Password != "test-only" {
		t.Fatal("zero delay and retained password must survive a restart")
	}
}
