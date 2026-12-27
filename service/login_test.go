package service

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGetAllSignsLoginFailures(t *testing.T) {
	orig := getAllSignsUrl
	t.Cleanup(func() { getAllSignsUrl = orig })
	for _, tc := range []struct {
		name             string
		code             int
		body             string
		invalid, success bool
	}{
		{"invalid text", 200, "登录信息失效", true, false},
		{"escaped", 200, `{"message":"\u767b\u5f55\u4fe1\u606f\u5931\u6548"}`, true, false},
		{"nested", 403, `{"error":{"msg":"登录已过期，请重新登录"}}`, true, false},
		{"unauthorized", 401, "", true, false},
		{"forbidden", 403, "禁止访问", false, false},
		{"rate limited", 429, "登录信息失效", false, false},
		{"unavailable", 503, "登录信息失效", false, false},
		{"bad page", 200, "<html>登录信息已失效</html>", false, false},
		{"malformed", 200, "{", false, false},
		{"empty", 200, "[]", false, true},
		{"course title", 200, `[{"name":"登录信息失效"}]`, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.code)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			getAllSignsUrl = srv.URL
			_, err := GetAllSigns("test")
			if errors.Is(err, ErrInvalidOpenID) != tc.invalid || (err == nil) != tc.success {
				t.Fatalf("unexpected response: %v", err)
			}
		})
	}
	// The final test server is closed, so this cannot reach the real service.
	if getAllSignsUrl != orig {
		if _, err := GetAllSigns("test"); err == nil || errors.Is(err, ErrInvalidOpenID) {
			t.Fatal("connection failure invalidated login")
		}
	}
}
