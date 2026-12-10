//go:build integration

package smoke

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"testing"
	"time"
)

type loginResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
}

type dvrResponse struct {
	Data struct {
		ID uint64 `json:"id"`
	} `json:"data"`
}

type cameraResponse struct {
	Data struct {
		ID uint64 `json:"id"`
	} `json:"data"`
}

type batchOperationResponse struct {
	Results map[string]struct {
		Status  string `json:"status"`
		Message string `json:"message"`
	} `json:"results"`
}

func TestSmoke_DownloadTime_MaxRangeFromSystemConfig(t *testing.T) {
	baseURL := os.Getenv("VMS_GATEWAY_SMOKE_HTTP_BASE_URL")
	if baseURL == "" {
		baseURL = "http://127.0.0.1:8080"
	}

	hc := &http.Client{Timeout: 5 * time.Second}

	accessToken := login(t, hc, baseURL, "admin@vms.com", "password")

	dvrID := createDvr(t, hc, baseURL, accessToken)
	cameraID := createCamera(t, hc, baseURL, accessToken, dvrID)

	start := time.Date(2026, 2, 28, 10, 0, 0, 0, time.UTC)
	end := start.Add(2 * time.Minute)

	body := map[string]any{
		"cameras": []any{
			map[string]any{
				"camera_id":   cameraID,
				"start_time":  start.Format(time.RFC3339),
				"end_time":    end.Format(time.RFC3339),
			},
		},
	}

	resp := doJSON(t, hc, http.MethodPost, baseURL+fmt.Sprintf("/v1/vms/dvr/%d/download-time/start", dvrID), accessToken, body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status=%d, want %d", resp.StatusCode, http.StatusOK)
	}

	var out batchOperationResponse
	decodeJSON(t, resp, &out)

	key := strconv.FormatUint(cameraID, 10)
	item, ok := out.Results[key]
	if !ok {
		t.Fatalf("missing result for camera_id=%s", key)
	}
	if item.Status != "skipped" || item.Message != "time_range_too_large" {
		t.Fatalf("status=%q message=%q, want skipped/time_range_too_large", item.Status, item.Message)
	}
}

func login(t *testing.T, hc *http.Client, baseURL, username, password string) string {
	t.Helper()

	resp := doJSON(t, hc, http.MethodPost, baseURL+"/v1/auth/login", "", map[string]any{
		"username": username,
		"password": password,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login status=%d, want %d", resp.StatusCode, http.StatusOK)
	}

	var out loginResponse
	decodeJSON(t, resp, &out)
	if out.AccessToken == "" {
		t.Fatalf("missing access_token")
	}
	return out.AccessToken
}

func createDvr(t *testing.T, hc *http.Client, baseURL, accessToken string) uint64 {
	t.Helper()

	resp := doJSON(t, hc, http.MethodPost, baseURL+"/v1/database/dvrs", accessToken, map[string]any{
		"name":         "smoke-dvr",
		"ip_address":    "10.0.0.10",
		"port":         37777,
		"username":     "admin",
		"password":     "admin",
		"manufacturer": "dahua",
		"status":       "active",
		"max_channels": 32,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create dvr status=%d, want %d", resp.StatusCode, http.StatusCreated)
	}

	var out dvrResponse
	decodeJSON(t, resp, &out)
	if out.Data.ID == 0 {
		t.Fatalf("missing dvr id")
	}
	return out.Data.ID
}

func createCamera(t *testing.T, hc *http.Client, baseURL, accessToken string, dvrID uint64) uint64 {
	t.Helper()

	resp := doJSON(t, hc, http.MethodPost, baseURL+"/v1/database/cameras", accessToken, map[string]any{
		"dvr_id":          dvrID,
		"channel":         0,
		"name":            "smoke-cam",
		"stream_type":     "main",
		"status":          "active",
		"recording_enabled": true,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create camera status=%d, want %d", resp.StatusCode, http.StatusCreated)
	}

	var out cameraResponse
	decodeJSON(t, resp, &out)
	if out.Data.ID == 0 {
		t.Fatalf("missing camera id")
	}
	return out.Data.ID
}

func doJSON(t *testing.T, hc *http.Client, method, url, accessToken string, body any) *http.Response {
	t.Helper()

	b, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("json marshal: %v", err)
	}

	req, err := http.NewRequest(method, url, bytes.NewReader(b))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if accessToken != "" {
		req.Header.Set("Authorization", "Bearer "+accessToken)
	}

	resp, err := hc.Do(req)
	if err != nil {
		t.Fatalf("http do: %v", err)
	}
	return resp
}

func decodeJSON(t *testing.T, resp *http.Response, out any) {
	t.Helper()
	defer resp.Body.Close()

	dec := json.NewDecoder(resp.Body)
	if err := dec.Decode(out); err != nil {
		t.Fatalf("json decode: %v", err)
	}
}
