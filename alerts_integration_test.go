package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"wzj_signin/db"
	"wzj_signin/model"
	"wzj_signin/server"
	"wzj_signin/service"
)

func TestLastMonitorLoginFailureReachesBrowser(t *testing.T) {
	const id = "1234567890abcdef1234567890abcdef"
	seedMonitors(t, id)
	router, err := server.NewRouter(webFiles)
	if err != nil {
		t.Fatal(err)
	}
	request := func(method, path, body string) string {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("%s status %d", path, w.Code)
		}
		return w.Body.String()
	}
	const path = "/api/monitor-alerts"
	pollMonitors(db.Monitors(), 1, func(string) ([]model.SignData, error) { return nil, errors.New("timeout") })
	if !db.Monitors()[0].Active() || request("GET", path, "") != `{"alerts":[]}` {
		t.Fatal("network failure must not expire login")
	}
	pollMonitors(db.Monitors(), 1, func(string) ([]model.SignData, error) { return nil, service.ErrInvalidOpenID })
	if !strings.Contains(request("GET", "/openids", ""), `"openIds":[]`) {
		t.Fatal("invalid account still active")
	}
	raw := request("GET", path, "")
	if strings.Contains(raw, id) || strings.Contains(raw, "@") || raw != request("GET", path, "") {
		t.Fatal("alert leaked account details or was consumed on read")
	}
	var result struct {
		Alerts []db.MonitorAlert `json:"alerts"`
	}
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Alerts) != 1 || result.Alerts[0].Reason != "invalid" || result.Alerts[0].Account != "12345…cdef" {
		t.Fatal(raw)
	}
	request("POST", path, `{"id":"`+result.Alerts[0].ID+`"}`)
	if request("GET", path, "") != `{"alerts":[]}` {
		t.Fatal("failed to dismiss notice")
	}
}
