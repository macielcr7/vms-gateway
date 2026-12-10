package liveplayer

import "testing"

func TestPlayerURLSignature_RoundTrip(t *testing.T) {
	secret := "secret-1"
	signature := BuildPlayerURLSignature(secret, 55, 1710000000)

	if !VerifyPlayerURLSignature(secret, 55, 1710000000, signature) {
		t.Fatalf("expected signature to verify")
	}
	if VerifyPlayerURLSignature(secret, 55, 1710000001, signature) {
		t.Fatalf("expected signature to fail when payload changes")
	}
}

func TestGo2RTCAccessToken_RoundTrip(t *testing.T) {
	secret := "secret-2"
	token := BuildGo2RTCAccessToken(secret, 55, "camera-1", 1710000000)

	if !VerifyGo2RTCAccessToken(secret, 55, "camera-1", 1710000000, token) {
		t.Fatalf("expected token to verify")
	}
	if VerifyGo2RTCAccessToken(secret, 55, "camera-2", 1710000000, token) {
		t.Fatalf("expected token to fail when stream changes")
	}
}

func TestNormalizeMode(t *testing.T) {
	if got := NormalizeMode("MSE"); got != "mse" {
		t.Fatalf("got=%q", got)
	}
	if got := NormalizeMode("MJPEG"); got != MjpegMode {
		t.Fatalf("got=%q", got)
	}
	if got := NormalizeMode("unknown"); got != DefaultMode {
		t.Fatalf("got=%q", got)
	}
}
