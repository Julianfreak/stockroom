package main

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestNewHTTPServerConfiguresAddressTimeoutsAndHandler(t *testing.T) {
	handler := http.NewServeMux()
	server := newHTTPServer(9090, handler)

	if server.Addr != ":9090" {
		t.Errorf("Addr = %q, want %q", server.Addr, ":9090")
	}
	if server.Handler != handler {
		t.Error("Handler = nil or different handler, want the provided handler")
	}
	if server.ReadHeaderTimeout != 5*time.Second {
		t.Errorf("ReadHeaderTimeout = %v, want 5s", server.ReadHeaderTimeout)
	}
	if server.ReadTimeout != 10*time.Second {
		t.Errorf("ReadTimeout = %v, want 10s", server.ReadTimeout)
	}
	if server.WriteTimeout != 15*time.Second {
		t.Errorf("WriteTimeout = %v, want 15s", server.WriteTimeout)
	}
	if server.IdleTimeout != 60*time.Second {
		t.Errorf("IdleTimeout = %v, want 60s", server.IdleTimeout)
	}
}

func TestRunRejectsInvalidConfiguration(t *testing.T) {
	t.Setenv("PORT", "invalid")

	err := run()
	if err == nil {
		t.Fatal("run() error = nil, want configuration error")
	}
	for _, want := range []string{"load configuration", "PORT must be an integer between 1 and 65535"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("run() error = %q, want substring %q", err, want)
		}
	}
}
