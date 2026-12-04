package server

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	qrcode "github.com/skip2/go-qrcode"

	"wzj_signin/db"
)

// QRImageHandler renders a PNG QR code for the latest QR URL stored locally.
// This is designed for embedding into HTML emails.
func QRImageHandler(c *gin.Context) {
	signId := strings.TrimSpace(c.Param("signId"))
	if signId == "" {
		c.Status(http.StatusBadRequest)
		return
	}

	size := 260
	if s := strings.TrimSpace(c.Query("size")); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n >= 120 && n <= 800 {
			size = n
		}
	}

	qrUrl, err := db.Get("wzj:qr:" + signId)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			c.Status(http.StatusNotFound)
			return
		}
		c.Status(http.StatusInternalServerError)
		return
	}
	qrUrl = strings.TrimSpace(qrUrl)
	if qrUrl == "" {
		c.Status(http.StatusNotFound)
		return
	}

	png, err := qrcode.Encode(qrUrl, qrcode.Medium, size)
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}

	// Try hard to avoid email-client/proxy caching
	c.Header("Content-Type", "image/png")
	c.Header("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0")
	c.Header("Pragma", "no-cache")
	c.Header("Expires", "0")
	c.Data(http.StatusOK, "image/png", png)
}