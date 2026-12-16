package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/joho/godotenv"
	"github.com/redis/go-redis/v9"
	httpSwagger "github.com/swaggo/http-swagger/v2"

	_ "advanced-blog-management-system/docs"
	"advanced-blog-management-system/internal/config"
	"advanced-blog-management-system/internal/handler"
	"advanced-blog-management-system/internal/logger"
	"advanced-blog-management-system/internal/middleware"
	"advanced-blog-management-system/internal/repository"
	"advanced-blog-management-system/internal/service"
	"advanced-blog-management-system/pkg/auth"
	"advanced-blog-management-system/pkg/database"
)

const shutdownTimeout = 30 * time.Second

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("no .env file found, using environment variables")
	}
	cfg := config.Load()

	db, err := database.NewPostgresDB(cfg.DB.DSN())
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	log.Printf("connected to postgres %s:%s/%s", cfg.DB.Host, cfg.DB.Port, cfg.DB.Name)

	if err := database.Migrate(db, "migrations"); err != nil {
		log.Fatalf("migrate: %v", err)
	}

	jwtManager := auth.NewJWTManager(cfg.JWT.Secret, cfg.JWT.ExpiryHours)

	userRepo := repository.NewUserRepo(db)
	postRepo := repository.NewPostRepo(db)
	commentRepo := repository.NewCommentRepo(db)

	userService := service.NewUserService(userRepo, jwtManager)
	postService := service.NewPostService(postRepo, userRepo)
	commentService := service.NewCommentService(commentRepo, postRepo, userRepo)

	eventLogger, err := logger.NewEventLogger(cfg.EventLogPath)
	if err != nil {
		log.Fatalf("event logger: %v", err)
	}
	eventLogger.Start()

	authHandler := handler.NewAuthHandler(userService)
	postHandler := handler.NewPostHandler(postService, eventLogger)
	commentHandler := handler.NewCommentHandler(commentService, eventLogger)

	loggingMW := middleware.NewLoggingMiddleware(log.New(os.Stdout, "", log.LstdFlags))
	authMW := middleware.NewAuthMiddleware(jwtManager)

	redisClient := redis.NewClient(&redis.Options{Addr: cfg.RedisAddr})
	defer redisClient.Close()
	rateLimitMW := middleware.NewRateLimitMiddleware(redisClient, time.Minute, 100)

	router := setupRouter(authHandler, postHandler, commentHandler, loggingMW, authMW, rateLimitMW)

	server := &http.Server{
		Addr:         net.JoinHostPort(cfg.ServerHost, cfg.ServerPort),
		Handler:      router,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		log.Printf("server listening on %s", server.Addr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("listen: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	sig := <-quit
	log.Printf("received signal %v, shutting down...", sig)

	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		log.Printf("server shutdown: %v", err)
	}
	eventLogger.Stop()
	if err := db.Close(); err != nil {
		log.Printf("close database: %v", err)
	}
	log.Println("server stopped")
}

func setupRouter(
	authHandler *handler.AuthHandler,
	postHandler *handler.PostHandler,
	commentHandler *handler.CommentHandler,
	loggingMW *middleware.LoggingMiddleware,
	authMW *middleware.AuthMiddleware,
	rateLimitMW *middleware.RateLimitMiddleware,
) *chi.Mux {
	r := chi.NewRouter()
	r.Use(loggingMW.Recovery)
	r.Use(loggingMW.Logger)
	r.Use(loggingMW.CORS)
	r.Use(rateLimitMW.Middleware)

	r.Get("/swagger", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/swagger/index.html", http.StatusMovedPermanently)
	})
	r.Get("/swagger/*", httpSwagger.Handler(httpSwagger.PersistAuthorization(true)))

	registerRoutes := func(rt chi.Router) {
		rt.Get("/health", healthHandler)

		rt.Post("/register", authHandler.Register)
		rt.Post("/login", authHandler.Login)
		rt.Get("/posts", postHandler.GetAll)
		rt.Get("/posts/{id}", postHandler.GetByID)
		rt.Get("/posts/author/{authorID}", postHandler.GetByAuthor)
		rt.Get("/posts/{id}/comments", commentHandler.GetByPost)

		rt.Group(func(protected chi.Router) {
			protected.Use(middleware.ToMiddleware(authMW.RequireAuth))
			protected.Post("/posts", postHandler.Create)
			protected.Post("/posts/{id}/comments", commentHandler.Create)
			protected.Get("/profile", authHandler.GetProfile)
		})
	}

	registerRoutes(r)
	r.Route("/api", registerRoutes)
	return r
}

type healthResponse struct {
	Status string `json:"status"`
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	handler.WriteJSON(w, healthResponse{Status: "ok"}, http.StatusOK)
}
