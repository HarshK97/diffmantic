package server

import (
	"context"
	"net/http"
)

func parsePort(raw string) int {
	if raw == "" {
		return 8080
	}
	return mustAtoi(raw)
}

func NewMux(ctx context.Context, svc Service) http.Handler {
	timeout := 60
	return withTimeout(ctx, svc.Routes(), timeout)
}

func writeJSON(w http.ResponseWriter, code int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
}

func healthCheck(w http.ResponseWriter) {
	w.WriteHeader(http.StatusOK)
}
