//go:build windows

package netutil

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("hello-winhttp"))
		case "/missing":
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte("nope"))
		case "/big":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(strings.Repeat("a", 1024)))
		}
	}))
	defer srv.Close()

	status, body, err := Fetch(context.Background(), srv.URL+"/ok", 4096)
	if err != nil {
		t.Fatalf("Fetch /ok failed: %v", err)
	}
	if status != 200 || string(body) != "hello-winhttp" {
		t.Fatalf("unexpected /ok result: status=%d body=%q", status, string(body))
	}

	status, _, err = Fetch(context.Background(), srv.URL+"/missing", 4096)
	if err != nil {
		t.Fatalf("Fetch /missing failed: %v", err)
	}
	if status != 404 {
		t.Fatalf("expected 404, got %d", status)
	}

	if _, _, err := Fetch(context.Background(), srv.URL+"/big", 128); err == nil {
		t.Fatal("expected error when response exceeds maxBytes")
	}

	hx, err := RandomHex(16)
	if err != nil || len(hx) != 32 {
		t.Fatalf("RandomHex failed: len=%d err=%v", len(hx), err)
	}
}
