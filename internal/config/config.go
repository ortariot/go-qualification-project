package config

import (
"fmt"
"log"
"os"
"strconv"
)

type Config struct {
	ServerHost    string
	ServerPort    string
	DB            DBConfig
	JWT           JWTConfig
	EventLogPath  string
	MigrationsDir string
}

type DBConfig struct {
	Host     string
	Port     string
	User     string
	Password string
	Name     string
	SSLMode  string
}

func (c DBConfig) DSN() string {
	return fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
c.Host, c.Port, c.User, c.Password, c.Name, c.SSLMode)
}

type JWTConfig struct {
	Secret      string
	ExpiryHours int
}

func Load() *Config {
	cfg := &Config{
		ServerHost:    getenv("SERVER_HOST", "0.0.0.0"),
		ServerPort:    getenv("SERVER_PORT", "8080"),
		DB: DBConfig{
			Host:     getenv("DB_HOST", "localhost"),
			Port:     getenv("DB_PORT", "5433"),
			User:     getenv("DB_USER", "orbital"),
			Password: getenv("DB_PASSWORD", "orbital"),
			Name:     getenv("DB_NAME", "orbital"),
			SSLMode:  getenv("DB_SSLMODE", "disable"),
		},
		JWT: JWTConfig{
			Secret:      getenv("JWT_SECRET", ""),
			ExpiryHours: getenvInt("JWT_EXPIRY_HOURS", 24),
		},
		EventLogPath:  getenv("EVENT_LOG_PATH", "log.txt"),
		MigrationsDir: os.Getenv("MIGRATIONS_DIR"),
	}
	if cfg.JWT.Secret == "" {
		cfg.JWT.Secret = "insecure-dev-secret"
		log.Println("WARNING: JWT_SECRET is not set, using insecure development default")
	}
	return cfg
}

func getenv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

func getenvInt(key string, fallback int) int {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
		log.Printf("WARNING: invalid %s=%q, using %d", key, v, fallback)
	}
	return fallback
}
