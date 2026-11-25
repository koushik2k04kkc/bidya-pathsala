package services

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

var (
	ErrTokenEmpty          = errors.New("token is empty")
	ErrTokenTooLong        = errors.New("token exceeds maximum allowed length (200 chars)")
	ErrTokenInvalidPrefix  = errors.New("invalid token prefix")
	ErrTokenMalformed      = errors.New("malformed token structure")
	ErrTokenBadBase64      = errors.New("invalid base64 encoding")
	ErrTokenBadSignature   = errors.New("token signature mismatch or tampered")
	ErrTokenBadPayload     = errors.New("malformed token payload")
	ErrTokenInvalidStudent = errors.New("invalid student ID in token payload")
	ErrTokenInvalidVersion = errors.New("invalid version in token payload")
	ErrTokenSecretEmpty    = errors.New("HMAC secret cannot be empty")
)

// GenerateToken creates an authenticated QR token for a student and card version.
// Format: QR_PREFIX + base64url(payload) + "." + base64url(HMAC-SHA256(payload, secret))
func GenerateToken(studentID uint, version int, secret, prefix string) (string, error) {
	if secret == "" {
		return "", ErrTokenSecretEmpty
	}
	if studentID == 0 {
		return "", errors.New("student ID must be greater than 0")
	}
	if version <= 0 {
		return "", errors.New("version must be at least 1")
	}
	if prefix == "" {
		prefix = DefaultQRPrefix
	}

	payload := fmt.Sprintf("%d.%d", studentID, version)
	h := hmac.New(sha256.New, []byte(secret))
	h.Write([]byte(payload))
	signature := h.Sum(nil)

	encodedPayload := base64.RawURLEncoding.EncodeToString([]byte(payload))
	encodedSig := base64.RawURLEncoding.EncodeToString(signature)

	token := fmt.Sprintf("%s%s.%s", prefix, encodedPayload, encodedSig)
	if len(token) > 200 {
		return "", ErrTokenTooLong
	}

	return token, nil
}

// VerifyToken validates the signature and format of a QR token, returning studentID and version.
func VerifyToken(token, secret, prefix string) (uint, int, error) {
	if secret == "" {
		return 0, 0, ErrTokenSecretEmpty
	}
	if len(token) == 0 {
		return 0, 0, ErrTokenEmpty
	}
	if len(token) > 200 {
		return 0, 0, ErrTokenTooLong
	}

	if prefix == "" {
		prefix = DefaultQRPrefix
	}
	if !strings.HasPrefix(token, prefix) {
		return 0, 0, ErrTokenInvalidPrefix
	}

	body := strings.TrimPrefix(token, prefix)
	parts := strings.Split(body, ".")
	if len(parts) != 2 {
		return 0, 0, ErrTokenMalformed
	}

	payloadBytes, err := decodeBase64URL(parts[0])
	if err != nil {
		return 0, 0, ErrTokenBadBase64
	}

	sigBytes, err := decodeBase64URL(parts[1])
	if err != nil {
		return 0, 0, ErrTokenBadBase64
	}

	// Constant-time signature verification
	h := hmac.New(sha256.New, []byte(secret))
	h.Write(payloadBytes)
	expectedSig := h.Sum(nil)

	if !hmac.Equal(sigBytes, expectedSig) {
		return 0, 0, ErrTokenBadSignature
	}

	// Parse payload "<studentID>.<version>"
	payloadStr := string(payloadBytes)
	pParts := strings.Split(payloadStr, ".")
	if len(pParts) != 2 {
		return 0, 0, ErrTokenBadPayload
	}

	sID, err := strconv.ParseUint(pParts[0], 10, 32)
	if err != nil || sID == 0 {
		return 0, 0, ErrTokenInvalidStudent
	}

	ver, err := strconv.Atoi(pParts[1])
	if err != nil || ver <= 0 {
		return 0, 0, ErrTokenInvalidVersion
	}

	return uint(sID), ver, nil
}

// GetTokenHint returns the first 8 characters of a token for safe audit logging.
func GetTokenHint(token string) string {
	token = strings.TrimSpace(token)
	if len(token) <= 8 {
		return token
	}
	return token[:8]
}

func decodeBase64URL(s string) ([]byte, error) {
	if b, err := base64.RawURLEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.URLEncoding.DecodeString(s)
}
