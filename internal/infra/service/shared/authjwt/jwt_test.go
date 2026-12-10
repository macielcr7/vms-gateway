package authjwt

import (
	"testing"
	"time"
)

func TestSignAndVerifyHS256(t *testing.T) {
	secret := []byte("test-secret")
	now := time.Unix(1000, 0).UTC()

	token, claims, err := SignHS256(secret, 77, 123, 9, 15*time.Minute, now)
	if err != nil {
		t.Fatalf("SignHS256 err=%v", err)
	}
	if token == "" {
		t.Fatalf("expected token")
	}
	if claims.SessionID != 77 || claims.UserID != 123 || claims.RoleID != 9 {
		t.Fatalf("unexpected claims")
	}

	got, err := VerifyHS256(secret, token, now.Add(1*time.Second))
	if err != nil {
		t.Fatalf("VerifyHS256 err=%v", err)
	}
	if got.SessionID != 77 || got.UserID != 123 || got.RoleID != 9 {
		t.Fatalf("unexpected verified claims")
	}
}

func TestVerifyExpired(t *testing.T) {
	secret := []byte("test-secret")
	now := time.Unix(1000, 0).UTC()
	token, _, err := SignHS256(secret, 5, 1, 1, 1*time.Second, now)
	if err != nil {
		t.Fatalf("SignHS256 err=%v", err)
	}
	_, err = VerifyHS256(secret, token, now.Add(2*time.Second))
	if err != ErrExpiredToken {
		t.Fatalf("expected ErrExpiredToken, got %v", err)
	}
}

func TestRefreshTokenHashing(t *testing.T) {
	tok, hash, err := GenerateRefreshToken()
	if err != nil {
		t.Fatalf("GenerateRefreshToken err=%v", err)
	}
	if tok == "" || hash == "" {
		t.Fatalf("expected token and hash")
	}
	if len(hash) != 64 {
		t.Fatalf("expected sha256 hex")
	}
}

func TestHS256ServiceVerifyAccessTokenAcceptsPreviousSecretWithinWindow(t *testing.T) {
	now := time.Unix(1000, 0).UTC()
	oldSecret := []byte("old-secret")
	token, _, err := SignHS256(oldSecret, 99, 42, 7, 15*time.Minute, now)
	if err != nil {
		t.Fatalf("SignHS256 err=%v", err)
	}

	svc := HS256Service{
		Secret:              []byte("new-secret"),
		PreviousSecret:      oldSecret,
		PreviousAcceptUntil: now.Add(10 * time.Minute),
	}

	got, err := svc.VerifyAccessToken(token, now.Add(1*time.Minute))
	if err != nil {
		t.Fatalf("VerifyAccessToken err=%v", err)
	}
	if got.SessionID != 99 || got.UserID != 42 || got.RoleID != 7 {
		t.Fatalf("unexpected claims: %+v", got)
	}
}

func TestHS256ServiceVerifyAccessTokenRejectsPreviousSecretAfterWindow(t *testing.T) {
	now := time.Unix(1000, 0).UTC()
	oldSecret := []byte("old-secret")
	token, _, err := SignHS256(oldSecret, 99, 42, 7, 15*time.Minute, now)
	if err != nil {
		t.Fatalf("SignHS256 err=%v", err)
	}

	svc := HS256Service{
		Secret:              []byte("new-secret"),
		PreviousSecret:      oldSecret,
		PreviousAcceptUntil: now.Add(1 * time.Minute),
	}

	_, err = svc.VerifyAccessToken(token, now.Add(2*time.Minute))
	if err != ErrInvalidToken {
		t.Fatalf("expected ErrInvalidToken, got %v", err)
	}
}
