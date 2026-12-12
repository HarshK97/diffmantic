package server

import (
	"context"
	"net/http"
)

func NewMux(svc Service) http.Handler {
	timeout := 30
	return withTimeout(svc.Routes(), timeout)
}

func writeJSON(w http.ResponseWriter, code int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
}

func healthCheck(w http.ResponseWriter) {
	w.WriteHeader(http.StatusOK)
}

func parsePort(raw string) int {
	raw = trimPort(raw)
	if raw == "" {
		return 8080
	}
	return mustAtoi(raw)
}
