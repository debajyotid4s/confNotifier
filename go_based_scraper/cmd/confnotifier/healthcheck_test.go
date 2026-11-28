package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestProbeHealthOK(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	if err := probeHealth(context.Background(), srv.URL+"/health"); err != nil {
		t.Fatalf("probeHealth(200) = %v, want nil", err)
	}
}

func TestProbeHealthNonOK(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	if err := probeHealth(context.Background(), srv.URL); err == nil {
		t.Fatal("probeHealth(503) = nil, want error")
	}
}

func TestProbeHealthUnreachable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	url := srv.URL
	srv.Close()
	if err := probeHealth(context.Background(), url); err == nil {
		t.Fatal("probeHealth(closed) = nil, want error")
	}
}

func TestHealthcheckURLDefaults(t *testing.T) {
	t.Setenv("HEALTHCHECK_URL", "")
	t.Setenv("PORT", "")
	if got := healthcheckURL(); got != "http://localhost:8080/health" {
		t.Fatalf("default url = %q, want http://localhost:8080/health", got)
	}
	t.Setenv("PORT", "9090")
	if got := healthcheckURL(); got != "http://localhost:9090/health" {
		t.Fatalf("url with PORT = %q, want http://localhost:9090/health", got)
	}
	t.Setenv("HEALTHCHECK_URL", "http://health.local/h")
	if got := healthcheckURL(); got != "http://health.local/h" {
		t.Fatalf("explicit url = %q, want passthrough", got)
	}
}
