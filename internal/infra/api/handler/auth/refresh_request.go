package auth

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
)

func readRefreshTokenRequest(r *http.Request, cookieName string) (refreshTokenRequestDTO, *middleware.HTTPError) {
	var req refreshTokenRequestDTO

	if r != nil && r.Body != nil {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			return refreshTokenRequestDTO{}, shared.InvalidJSONError()
		}
		if len(strings.TrimSpace(string(body))) > 0 {
			if err := json.Unmarshal(body, &req); err != nil {
				return refreshTokenRequestDTO{}, shared.InvalidJSONError()
			}
		}
	}

	if strings.TrimSpace(req.RefreshToken) == "" {
		req.RefreshToken = readCookieValue(r, cookieName)
	}
	req.Normalize()
	if httpErr := shared.ValidateStruct(&req); httpErr != nil {
		return refreshTokenRequestDTO{}, httpErr
	}

	return req, nil
}
