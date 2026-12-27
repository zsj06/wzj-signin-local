package main

import (
	"embed"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"time"

	"wzj_signin/config"
	"wzj_signin/db"
	"wzj_signin/server"
)

//go:embed static/*.css static/*.html static/*.js static/*.png static/*.svg
var webFiles embed.FS

func launch() {
	if err := run(); err != nil {
		log.Printf("启动失败：%v", err)
		if desktop && os.Getenv("WZJ_NO_BROWSER") != "1" {
			fmt.Fprintln(os.Stderr, "按回车键退出。")
			fmt.Scanln()
		}
		os.Exit(1)
	}
}

func run() error {
	cleanup, err := prepareRuntime()
	if err != nil {
		return err
	}
	defer cleanup()
	if err := config.Load(); err != nil {
		return fmt.Errorf("请检查配置和目录写入权限：%w", err)
	}
	// Bind before touching the running instance's store or starting any pollers.
	listener, err := server.Listen()
	if err != nil {
		return err
	}
	defer listener.Close()
	router, err := server.NewRouter(webFiles)
	if err != nil {
		return err
	}
	if err := db.InitStore(); err != nil {
		return fmt.Errorf("读取状态文件失败：%w", err)
	}

	url := homeURL(listener.Addr().(*net.TCPAddr))
	log.Printf("微助教签到助手已启动，请访问 %s", url)
	log.Print("保持此窗口打开，按 Ctrl+C 停止服务。")
	if desktop && os.Getenv("WZJ_NO_BROWSER") != "1" {
		go openBrowser(url)
	}
	go startTimer()
	srv := &http.Server{Handler: router, ReadHeaderTimeout: 10 * time.Second}
	return srv.Serve(listener)
}

func homeURL(addr *net.TCPAddr) string {
	host, port, _ := net.SplitHostPort(addr.String())
	if addr.IP.IsUnspecified() || addr.IP.IsLoopback() {
		host = "localhost"
	}
	return "http://" + net.JoinHostPort(host, port) + "/home"
}
