package main

import (
	"log"
	"strings"
	"sync"
	"time"
	"wzj_signin/config"
	"wzj_signin/db"
	"wzj_signin/model"
	"wzj_signin/server"
	"wzj_signin/service"

	"github.com/spf13/viper"
)

func main() {
	if err := config.Load(); err != nil {
		panic(err)
	}
	db.InitStore()
	go startTimer()
	if err := server.Start(); err != nil {
		log.Fatal(err)
	}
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
		pollAllUsers(pollConcurrency)
	}
}

// pollAllUsers starts one independent fetch operation per monitored OpenID.
// The fetches must not run serially: one slow or expired OpenID should not
// delay the remaining users past a short-lived sign-in window.
func pollAllUsers(pollConcurrency int) {
	openIDs := make([]string, 0)
	for _, key := range db.GetAllMatchedKeys("wzj:user:*") {
		if openID := openIDFromUserKey(key); openID != "" {
			openIDs = append(openIDs, openID)
		}
	}

	pollOpenIDs(openIDs, pollConcurrency, service.GetAllSigns)
}

func openIDFromUserKey(key string) string {
	return strings.TrimSpace(strings.TrimPrefix(key, "wzj:user:"))
}

// pollOpenIDs fetches each user's active signs concurrently. Signin already
// has its own local in-flight lock, so submitting each returned sign in a
// goroutine does not create duplicate requests when polling rounds overlap.
func pollOpenIDs(openIDs []string, concurrency int, fetch func(string) ([]model.SignData, error)) {
	if concurrency <= 0 || concurrency > len(openIDs) {
		concurrency = len(openIDs)
	}
	if concurrency == 0 {
		return
	}

	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	for _, openID := range openIDs {
		openID := openID
		if openID == "" {
			continue
		}

		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			signList, err := fetch(openID)
			if err != nil {
				log.Printf("poll signs for %s failed: %v", openID, err)
				return
			}
			for _, sign := range signList {
				go service.Signin(sign, openID)
			}
		}()
	}
	wg.Wait()
}
