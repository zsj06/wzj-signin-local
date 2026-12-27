package server

import (
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/spf13/viper"
)

func Listen() (net.Listener, error) {
	addr := listenAddress(viper.GetString("server.addr"))
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("无法监听 %s，请检查端口是否已占用，或设置 PORT 更换端口：%w", addr, err)
	}
	return listener, nil
}

func NewRouter(assets fs.FS) (*gin.Engine, error) {
	static, err := fs.Sub(assets, "static")
	if err != nil {
		return nil, err
	}
	files := http.FS(static)
	// Request URLs may contain an OpenID or a QR token.
	r := gin.New()
	r.Use(gin.Recovery())
	if err := r.SetTrustedProxies([]string{"127.0.0.1", "::1"}); err != nil {
		return nil, err
	}

	r.GET("/", func(c *gin.Context) { c.Redirect(http.StatusFound, "/home") })
	for _, route := range []string{"/home", "/submit", "/history", "/settings", "/about"} {
		route := route
		r.GET(route, func(c *gin.Context) { c.FileFromFS(route+".html", files) })
		r.GET(route+"/", func(c *gin.Context) { c.Redirect(http.StatusMovedPermanently, route) })
	}
	r.StaticFS("/static", files)

	r.POST("/register", RegisterOpenIDHandler)
	r.GET("/openids", OpenIdsHandler)
	r.GET("/api/monitor-alerts", ListMonitorAlertsHandler)
	r.POST("/api/monitor-alerts", DismissMonitorAlertHandler)
	r.GET("/api/monitors", ListMonitorsHandler)
	r.POST("/api/monitors", UpdateMonitorHandler)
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

	return r, nil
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
