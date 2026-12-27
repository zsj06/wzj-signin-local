package server

import "testing"

func TestListenAddress(t *testing.T) {
	for _, tc := range []struct {
		name, config, host, port, want string
	}{
		{"local default", "", "", "", "127.0.0.1:8080"},
		{"custom port", "", "", ":18080", "127.0.0.1:18080"},
		{"container", "", "0.0.0.0", "8080", "0.0.0.0:8080"},
		{"ipv6", "", "::1", "9090", "[::1]:9090"},
		{"explicit address wins", "localhost:9090", "0.0.0.0", "8080", "localhost:9090"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("LISTEN_HOST", tc.host)
			t.Setenv("PORT", tc.port)
			if got := listenAddress(tc.config); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
