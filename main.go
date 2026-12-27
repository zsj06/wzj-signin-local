package main

import (
	"errors"
	"log"
	"sync"
	"time"

	"github.com/spf13/viper"

	"wzj_signin/db"
	"wzj_signin/model"
	"wzj_signin/service"
)

func main() {
	launch()
}

func startTimer() {
	interval := viper.GetInt("app.interval")
	if interval <= 0 {
		interval = 8
	}
	pollConcurrency := viper.GetInt("app.poll_concurrency")
	if pollConcurrency <= 0 {
		pollConcurrency = 8
	}
	ticker := time.NewTicker(time.Duration(interval) * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		pollMonitors(db.Monitors(), pollConcurrency, service.GetAllSigns)
	}
}

// Recheck the snapshot after waiting for a slot, and again after the network
// request. An account can be paused, removed or replaced during either wait.
func pollMonitors(monitors []db.Monitor, concurrency int, fetch func(string) ([]model.SignData, error)) {
	if concurrency <= 0 || concurrency > len(monitors) {
		concurrency = len(monitors)
	}
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	for _, monitor := range monitors {
		if monitor.Paused {
			continue
		}
		sem <- struct{}{}
		wg.Add(1)
		go func(m db.Monitor) {
			defer wg.Done()
			defer func() { <-sem }()
			if !m.Active() {
				return
			}

			signList, err := fetch(m.OpenID)
			if errors.Is(err, service.ErrInvalidOpenID) {
				if err := m.Invalidate(); err != nil {
					log.Printf("expire registration: %v", err)
				}
				return
			}
			if err != nil {
				log.Printf("poll signs failed: %v", err)
				return
			}
			if !m.Active() {
				return
			}
			for _, sign := range signList {
				go service.Signin(sign, m)
			}
		}(monitor)
	}
	wg.Wait()
}
