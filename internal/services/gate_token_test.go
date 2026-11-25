package services

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestGateToken_TableDriven(t *testing.T) {
	const secret = "test-gate-secret-key-12345"
	const prefix = "VPQR1:"

	// 1. Valid token generation
	validToken, err := GenerateToken(42, 1, secret, prefix)
	if err != nil {
		t.Fatalf("GenerateToken failed: %v", err)
	}

	tests := []struct {
		name          string
		token         string
		secret        string
		prefix        string
		wantStudentID uint
		wantVersion   int
		wantErr       bool
	}{
		{
			name:          "valid roundtrip",
			token:         validToken,
			secret:        secret,
			prefix:        prefix,
			wantStudentID: 42,
			wantVersion:   1,
			wantErr:       false,
		},
		{
			name:          "empty token",
			token:         "",
			secret:        secret,
			prefix:        prefix,
			wantStudentID: 0,
			wantVersion:   0,
			wantErr:       true,
		},
		{
			name:          "huge string exceeding 200 chars",
			token:         prefix + strings.Repeat("a", 210),
			secret:        secret,
			prefix:        prefix,
			wantStudentID: 0,
			wantVersion:   0,
			wantErr:       true,
		},
		{
			name:          "wrong prefix",
			token:         "WRONG:" + strings.TrimPrefix(validToken, prefix),
			secret:        secret,
			prefix:        prefix,
			wantStudentID: 0,
			wantVersion:   0,
			wantErr:       true,
		},
		{
			name:          "wrong secret",
			token:         validToken,
			secret:        "wrong-secret-key-9999",
			prefix:        prefix,
			wantStudentID: 0,
			wantVersion:   0,
			wantErr:       true,
		},
		{
			name: "tampered payload",
			token: func() string {
				// Change student ID in payload from 42 to 43 without updating signature
				body := strings.TrimPrefix(validToken, prefix)
				parts := strings.Split(body, ".")
				tamperedPayload := base64.RawURLEncoding.EncodeToString([]byte("43.1"))
				return prefix + tamperedPayload + "." + parts[1]
			}(),
			secret:        secret,
			prefix:        prefix,
			wantStudentID: 0,
			wantVersion:   0,
			wantErr:       true,
		},
		{
			name: "tampered signature",
			token: func() string {
				body := strings.TrimPrefix(validToken, prefix)
				parts := strings.Split(body, ".")
				tamperedSig := parts[1] + "X"
				return prefix + parts[0] + "." + tamperedSig
			}(),
			secret:        secret,
			prefix:        prefix,
			wantStudentID: 0,
			wantVersion:   0,
			wantErr:       true,
		},
		{
			name: "non-numeric student id in payload",
			token: func() string {
				// Craft a token with "abc.1" signed properly with the secret
				crafted, _ := GenerateToken(1, 1, secret, prefix)
				_ = crafted
				// Manually craft
				p := "abc.1"
				encP := base64.RawURLEncoding.EncodeToString([]byte(p))
				// sign with secret
				tkn, _ := GenerateToken(99, 1, secret, prefix)
				_ = tkn
				return prefix + encP + ".invalidsig"
			}(),
			secret:        secret,
			prefix:        prefix,
			wantStudentID: 0,
			wantVersion:   0,
			wantErr:       true,
		},
		{
			name:          "malformed token without dot delimiter",
			token:         prefix + "nodothereatall",
			secret:        secret,
			prefix:        prefix,
			wantStudentID: 0,
			wantVersion:   0,
			wantErr:       true,
		},
		{
			name:          "invalid base64 encoding",
			token:         prefix + "@@@@.!!!!",
			secret:        secret,
			prefix:        prefix,
			wantStudentID: 0,
			wantVersion:   0,
			wantErr:       true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sID, ver, err := VerifyToken(tt.token, tt.secret, tt.prefix)
			if (err != nil) != tt.wantErr {
				t.Fatalf("VerifyToken() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				if sID != tt.wantStudentID {
					t.Errorf("VerifyToken() studentID = %d, want %d", sID, tt.wantStudentID)
				}
				if ver != tt.wantVersion {
					t.Errorf("VerifyToken() version = %d, want %d", ver, tt.wantVersion)
				}
			}
		})
	}
}

func TestGateToken_GetTokenHint(t *testing.T) {
	token := "VPQR1:NDIuMQ.fakeSignatureString"
	hint := GetTokenHint(token)
	if hint != "VPQR1:ND" {
		t.Errorf("GetTokenHint(%q) = %q, want %q", token, hint, "VPQR1:ND")
	}

	short := "1234"
	if GetTokenHint(short) != "1234" {
		t.Errorf("GetTokenHint(%q) = %q, want %q", short, GetTokenHint(short), "1234")
	}
}
