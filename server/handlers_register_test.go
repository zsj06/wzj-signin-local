package server

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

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
			})
			body := w.Body.String()
			if w.Code != tc.code || !strings.Contains(body, tc.want) || strings.Contains(body, "private details") {
				t.Fatalf("unexpected response: %d %s", w.Code, body)
			}
		})
	}
}
