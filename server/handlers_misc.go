package server

import (
	"fmt"
	"net/http"
	"wzj_signin/config"

	"github.com/gin-gonic/gin"
	"github.com/spf13/viper"
)

func ServerInfoHandler(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"interval":        viper.GetInt("app.interval"),
		"pollConcurrency": viper.GetInt("app.poll_concurrency"),
		"delay":           config.Current().NormalDelay,
	})
}

func ServerNoticeHandler(c *gin.Context) {
	interval := viper.GetInt("app.interval")
	delay := config.Current().NormalDelay
	c.JSON(http.StatusOK, gin.H{
		"notice": fmt.Sprintf("当前配置：查询间隔 %d 秒；GPS/普通签到延迟 %d 秒；二维码签到无延迟（检测到后会弹窗/邮件提醒）", interval, delay),
	})
}
