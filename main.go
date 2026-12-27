package main

import (
	"errors"
	"log"
	"sync"
	"time"

	"github.com/spf13/viper"

	"wzj_signin/config"
	"wzj_signin/db"
	"wzj_signin/mail"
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
				account, recipient, err := m.Invalidate()
				if err != nil {
					log.Printf("保存登录失效提醒失败: %v", err)
				} else if account != "" {
					log.Printf("账号 %s 登录已失效，已停止监控，请重新登记。", account)
					cfg := config.Current().Mail
					if cfg.Enabled && cfg.NotifyInvalid && recipient != "" {
						go mail.SendEmail("微助教登录已失效，请重新登记",
							"账号 "+account+" 的监控已停止，无法接收新的二维码提醒。请重新登录微助教，在助手的提交页登记新的 OpenID。", recipient)
					}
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
			keys, _ := service.ActiveQRs(signList)
			if err := m.SetActiveQRs(keys); err != nil {
				if errors.Is(err, db.ErrNotFound) {
					return
				}
				log.Printf("保存扫码提醒失败: %v", err)
			}
			for _, sign := range signList {
				go service.Signin(sign, m)
			}
		}(monitor)
	}
	wg.Wait()
}
