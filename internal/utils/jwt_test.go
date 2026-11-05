package utils

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestJWTGenerateAndValidate(t *testing.T) {
	secret := "test-secret-key-1234567890123456"
	userID := uint(42)
	role := "admin"

	token, err := GenerateToken(userID, role, secret, 2)
	if err != nil {
		t.Fatalf("unexpected error generating token: %v", err)
	}
	if token == "" {
		t.Fatal("generated token is empty")
	}

	claims, err := ValidateToken(token, secret)
	if err != nil {
		t.Fatalf("unexpected error validating token: %v", err)
	}

	if claims.UserID != userID {
		t.Errorf("expected userID %d, got %d", userID, claims.UserID)
	}
	if claims.Role != role {
		t.Errorf("expected role %s, got %s", role, claims.Role)
	}
}

func TestJWTInvalidSecret(t *testing.T) {
	secret := "correct-secret"
	token, err := GenerateToken(1, "student", secret, 1)
	if err != nil {
		t.Fatalf("error generating token: %v", err)
	}

	_, err = ValidateToken(token, "wrong-secret")
	if err == nil {
		t.Fatal("expected error with wrong secret, got nil")
	}
}

func TestJWTExpired(t *testing.T) {
	secret := "test-secret"
	claims := JWTClaims{
		UserID: 1,
		Role:   "teacher",
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(-1 * time.Hour)), // Expired 1 hr ago
			IssuedAt:  jwt.NewNumericDate(time.Now().Add(-2 * time.Hour)),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signedToken, _ := token.SignedString([]byte(secret))

	_, err := ValidateToken(signedToken, secret)
	if err == nil {
		t.Fatal("expected validation error for expired token, got nil")
	}
}
