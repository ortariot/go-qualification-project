package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"advanced-blog-management-system/internal/config"
	"advanced-blog-management-system/internal/handler"
	"advanced-blog-management-system/internal/logger"
	"advanced-blog-management-system/internal/middleware"
	"advanced-blog-management-system/internal/repository"
	"advanced-blog-management-system/internal/service"
	"advanced-blog-management-system/pkg/auth"
	"advanced-blog-management-system/pkg/database"
)

func newTestAPI(t *testing.T) http.Handler {
	t.Helper()
	cfg := config.Load()

	db, err := database.NewPostgresDB(cfg.DB.DSN())
	if err != nil {
		t.Skipf("postgres unavailable, skipping e2e tests: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	if err := database.Migrate(db, "migrations"); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	jwtManager := auth.NewJWTManager(cfg.JWT.Secret, cfg.JWT.ExpiryHours)
	userRepo := repository.NewUserRepo(db)
	postRepo := repository.NewPostRepo(db)
	commentRepo := repository.NewCommentRepo(db)

	eventLogger, err := logger.NewEventLogger(t.TempDir() + "/events.log")
	if err != nil {
		t.Fatalf("event logger: %v", err)
	}
	eventLogger.Start()
	t.Cleanup(eventLogger.Stop)

	authHandler := handler.NewAuthHandler(service.NewUserService(userRepo, jwtManager))
	postHandler := handler.NewPostHandler(service.NewPostService(postRepo, userRepo), eventLogger)
	commentHandler := handler.NewCommentHandler(service.NewCommentService(commentRepo, postRepo, userRepo), eventLogger)

	loggingMW := middleware.NewLoggingMiddleware(log.New(io.Discard, "", 0))
	authMW := middleware.NewAuthMiddleware(jwtManager)

	redisClient := redis.NewClient(&redis.Options{Addr: "localhost:6379"})
	t.Cleanup(func() { redisClient.Close() })
	rateLimitMW := middleware.NewRateLimitMiddleware(redisClient, time.Minute, 1000)

	return setupRouter(authHandler, postHandler, commentHandler, loggingMW, authMW, rateLimitMW)
}

func doReq(r http.Handler, method, path, token string, body any) *httptest.ResponseRecorder {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, rd)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func decodeBody(t *testing.T, rec *httptest.ResponseRecorder, v any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
		t.Fatalf("decode response %q: %v", rec.Body.String(), err)
	}
}

func TestAPIEndpoints(t *testing.T) {
	r := newTestAPI(t)

	email := fmt.Sprintf("e2e_%d@example.com", time.Now().UnixNano())
	username := fmt.Sprintf("e2e_user_%d", time.Now().UnixNano())
	password := "password123"
	var token string

	t.Run("health", func(t *testing.T) {
		rec := doReq(r, "GET", "/health", "", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("health: got %d, want 200", rec.Code)
		}
	})

	t.Run("register", func(t *testing.T) {
		rec := doReq(r, "POST", "/register", "", map[string]string{
			"username": username, "email": email, "password": password,
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("register: got %d, want 201, body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("register duplicate", func(t *testing.T) {
		rec := doReq(r, "POST", "/register", "", map[string]string{
			"username": username, "email": email, "password": password,
		})
		if rec.Code != http.StatusConflict {
			t.Fatalf("duplicate register: got %d, want 409", rec.Code)
		}
	})

	t.Run("login wrong password", func(t *testing.T) {
		rec := doReq(r, "POST", "/login", "", map[string]string{
			"email": email, "password": "wrong",
		})
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("wrong password: got %d, want 401", rec.Code)
		}
	})

	t.Run("login", func(t *testing.T) {
		rec := doReq(r, "POST", "/login", "", map[string]string{
			"email": email, "password": password,
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("login: got %d, want 200", rec.Code)
		}
		var resp struct {
			Token string `json:"token"`
		}
		decodeBody(t, rec, &resp)
		if resp.Token == "" {
			t.Fatal("login: empty token")
		}
		token = resp.Token
	})

	t.Run("create post without token", func(t *testing.T) {
		rec := doReq(r, "POST", "/posts", "", map[string]string{
			"title": "x", "content": "y",
		})
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("unauthorized post: got %d, want 401", rec.Code)
		}
	})

	var postID int
	t.Run("create post", func(t *testing.T) {
		rec := doReq(r, "POST", "/posts", token, map[string]string{
			"title": "e2e post", "content": "e2e content",
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("create post: got %d, want 201, body=%s", rec.Code, rec.Body.String())
		}
		var resp struct {
			ID int `json:"id"`
		}
		decodeBody(t, rec, &resp)
		postID = resp.ID
	})

	t.Run("get post by id", func(t *testing.T) {
		rec := doReq(r, "GET", fmt.Sprintf("/posts/%d", postID), "", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("get post: got %d, want 200", rec.Code)
		}
	})

	t.Run("list posts", func(t *testing.T) {
		rec := doReq(r, "GET", "/posts?limit=10&offset=0", "", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("list posts: got %d, want 200", rec.Code)
		}
	})

	t.Run("create comment", func(t *testing.T) {
		rec := doReq(r, "POST", fmt.Sprintf("/posts/%d/comments", postID), token, map[string]string{
			"content": "e2e comment",
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("create comment: got %d, want 201, body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("list comments", func(t *testing.T) {
		rec := doReq(r, "GET", fmt.Sprintf("/posts/%d/comments", postID), "", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("list comments: got %d, want 200", rec.Code)
		}
	})

	t.Run("profile", func(t *testing.T) {
		rec := doReq(r, "GET", "/profile", token, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("profile: got %d, want 200", rec.Code)
		}
		var resp struct {
			Email string `json:"email"`
		}
		decodeBody(t, rec, &resp)
		if resp.Email != email {
			t.Fatalf("profile: email = %q, want %q", resp.Email, email)
		}
	})
}

func TestRateLimit(t *testing.T) {
	client := redis.NewClient(&redis.Options{Addr: "localhost:6379"})
	defer client.Close()
	if err := client.Ping(context.Background()).Err(); err != nil {
		t.Skipf("redis unavailable, skipping rate limit test: %v", err)
	}

	rl := middleware.NewRateLimitMiddleware(client, time.Minute, 2)
	h := rl.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	ip := fmt.Sprintf("198.51.100.%d", time.Now().UnixNano()%250+1)
	send := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = ip + ":1000"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	if send().Code != http.StatusNoContent || send().Code != http.StatusNoContent {
		t.Fatal("first two requests should pass")
	}
	rec := send()
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("third request: got %d, want 429", rec.Code)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("missing Retry-After header")
	}
}
