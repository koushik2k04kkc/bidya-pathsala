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

const VisitorTokenPrefix = "VPVIS1:"

var (
	ErrVisitorTokenInvalidPrefix = errors.New("invalid visitor pass token prefix")
	ErrVisitorTokenBadSignature  = errors.New("visitor token signature mismatch or tampered")
	ErrVisitorTokenInvalidPass   = errors.New("invalid pass ID in visitor token")
)

// DeriveVisitorHMACKey derives a domain-separated key from the shared QR secret
// using HMAC-SHA256(secret, "visitor") so student gate tokens never validate as visitor passes.
func DeriveVisitorHMACKey(baseSecret string) ([]byte, error) {
	if baseSecret == "" {
		return nil, ErrTokenSecretEmpty
	}
	h := hmac.New(sha256.New, []byte(baseSecret))
	h.Write([]byte("visitor"))
	return h.Sum(nil), nil
}

// GenerateVisitorToken creates a domain-separated HMAC-SHA256 visitor QR token:
// "VPVIS1:" + base64url("<passID>.<version>") + "." + base64url(sig)
func GenerateVisitorToken(passID uint, version int, baseSecret string) (string, error) {
	key, err := DeriveVisitorHMACKey(baseSecret)
	if err != nil {
		return "", err
	}
	if passID == 0 {
		return "", ErrVisitorTokenInvalidPass
	}
	if version <= 0 {
		return "", ErrTokenInvalidVersion
	}

	payload := fmt.Sprintf("%d.%d", passID, version)
	h := hmac.New(sha256.New, key)
	h.Write([]byte(payload))
	sig := h.Sum(nil)

	encPayload := base64.RawURLEncoding.EncodeToString([]byte(payload))
	encSig := base64.RawURLEncoding.EncodeToString(sig)
	token := fmt.Sprintf("%s%s.%s", VisitorTokenPrefix, encPayload, encSig)
	if len(token) > 200 {
		return "", ErrTokenTooLong
	}
	return token, nil
}

// VerifyVisitorToken verifies prefix "VPVIS1:", max 200 chars, constant-time HMAC signature,
// and returns (passID, version). Student QR tokens are always rejected cleanly.
func VerifyVisitorToken(token, baseSecret string) (uint, int, error) {
	key, err := DeriveVisitorHMACKey(baseSecret)
	if err != nil {
		return 0, 0, err
	}
	token = strings.TrimSpace(token)
	if len(token) == 0 {
		return 0, 0, ErrTokenEmpty
	}
	if len(token) > 200 {
		return 0, 0, ErrTokenTooLong
	}
	if !strings.HasPrefix(token, VisitorTokenPrefix) {
		return 0, 0, ErrVisitorTokenInvalidPrefix
	}

	body := strings.TrimPrefix(token, VisitorTokenPrefix)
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

	h := hmac.New(sha256.New, key)
	h.Write(payloadBytes)
	expectedSig := h.Sum(nil)
	if !hmac.Equal(sigBytes, expectedSig) {
		return 0, 0, ErrVisitorTokenBadSignature
	}

	pParts := strings.Split(string(payloadBytes), ".")
	if len(pParts) != 2 {
		return 0, 0, ErrTokenBadPayload
	}
	passID, err := strconv.ParseUint(pParts[0], 10, 32)
	if err != nil || passID == 0 {
		return 0, 0, ErrVisitorTokenInvalidPass
	}
	ver, err := strconv.Atoi(pParts[1])
	if err != nil || ver <= 0 {
		return 0, 0, ErrTokenInvalidVersion
	}

	return uint(passID), ver, nil
}
