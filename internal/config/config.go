package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

// Config holds all configuration parameters for the application.
type Config struct {
	Port           string
	DatabaseURL    string
	JWTSecret      string
	JWTExpiryHours int
	AppEnv         string
	AdminEmail     string
	AdminPassword  string
}

// Load loads environment variables from .env (if present) and environment.
// Fails clearly if DATABASE_URL or JWT_SECRET is missing.
func Load() (*Config, error) {
	// Attempt to load .env file; ignore file not found error in case env is set directly
	_ = godotenv.Load()

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return nil, errors.New("missing required environment variable: DATABASE_URL")
	}

	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		return nil, errors.New("missing required environment variable: JWT_SECRET")
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	appEnv := os.Getenv("APP_ENV")
	if appEnv == "" {
		appEnv = "development"
	}

	jwtExpiryHours := 72
	if expiryStr := os.Getenv("JWT_EXPIRY_HOURS"); expiryStr != "" {
		if val, err := strconv.Atoi(expiryStr); err == nil && val > 0 {
			jwtExpiryHours = val
		} else {
			return nil, fmt.Errorf("invalid JWT_EXPIRY_HOURS: %s", expiryStr)
		}
	}

	adminEmail := os.Getenv("ADMIN_EMAIL")
	if adminEmail == "" {
		adminEmail = "admin@bidyapathsala.com"
	}

	adminPassword := os.Getenv("ADMIN_PASSWORD")
	if adminPassword == "" {
		adminPassword = "Admin123456!"
	}

	return &Config{
		Port:           port,
		DatabaseURL:    dbURL,
		JWTSecret:      jwtSecret,
		JWTExpiryHours: jwtExpiryHours,
		AppEnv:         appEnv,
		AdminEmail:     adminEmail,
		AdminPassword:  adminPassword,
	}, nil
}
