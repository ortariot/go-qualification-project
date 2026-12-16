// Command api — точка входа REST API блог-платформы.
package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/joho/godotenv"

	"advanced-blog-management-system/internal/config"
	"advanced-blog-management-system/internal/handler"
	"advanced-blog-management-system/internal/logger"
	"advanced-blog-management-system/internal/middleware"
	"advanced-blog-management-system/internal/repository"
	"advanced-blog-management-system/internal/service"
	"advanced-blog-management-system/pkg/auth"
	"advanced-blog-management-system/pkg/database"
)

// shutdownTimeout — максимальное время graceful shutdown сервера.
const shutdownTimeout = 30 * time.Second

func main() {
	// .env не критичен: переменные могут быть заданы в окружении (Docker, CI).
	if err := godotenv.Load(); err != nil {
		log.Println("no .env file found, using environment variables")
	}
	cfg := config.Load()

	migrationsDir := cfg.MigrationsDir
	if migrationsDir == "" {
		var err error
		migrationsDir, err = findMigrationsDir()
		if err != nil {
			log.Fatalf("migrations: %v", err)
		}
	}

	db, err := database.NewPostgresDB(cfg.DB.DSN())
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer db.Close()
	log.Printf("connected to postgres %s:%s/%s", cfg.DB.Host, cfg.DB.Port, cfg.DB.Name)

	if err := database.Migrate(db, migrationsDir); err != nil {
		log.Fatalf("migrate: %v", err)
	}

	// Dependency injection: репозитории -> сервисы -> хендлеры.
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

	router := setupRouter(authHandler, postHandler, commentHandler, loggingMW, authMW)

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

	// Ожидаем SIGINT/SIGTERM, затем аккуратно останавливаем сервер и воркеров.
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	sig := <-quit
	log.Printf("received signal %v, shutting down...", sig)

	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		log.Printf("server shutdown: %v", err)
	}
	eventLogger.Stop() // воркер сбрасывает накопившиеся события и завершается
	if err := db.Close(); err != nil {
		log.Printf("close database: %v", err)
	}
	log.Println("server stopped")
}

// setupRouter собирает маршруты. Эндпоинты регистрируются дважды:
// в корне (POST /register, ... — как в задании) и под префиксом /api
// (POST /api/register, ... — как в README шаблона).
func setupRouter(
	authHandler *handler.AuthHandler,
	postHandler *handler.PostHandler,
	commentHandler *handler.CommentHandler,
	loggingMW *middleware.LoggingMiddleware,
	authMW *middleware.AuthMiddleware,
) *chi.Mux {
	r := chi.NewRouter()
	r.Use(loggingMW.Recovery)
	r.Use(loggingMW.Logger)
	r.Use(loggingMW.CORS)

	registerRoutes := func(rt chi.Router) {
		rt.Get("/health", healthHandler)

		// Публичные эндпоинты.
		rt.Post("/register", authHandler.Register)
		rt.Post("/login", authHandler.Login)
		rt.Get("/posts", postHandler.GetAll)
		rt.Get("/posts/{id}", authMW.OptionalAuth(postHandler.GetByID))
		rt.Get("/posts/author/{authorID}", postHandler.GetByAuthor)
		rt.Get("/posts/{id}/comments", commentHandler.GetByPost)

		// Защищённые эндпоинты (требуют Authorization: Bearer <token>).
		rt.Group(func(protected chi.Router) {
			protected.Use(middleware.ToMiddleware(authMW.RequireAuth))
			protected.Post("/posts", postHandler.Create)
			protected.Post("/posts/{id}/comments", commentHandler.Create)
			protected.Get("/profile", authHandler.GetProfile)
		})
	}

	registerRoutes(r)               // корень: /register, /login, /posts, ...
	r.Route("/api", registerRoutes) // префикс: /api/register, /api/posts, ...
	return r
}

// healthHandler отвечает состоянием сервиса.
func healthHandler(w http.ResponseWriter, r *http.Request) {
	handler.WriteJSON(w, map[string]string{"status": "ok"}, http.StatusOK)
}

// findMigrationsDir ищет каталог migrations в текущей директории и выше
// (до двух уровней), чтобы работать и из корня проекта, и из Docker.
func findMigrationsDir() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for level := 0; level < 3; level++ {
		candidate := filepath.Join(dir, "migrations")
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate, nil
		}
		dir = filepath.Dir(dir)
	}
	return "", errors.New("migrations directory not found")
}
