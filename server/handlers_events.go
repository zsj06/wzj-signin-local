package server

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"wzj_signin/db"
	"wzj_signin/model"

	"github.com/gin-gonic/gin"
)

func SigninEventsHandler(c *gin.Context) {
	openId := strings.TrimSpace(c.Param("openId"))
	if len(openId) != 32 {
		c.JSON(http.StatusBadRequest, gin.H{"ok": false, "message": "invalid openId"})
		return
	}

	limit := 10
	if v := strings.TrimSpace(c.Query("limit")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			limit = n
		}
	}
	if limit < 1 {
		limit = 1
	}
	if limit > 50 {
		limit = 50
	}

	key := "wzj:events:signin:" + openId
	vals, err := db.LRange(key, 0, int64(limit-1))
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"events": []model.SigninEvent{}, "count": 0})
		return
	}

	events := make([]model.SigninEvent, 0, len(vals))
	for _, s := range vals {
		var evt model.SigninEvent
		if json.Unmarshal([]byte(s), &evt) == nil {
			events = append(events, evt)
		}
	}
	c.JSON(http.StatusOK, gin.H{"events": events, "count": len(events)})
}
