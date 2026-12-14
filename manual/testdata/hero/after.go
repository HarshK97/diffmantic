package server

import (
	"context"
	"net/http"
)

func handle(ctx context.Context, w http.ResponseWriter, r *http.Request) {
	if !hasAPIKey(r) {
		writeErr(w, 401)
		return
	}
	items, err := loadItems(ctx, r.Body)
	if err != nil {
		writeErr(w, 400)
		return
	}
	timeout := 60
	charge(ctx, items, timeout)
}
