package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"wzj_signin/db"
	"wzj_signin/model"
	"wzj_signin/service"
)

func TestRegistrationFailure(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		code int
		want string
	}{
		{"expired", service.ErrInvalidOpenID, http.StatusBadRequest, "登录信息已失效"},
		{"network", errors.New("private details"), http.StatusBadGateway, "稍后重试"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodPost, "/register",
				strings.NewReader(`{"openId":"0123456789abcdef0123456789abcdef","value":"test@example.com"}`))
			registerOpenID(c, func(string) ([]model.SignData, error) {
				return nil, tc.err
			}, nil)
			body := w.Body.String()
			if w.Code != tc.code || !strings.Contains(body, tc.want) || strings.Contains(body, "private details") {
				t.Fatalf("unexpected response: %d %s", w.Code, body)
			}
		})
	}
}

func TestRegistrationAlreadyActiveQR(t *testing.T) {
	store := filepath.Join(t.TempDir(), "store.json")
	t.Setenv("STORE_PATH", store)
	if err := db.InitStore(); err != nil {
		t.Fatal(err)
	}

	fetched, notified := 0, 0
	active := []model.SignData{
		{CourseID: 3, SignID: 5, IsQR: 1, Name: "private course"},
		{CourseID: 3, SignID: 6, IsQR: 1, IsGPS: 1},
		{CourseID: 3, SignID: 5, IsQR: 1},
		{CourseID: 3, SignID: 7},
		{CourseID: 3, SignID: 8, IsGPS: 1},
		{SignID: 9, IsQR: 1},
	}
	register := func() *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/register", strings.NewReader(`{"openId":"demo","value":"test@example.com"}`))
		registerOpenID(c, func(id string) ([]model.SignData, error) {
			fetched++
			if id != "demo" {
				t.Fatal("wrong account")
			}
			return active, nil
		}, func(s model.SignData, m db.Monitor) {
			if !m.Active() || len(db.ActiveQRs("demo")) != 2 || s.IsQR == 0 || s.SignID < 5 || s.SignID > 6 {
				t.Fatal("notification before commit or for an unrelated activity")
			}
			notified++
		})
		return w
	}
	w := register()
	if fetched != 1 || notified != 2 || w.Code != http.StatusOK {
		t.Fatalf("got %d fetches, %d notifications, status %d", fetched, notified, w.Code)
	}
	check := func(w *httptest.ResponseRecorder) {
		t.Helper()
		var body struct {
			Active []qrLink `json:"activeQRs"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if w.Header().Get("Cache-Control") != "no-store" || strings.Contains(w.Body.String(), "private course") ||
			len(body.Active) != 2 || body.Active[0].URL != "/static/qr.html?sign=5&course=3" || body.Active[1].SignID != 6 {
			t.Fatalf("unexpected links: %s", w.Body.String())
		}
	}
	check(w)
	// No ticker or remote server is running. Multiple tabs must still see both links.
	r := gin.New()
	r.GET("/pendingqr/:openId", PendingQRCodeHandler)
	for i := 0; i < 2; i++ {
		result := httptest.NewRecorder()
		r.ServeHTTP(result, httptest.NewRequest(http.MethodGet, "/pendingqr/demo", nil))
		check(result)
	}
	active = nil
	w = register()
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "本次查询未发现") || len(db.ActiveQRs("demo")) != 0 {
		t.Fatalf("stale reminder after empty result: %s", w.Body.String())
	}
	if err := os.Mkdir(store+".tmp", 0700); err != nil {
		t.Fatal(err)
	}
	active = []model.SignData{{CourseID: 1, SignID: 10, IsQR: 1}}
	if w = register(); w.Code != http.StatusInternalServerError || notified != 2 || len(db.ActiveQRs("demo")) != 0 {
		t.Fatal("failed registration dispatched a notification")
	}
}
