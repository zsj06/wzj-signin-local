package server

import (
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"wzj_signin/db"
	"wzj_signin/model"
	"wzj_signin/service"
)

func RegisterOpenIDHandler(c *gin.Context) {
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
	if _, err := service.GetAllSigns(openId); err != nil {
		c.JSON(http.StatusOK, gin.H{"message": "你提供的OpenId无效，请重新检查。"})
		return
	}

	// OpenID 设定 4 小时过期
	if err := db.Set("wzj:user:"+openId, value, 4*time.Hour); err != nil {
		log.Println("Error setting wzj:user key:", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存 OpenID 失败"})
		return
	}

	// 保存用户自定义经纬度（0 表示永不过期）
	if location != "" {
		err := db.Set("wzj:gps:"+openId, location, 0)
		if err != nil {
			log.Println("Error setting wzj:gps key:", err)
			_ = db.Del("wzj:user:" + openId)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "保存 GPS 信息失败"})
			return
		} else {
			log.Println("Location saved for", openId, ":", location)
		}
	}

	c.JSON(http.StatusOK, gin.H{"message": "OpenId添加到监控池成功!"})
}

func OpenIdsHandler(c *gin.Context) {
	keys := db.GetAllMatchedKeys("wzj:user:*")
	openIds := make([]string, 0, len(keys))
	for _, k := range keys {
		if strings.HasPrefix(k, "wzj:user:") {
			id := strings.TrimPrefix(k, "wzj:user:")
			if strings.TrimSpace(id) != "" {
				openIds = append(openIds, id)
			}
		}
	}
	c.JSON(http.StatusOK, gin.H{"openIds": openIds, "count": len(openIds), "keys": keys})
}
