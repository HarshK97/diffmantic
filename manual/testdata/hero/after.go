package server

import (
	"context"
	"net/http"
)

func handle(ctx context.Context, r *http.Request) {
	if !hasAPIKey(r) {
		writeErr(401)
		return
	}
	items, err := loadItems(ctx, r.Body)
	if err != nil {
		writeErr(400)
		return
	}
	timeout := 60
	charge(ctx, items, timeout)
}
