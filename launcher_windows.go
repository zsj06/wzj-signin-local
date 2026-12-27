//go:build windows && desktop

package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/gin-gonic/gin"
	"golang.org/x/sys/windows"
)

const desktop = true

func prepareRuntime() (func(), error) {
	gin.SetMode(gin.ReleaseMode)
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	// Windows shortcuts may start with an arbitrary working directory.
	dir := filepath.Dir(exe)
	if err := os.Chdir(dir); err != nil {
		return nil, err
	}
	log.Printf("数据目录：%s", filepath.Join(dir, "data"))
	return lockData()
}

func lockData() (func(), error) {
	if err := os.MkdirAll("data", 0o700); err != nil {
		return nil, fmt.Errorf("请把程序放到可写的文件夹中：%w", err)
	}
	// An exclusive handle prevents a second copy from writing to this directory
	// even if it uses another port. Windows drops the lock on process exit.
	name, err := windows.UTF16PtrFromString(`data\.wzj.lock`)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(name, windows.GENERIC_WRITE, 0, nil, windows.OPEN_ALWAYS, windows.FILE_FLAG_DELETE_ON_CLOSE, 0)
	if errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
		return nil, errors.New("该目录中的程序已运行，请返回原窗口查看访问地址")
	}
	if err != nil {
		return nil, fmt.Errorf("无法锁定数据目录，请检查程序是否已运行或目录是否可写：%w", err)
	}
	return func() { windows.CloseHandle(h) }, nil
}

func openBrowser(url string) {
	target, err := windows.UTF16PtrFromString(url)
	if err == nil {
		err = windows.ShellExecute(0, nil, target, nil, nil, windows.SW_SHOWNORMAL)
	}
	if err != nil {
		log.Printf("无法自动打开浏览器，请手动访问 %s", url)
	}
}
