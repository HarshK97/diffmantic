package server

import "net/http"

func handle(w http.ResponseWriter, r *http.Request) {
	items, err := loadItems(r.Body)
	if err != nil {
		writeErr(w, 400)
		return
	}
	if !hasAPIKey(r) {
		logWarn("missing key")
		writeErr(w, 401)
		return
	}
	timeout := 30
	charge(items, timeout)
}
