package server

import (
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"wzj_signin/db"
)

func ListMonitorsHandler(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"monitors": db.Monitors()})
}

func UpdateMonitorHandler(c *gin.Context) {
	if c.ContentType() != "application/json" {
		c.JSON(http.StatusUnsupportedMediaType, gin.H{"error": "请使用 JSON 请求。"})
		return
	}
	var request struct {
		OpenID string `json:"openId"`
		Action string `json:"action"`
	}
	if err := c.ShouldBindJSON(&request); err != nil || strings.TrimSpace(request.OpenID) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选择要管理的账号。"})
		return
	}
	var err error
	switch request.Action {
	case "pause", "resume":
		err = db.SetMonitorPaused(request.OpenID, request.Action == "pause")
	case "remove":
		err = db.RemoveMonitor(request.OpenID)
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "未知操作，请刷新后重试。"})
		return
	}
	if errors.Is(err, db.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "登记已过期或已移除，请刷新列表。"})
		return
	}
	if err != nil {
		log.Println("Update monitor:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "更改未保存，请检查数据目录的写入权限和剩余空间。"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
