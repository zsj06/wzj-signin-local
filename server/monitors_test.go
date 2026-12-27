package server

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"wzj_signin/db"
)

func TestMonitorAPI(t *testing.T) {
	t.Setenv("STORE_PATH", filepath.Join(t.TempDir(), "store.json"))
	if err := db.InitStore(); err != nil {
		t.Fatal(err)
	}
	if err := db.RegisterMonitor("demo", "example@example.com", "1,2"); err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.GET("/api/monitors", ListMonitorsHandler)
	router.POST("/api/monitors", UpdateMonitorHandler)
	router.GET("/openids", OpenIdsHandler)
	check := func(path, body string, status int, want string) {
		t.Helper()
		method := http.MethodGet
		if body != "" {
			method = http.MethodPost
		}
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json; charset=utf-8")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != status || !strings.Contains(w.Body.String(), want) || strings.Contains(w.Body.String(), "@") || strings.Contains(w.Body.String(), "1,2") {
			t.Fatalf("%s got %d: %s", path, w.Code, w.Body.String())
		}
	}
	const api = "/api/monitors"
	check(api, "", 200, `"paused":false`)
	check(api, `{"action":"oops","openId":"demo"}`, 400, "error")
	check(api, `{"action":"remove"}`, 400, "error")
	check(api, `{"action":"pause","openId":"demo"}`, 200, `"ok":true`)
	check(api, "", 200, `"paused":true`)
	check("/openids", "", 200, `"openIds":[]`)
	check(api, `{"action":"resume","openId":"demo"}`, 200, `"ok":true`)
	check("/openids", "", 200, `"openIds":["demo"]`)
	check(api, `{"action":"remove","openId":"demo"}`, 200, `"ok":true`)
	check(api, "", 200, `"monitors":[]`)
	check(api, `{"action":"resume","openId":"demo"}`, 404, "error")
}
