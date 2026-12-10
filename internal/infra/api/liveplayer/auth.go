package liveplayer

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"strings"
)

const (
	DefaultMode = "rtc"
	MjpegMode   = "mjpeg"
)

func NormalizeMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "mse":
		return "mse"
	case MjpegMode:
		return MjpegMode
	case "webrtc":
		return "webrtc"
	default:
		return DefaultMode
	}
}

func BuildPlayerURLSignature(secret string, sessionID uint64, expiresUnix int64) string {
	return sign(secret, fmt.Sprintf("%d:%d", sessionID, expiresUnix))
}

func VerifyPlayerURLSignature(secret string, sessionID uint64, expiresUnix int64, signature string) bool {
	if sessionID == 0 || expiresUnix <= 0 || strings.TrimSpace(signature) == "" {
		return false
	}
	expected := BuildPlayerURLSignature(secret, sessionID, expiresUnix)
	return subtle.ConstantTimeCompare([]byte(expected), []byte(strings.TrimSpace(signature))) == 1
}

func BuildGo2RTCAccessToken(secret string, sessionID uint64, streamID string, expiresUnix int64) string {
	return sign(secret, fmt.Sprintf("%d:%s:%d", sessionID, strings.TrimSpace(streamID), expiresUnix))
}

func VerifyGo2RTCAccessToken(secret string, sessionID uint64, streamID string, expiresUnix int64, token string) bool {
	if sessionID == 0 || expiresUnix <= 0 || strings.TrimSpace(streamID) == "" || strings.TrimSpace(token) == "" {
		return false
	}
	expected := BuildGo2RTCAccessToken(secret, sessionID, streamID, expiresUnix)
	return subtle.ConstantTimeCompare([]byte(expected), []byte(strings.TrimSpace(token))) == 1
}

func sign(secret string, payload string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(payload))
	return hex.EncodeToString(mac.Sum(nil))
}
