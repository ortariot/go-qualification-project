package middleware

import (
	"context"
	"fmt"
	"log"
	"math"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	penaltyTTL    = 15 * time.Minute
	maxRetryAfter = 60
)

type RateLimitMiddleware struct {
	client *redis.Client
	window time.Duration
	limit  int
}

func NewRateLimitMiddleware(client *redis.Client, window time.Duration, limit int) *RateLimitMiddleware {
	return &RateLimitMiddleware{client: client, window: window, limit: limit}
}

func (m *RateLimitMiddleware) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := clientIP(r)

		count, err := m.increment(r.Context(), ip)
		if err != nil {
			log.Printf("[rate-limit] redis error: %v", err)
			next.ServeHTTP(w, r)
			return
		}
		if count <= int64(m.limit) {
			next.ServeHTTP(w, r)
			return
		}

		w.Header().Set("Retry-After", strconv.Itoa(m.retryAfter(r.Context(), ip)))
		respondWithError(w, "too many requests", http.StatusTooManyRequests)
	})
}

func (m *RateLimitMiddleware) increment(ctx context.Context, ip string) (int64, error) {
	windowID := time.Now().Unix() / int64(m.window.Seconds())
	key := fmt.Sprintf("rl:%s:%d", ip, windowID)

	n, err := m.client.Incr(ctx, key).Result()
	if err != nil {
		return 0, err
	}
	if n == 1 {
		m.client.Expire(ctx, key, m.window)
	}
	return n, nil
}

func (m *RateLimitMiddleware) retryAfter(ctx context.Context, ip string) int {
	key := "rl:penalty:" + ip
	n, err := m.client.Incr(ctx, key).Result()
	if err != nil {
		return 1
	}
	if n == 1 {
		m.client.Expire(ctx, key, penaltyTTL)
	}
	seconds := int(math.Log2(float64(n))) + 1
	if seconds > maxRetryAfter {
		seconds = maxRetryAfter
	}
	return seconds
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
