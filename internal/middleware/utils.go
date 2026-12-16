package middleware

import "net/http"

func ToMiddleware(fn func(http.HandlerFunc) http.HandlerFunc) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return fn(next.ServeHTTP)
	}
}
