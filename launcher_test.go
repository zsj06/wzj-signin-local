package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"wzj_signin/server"
)

func TestEmbeddedWebFiles(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(wd); err != nil {
			t.Error(err)
		}
	})

	router, err := server.NewRouter(webFiles)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{
		"/home", "/submit", "/settings", "/history", "/about",
		"/static/app.css", "/static/app.js", "/static/monitors.js", "/static/alerts.js", "/static/alerts.css",
		"/static/qr.html", "/static/logo_wzj_signin.png", "/static/notifications.js",
		"/static/icons.svg", "/static/overview.svg",
	} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusOK || w.Body.Len() == 0 {
			t.Errorf("GET %s: status %d, body %d bytes", path, w.Code, w.Body.Len())
		}
		if path == "/home" && !strings.Contains(w.Body.String(), "monitors.js") {
			t.Error("home must include the monitor script")
		}
	}
	for _, path := range []string{"/static/data/secrets.json", "/static/config.example.yml"} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusNotFound {
			t.Errorf("GET %s: expected 404, got %d", path, w.Code)
		}
	}
}

func TestHomeURL(t *testing.T) {
	for _, ip := range []string{"127.0.0.1", "0.0.0.0", "::", "::1"} {
		addr := &net.TCPAddr{IP: net.ParseIP(ip), Port: 18080}
		if got := homeURL(addr); got != "http://localhost:18080/home" {
			t.Errorf("browser URL for %s: %s", ip, got)
		}
	}
}
