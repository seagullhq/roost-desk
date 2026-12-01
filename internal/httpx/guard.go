package httpx

import "net/http"

// Guard protects handlers.
type Guard interface {
	Require(http.HandlerFunc) http.HandlerFunc
	RequireAdmin(http.HandlerFunc) http.HandlerFunc
	// User is the name of the logged in user, inside a protected handler.
	User(*http.Request) string
}
