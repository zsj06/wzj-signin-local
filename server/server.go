package server

import (
	"net"
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/spf13/viper"
)

func Start() error {
	// Request URLs may contain an OpenID or a QR token.
	r := gin.New()
	r.Use(gin.Recovery())
	if err := r.SetTrustedProxies([]string{"127.0.0.1", "::1"}); err != nil {
		return err
	}

	// 1) 入口：根路径直接到主页（更简洁）
	r.GET("/", func(c *gin.Context) {
		c.Redirect(http.StatusFound, "/home")
	})

	// 2) 友好路由：不带 .html
	r.GET("/home", func(c *gin.Context) { c.File("./static/home.html") })
	r.GET("/home/", func(c *gin.Context) { c.Redirect(http.StatusMovedPermanently, "/home") })

	r.GET("/submit", func(c *gin.Context) { c.File("./static/submit.html") })
	r.GET("/submit/", func(c *gin.Context) { c.Redirect(http.StatusMovedPermanently, "/submit") })

	r.GET("/history", func(c *gin.Context) { c.File("./static/history.html") })
	r.GET("/history/", func(c *gin.Context) { c.Redirect(http.StatusMovedPermanently, "/history") })

	r.GET("/settings", func(c *gin.Context) { c.File("./static/settings.html") })
	r.GET("/settings/", func(c *gin.Context) { c.Redirect(http.StatusMovedPermanently, "/settings") })

	r.GET("/about", func(c *gin.Context) { c.File("./static/about.html") })

	// 3) 静态资源（CSS/JS/qr.html 等）
	// 注意：Gin 不允许同时存在 /home 与 /home/*filepath，因此静态资源放到 /static
	r.Static("/static", "./static") // 使用相对路径

	// 4. API
	r.POST("/register", RegisterOpenIDHandler)
	r.GET("/openids", OpenIdsHandler)
	r.GET("/qr/:signId", QRCodeHandler)
	r.GET("/qrimg/:signId", QRImageHandler)
	r.GET("/qrws/start", StartQRCodeWSHandler)
	r.GET("/pendingqr/:openId", PendingQRCodeHandler)
	r.GET("/pendingevent/:openId", PendingEventHandler)
	r.GET("/api/appconfig", GetAppConfigHandler)
	r.POST("/api/appconfig", UpdateAppConfigHandler)
	r.GET("/api/frontendsettings", GetFrontendSettingsHandler)
	r.POST("/api/frontendsettings", UpdateFrontendSettingsHandler)
	r.GET("/serverinfo", ServerInfoHandler)
	r.GET("/notice", ServerNoticeHandler)

	return r.Run(listenAddress(viper.GetString("server.addr")))
}

func listenAddress(configured string) string {
	if addr := strings.TrimSpace(configured); addr != "" {
		return addr
	}
	host := strings.TrimSpace(os.Getenv("LISTEN_HOST"))
	if host == "" {
		host = "127.0.0.1"
	}
	port := strings.TrimPrefix(strings.TrimSpace(os.Getenv("PORT")), ":")
	if port == "" {
		port = "8080"
	}
	return net.JoinHostPort(host, port)
}
