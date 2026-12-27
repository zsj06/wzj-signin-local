package server

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"wzj_signin/db"
	"wzj_signin/qr"
)

type qrLink struct {
	SignID   int    `json:"signId"`
	CourseID int    `json:"courseId"`
	URL      string `json:"url"`
}

func qrLinks(keys []string) []qrLink {
	links := make([]qrLink, 0, len(keys))
	for _, raw := range keys {
		// Also accept old signId and courseId:signId entries.
		courseID := 0
		sign := strings.TrimSpace(raw)
		if i := strings.IndexAny(raw, ",:"); i >= 0 {
			courseID, _ = strconv.Atoi(strings.TrimSpace(raw[:i]))
			sign = strings.TrimSpace(raw[i+1:])
		}
		signID, err := strconv.Atoi(sign)
		if err != nil || signID <= 0 {
			continue
		}
		url := "/static/qr.html?sign=" + strconv.Itoa(signID)
		if courseID > 0 {
			url += "&course=" + strconv.Itoa(courseID)
		}
		links = append(links, qrLink{SignID: signID, CourseID: courseID, URL: url})
	}
	return links
}

func PendingQRCodeHandler(c *gin.Context) {
	links := qrLinks(db.ActiveQRs(c.Param("openId")))
	var first qrLink
	if len(links) > 0 {
		first = links[0]
	}
	// Keep the original top-level fields for pages opened before an upgrade.
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"signId": first.SignID, "courseId": first.CourseID, "url": first.URL, "activeQRs": links})
}

func QRCodeHandler(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	signId := c.Param("signId")
	id, _ := strconv.Atoi(signId)
	course, _ := strconv.Atoi(c.Query("courseId"))
	state := qr.Status(course, id)
	qrUrl, err := db.Get("wzj:qr:" + signId)
	if err != nil {
		if !errors.Is(err, db.ErrNotFound) {
			log.Println("Error getting value for key:", err)
		}
		c.JSON(http.StatusOK, gin.H{"qrUrl": "", "state": state})
		return
	}
	c.JSON(http.StatusOK, gin.H{"qrUrl": qrUrl, "state": state})
}

// 允许二维码页在打开时主动触发一次 WS 监听（用于服务重启后、或用户较晚打开页面时）
// GET /qrws/start?courseId=1449049&signId=3854920
func StartQRCodeWSHandler(c *gin.Context) {
	courseIdStr := strings.TrimSpace(c.Query("courseId"))
	signIdStr := strings.TrimSpace(c.Query("signId"))

	courseId, _ := strconv.Atoi(courseIdStr)
	signId, _ := strconv.Atoi(signIdStr)
	if courseId <= 0 || signId <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"ok": false, "message": "invalid courseId/signId"})
		return
	}

	qr.InitQrSign(courseId, signId)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
