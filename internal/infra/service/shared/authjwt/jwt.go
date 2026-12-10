package authjwt

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/session"
)

var (
	ErrInvalidToken = errors.New("invalid_token")
	ErrExpiredToken = errors.New("expired_token")
)

type Claims struct {
	SessionID uint64
	UserID    uint64
	RoleID    uint64
	JTI       string
	IAT       int64
	EXP       int64
}

type jwtHeader struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
}

type jwtPayload struct {
	SessionID uint64 `json:"sid,omitempty"`
	Sub       string `json:"sub"`
	RoleID    uint64 `json:"role_id"`
	IAT       int64  `json:"iat"`
	EXP       int64  `json:"exp"`
	JTI       string `json:"jti,omitempty"`
}

func SignHS256(secret []byte, sessionID, userID, roleID uint64, ttl time.Duration, now time.Time) (string, Claims, error) {
	jti, err := randomToken(16)
	if err != nil {
		return "", Claims{}, err
	}

	h := jwtHeader{Alg: "HS256", Typ: "JWT"}
	hb, err := json.Marshal(h)
	if err != nil {
		return "", Claims{}, err
	}

	iat := now.Unix()
	exp := now.Add(ttl).Unix()
	p := jwtPayload{
		SessionID: sessionID,
		Sub:       fmt.Sprintf("%d", userID),
		RoleID:    roleID,
		IAT:       iat,
		EXP:       exp,
		JTI:       jti,
	}
	pb, err := json.Marshal(p)
	if err != nil {
		return "", Claims{}, err
	}

	enc := base64.RawURLEncoding
	h64 := enc.EncodeToString(hb)
	p64 := enc.EncodeToString(pb)
	signingInput := h64 + "." + p64
	sig := hmacSHA256(secret, []byte(signingInput))
	s64 := enc.EncodeToString(sig)

	return signingInput + "." + s64, Claims{
		SessionID: sessionID,
		UserID:    userID,
		RoleID:    roleID,
		JTI:       jti,
		IAT:       iat,
		EXP:       exp,
	}, nil
}

func VerifyHS256(secret []byte, token string, now time.Time) (Claims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return Claims{}, ErrInvalidToken
	}
	enc := base64.RawURLEncoding

	hb, err := enc.DecodeString(parts[0])
	if err != nil {
		return Claims{}, ErrInvalidToken
	}
	var h jwtHeader
	if err := json.Unmarshal(hb, &h); err != nil {
		return Claims{}, ErrInvalidToken
	}
	if h.Alg != "HS256" {
		return Claims{}, ErrInvalidToken
	}

	pb, err := enc.DecodeString(parts[1])
	if err != nil {
		return Claims{}, ErrInvalidToken
	}
	var p jwtPayload
	if err := json.Unmarshal(pb, &p); err != nil {
		return Claims{}, ErrInvalidToken
	}

	sig, err := enc.DecodeString(parts[2])
	if err != nil {
		return Claims{}, ErrInvalidToken
	}
	expected := hmacSHA256(secret, []byte(parts[0]+"."+parts[1]))
	if !hmac.Equal(sig, expected) {
		return Claims{}, ErrInvalidToken
	}

	if p.EXP == 0 || now.Unix() > p.EXP {
		return Claims{}, ErrExpiredToken
	}

	var userID uint64
	if _, err := fmt.Sscanf(p.Sub, "%d", &userID); err != nil {
		return Claims{}, ErrInvalidToken
	}

	return Claims{
		SessionID: p.SessionID,
		UserID:    userID,
		RoleID:    p.RoleID,
		JTI:       p.JTI,
		IAT:       p.IAT,
		EXP:       p.EXP,
	}, nil
}

func GenerateRefreshToken() (token string, tokenHashHex string, err error) {
	tok, err := randomToken(32)
	if err != nil {
		return "", "", err
	}
	sum := sha256.Sum256([]byte(tok))
	return tok, hex.EncodeToString(sum[:]), nil
}

func randomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func hmacSHA256(secret, data []byte) []byte {
	h := hmac.New(sha256.New, secret)
	_, _ = h.Write(data)
	return h.Sum(nil)
}

type HS256Service struct {
	Secret              []byte
	PreviousSecret      []byte
	PreviousAcceptUntil time.Time
}

func (s HS256Service) SignAccessToken(sessionID, userID, roleID uint64, ttl time.Duration, now time.Time) (string, time.Time, error) {
	tok, claims, err := SignHS256(s.Secret, sessionID, userID, roleID, ttl, now)
	if err != nil {
		return "", time.Time{}, err
	}
	return tok, time.Unix(claims.EXP, 0).UTC(), nil
}

func (s HS256Service) VerifyAccessToken(token string, now time.Time) (session.Session, error) {
	claims, err := VerifyHS256(s.Secret, token, now)
	if err != nil && err == ErrInvalidToken && s.shouldTryPrevious(now) {
		claims, err = VerifyHS256(s.PreviousSecret, token, now)
	}
	if err != nil {
		return session.Session{}, err
	}
	return session.Session{
		SessionID: claims.SessionID,
		UserID:    claims.UserID,
		RoleID:    claims.RoleID,
		ExpiresAt: time.Unix(claims.EXP, 0).UTC(),
	}, nil
}

func (s HS256Service) shouldTryPrevious(now time.Time) bool {
	if len(s.PreviousSecret) == 0 {
		return false
	}
	if hmac.Equal(s.Secret, s.PreviousSecret) {
		return false
	}
	if s.PreviousAcceptUntil.IsZero() {
		return false
	}
	return !now.UTC().After(s.PreviousAcceptUntil.UTC())
}
