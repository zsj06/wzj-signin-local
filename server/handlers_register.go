package server

import (
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"wzj_signin/db"
	"wzj_signin/model"
	"wzj_signin/service"
)

func RegisterOpenIDHandler(c *gin.Context) {
	registerOpenID(c, service.GetAllSigns)
}

func registerOpenID(c *gin.Context, fetch func(string) ([]model.SignData, error)) {
	var registerOpenIdData model.RegisterOpenIdData
	if err := c.ShouldBindJSON(&registerOpenIdData); err != nil {
		log.Println("Error binding JSON:", err.Error())
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求数据格式错误：" + err.Error()})
		return
	}

	openId := registerOpenIdData.OpenId
	value := strings.TrimSpace(registerOpenIdData.Value)
	location := registerOpenIdData.Location
	if strings.TrimSpace(openId) == "" || value == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "OpenID 和邮箱不能为空"})
		return
	}
	openId = strings.TrimSpace(openId)

	// Verify first, so invalid credentials do not enter the monitoring pool.
	if _, err := fetch(openId); err != nil {
		if errors.Is(err, service.ErrInvalidOpenID) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "登录信息已失效，请更新 OpenID 后再提交。"})
			return
		}
		c.JSON(http.StatusBadGateway, gin.H{"error": "暂时无法验证 OpenID，请稍后重试。"})
		return
	}

	if err := db.RegisterMonitor(openId, value, location); err != nil {
		log.Println("Register monitor:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "无法保存登记，请检查数据目录的写入权限和剩余空间。"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"ok": true, "message": "已加入监控池，有效期最长 4 小时。可在历史页查看提醒。"})
}

func OpenIdsHandler(c *gin.Context) {
	monitors := db.Monitors()
	openIds := make([]string, 0, len(monitors))
	keys := make([]string, 0, len(monitors))
	for _, m := range monitors {
		if !m.Paused {
			openIds = append(openIds, m.OpenID)
			keys = append(keys, "wzj:user:"+m.OpenID)
		}
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"openIds": openIds, "count": len(openIds), "keys": keys})
}
