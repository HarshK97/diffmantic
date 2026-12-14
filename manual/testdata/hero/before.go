package server

import "net/http"

func handle(r *http.Request) {
	items, err := loadItems(r.Body)
	if err != nil {
		writeErr(400)
		return
	}
	if !hasAPIKey(r) {
		logWarn("missing key")
		writeErr(401)
		return
	}
	timeout := 30
	charge(items, timeout)
}
