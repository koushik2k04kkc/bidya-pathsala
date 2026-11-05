package config

import (
	"os"
	"testing"
)

func TestConfigLoadValidation(t *testing.T) {
	// Clear env vars
	os.Unsetenv("DATABASE_URL")
	os.Unsetenv("JWT_SECRET")

	// Missing DATABASE_URL
	_, err := Load()
	if err == nil {
		t.Fatal("expected error when DATABASE_URL is missing, got nil")
	}

	// Set DATABASE_URL only
	os.Setenv("DATABASE_URL", "postgres://localhost:5432/testdb")
	_, err = Load()
	if err == nil {
		t.Fatal("expected error when JWT_SECRET is missing, got nil")
	}

	// Set JWT_SECRET
	os.Setenv("JWT_SECRET", "mytestsecret")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.Port != "8080" {
		t.Errorf("expected default Port 8080, got %s", cfg.Port)
	}
	if cfg.JWTExpiryHours != 72 {
		t.Errorf("expected default JWTExpiryHours 72, got %d", cfg.JWTExpiryHours)
	}
	if cfg.AppEnv != "development" {
		t.Errorf("expected default AppEnv development, got %s", cfg.AppEnv)
	}
}
