package auth

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	openapi_types "github.com/oapi-codegen/runtime/types"

	authuc "github.com/macielcr7/vms-gateway/internal/application/usecase/auth"
	iamuser "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/user"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

type Handler struct {
	ctx *shared.Context
}

var logoutOriginProtection http.CrossOriginProtection

func New(ctx *shared.Context) Handler {
	return Handler{ctx: ctx}
}

type loginRequestDTO struct {
	Username string `json:"username" valid:"required"`
	Password string `json:"password" valid:"required"`
}

func (r *loginRequestDTO) Normalize() {
	r.Username = strings.TrimSpace(r.Username)
}

type clientCredentialsTokenRequestDTO struct {
	GrantType    string `json:"grant_type" valid:"required,in(client_credentials)"`
	ClientID     string `json:"client_id" valid:"required,stringlength(1|100)"`
	ClientSecret string `json:"client_secret" valid:"required"`
}

func (r *clientCredentialsTokenRequestDTO) Normalize() {
	r.GrantType = strings.ToLower(strings.TrimSpace(r.GrantType))
	r.ClientID = strings.TrimSpace(r.ClientID)
	r.ClientSecret = strings.TrimSpace(r.ClientSecret)
}

type refreshTokenRequestDTO struct {
	RefreshToken string `json:"refresh_token" valid:"required"`
}

func (r *refreshTokenRequestDTO) Normalize() {
	r.RefreshToken = strings.TrimSpace(r.RefreshToken)
}

type changeOwnPasswordRequestDTO struct {
	Password string `json:"password" valid:"required"`
}

func (h Handler) PostV1AuthLogin(c *gin.Context) {
	h.ctx.ServePublicNoRateLimitJSON(c, "auth.login", func(r *http.Request) (int, any, *middleware.HTTPError) {
		var req loginRequestDTO
		if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
			return 0, nil, httpErr
		}
		req.Normalize()
		if httpErr := shared.ValidateStruct(&req); httpErr != nil {
			return 0, nil, httpErr
		}

		now := time.Now().UTC()
		if !h.ctx.Mw.AllowAuthOperation("login", middleware.AuthLoginRateLimitKey(req.Username, middleware.ClientIP(r)), now) {
			return 0, nil, rateLimitedHTTPError()
		}

		res, err := h.ctx.Deps.AuthUC.Login(
			r.Context(),
			middleware.RequestContext(r),
			req.Username,
			req.Password,
			middleware.ClientIP(r),
			r.UserAgent(),
			now,
		)
		if err != nil {
			if lockedErr, ok := loginLockedError(err); ok {
				retryAfterSeconds := int(lockedErr.RetryAfter.Round(time.Second) / time.Second)
				if retryAfterSeconds <= 0 {
					retryAfterSeconds = 1
				}
				return 0, nil, &middleware.HTTPError{
					Status:  http.StatusTooManyRequests,
					Code:    "auth_locked",
					Message: "login temporarily locked",
					Details: []any{map[string]any{"retry_after_seconds": retryAfterSeconds}},
					Headers: map[string]string{"Retry-After": strconv.Itoa(retryAfterSeconds)},
				}
			}
			return 0, nil, middleware.MapError(err)
		}

		writeAuthCookies(c.Writer, h.ctx.Cfg, res.AccessToken, res.RefreshToken)

		return http.StatusOK, openapi.LoginResponse{
			AccessToken:  res.AccessToken,
			RefreshToken: res.RefreshToken,
			TokenType:    res.TokenType,
			ExpiresIn:    h.ctx.Cfg.AccessTokenTTLSeconds,
		}, nil
	})
}

func (h Handler) PostV1AuthToken(c *gin.Context) {
	h.ctx.ServePublicNoRateLimitJSON(c, "auth.token", func(r *http.Request) (int, any, *middleware.HTTPError) {
		req, httpErr := readClientCredentialsTokenRequest(r)
		if httpErr != nil {
			return 0, nil, httpErr
		}

		now := time.Now().UTC()
		if !h.ctx.Mw.AllowAuthOperation("token", middleware.AuthLoginRateLimitKey(req.ClientID, middleware.ClientIP(r)), now) {
			return 0, nil, rateLimitedHTTPError()
		}

		res, err := h.ctx.Deps.AuthUC.ClientCredentials(
			r.Context(),
			middleware.RequestContext(r),
			req.ClientID,
			req.ClientSecret,
			middleware.ClientIP(r),
			r.UserAgent(),
			now,
		)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		return http.StatusOK, openapi.ClientCredentialsTokenResponse{
			AccessToken: res.AccessToken,
			TokenType:   res.TokenType,
			ExpiresIn:   h.ctx.Cfg.AccessTokenTTLSeconds,
		}, nil
	})
}

func (h Handler) PostV1AuthLogout(c *gin.Context) {
	refreshToken := readCookieValue(c.Request, h.ctx.Cfg.AuthRefreshCookieName)
	accessCookie := readCookieValue(c.Request, h.ctx.Cfg.AuthAccessCookieName)
	if refreshToken != "" || accessCookie != "" {
		if err := logoutOriginProtection.Check(c.Request); err != nil {
			middleware.WriteError(c.Writer, http.StatusForbidden, "forbidden", "cross-origin logout", nil)
			return
		}
	}

	logoutWithAccess := func(r *http.Request) (int, any, *middleware.HTTPError) {
		if middleware.UserID(r) == 0 {
			return 0, nil, &middleware.HTTPError{Status: http.StatusUnauthorized, Code: "unauthorized", Message: "missing user"}
		}
		if err := h.ctx.Deps.AuthUC.Logout(r.Context(), middleware.RequestContext(r), middleware.UserID(r), middleware.SessionID(r)); err != nil {
			return 0, nil, middleware.MapError(err)
		}
		clearAuthCookies(c.Writer, h.ctx.Cfg)
		return http.StatusNoContent, nil, nil
	}
	const route = "auth.logout"
	authorization := strings.ToLower(strings.TrimSpace(c.Request.Header.Get("Authorization")))
	if refreshToken == "" || strings.HasPrefix(authorization, "bearer ") {
		h.ctx.ServeAuthJSON(c, route, "", logoutWithAccess)
		return
	}

	h.ctx.ServeAuthJSONWithFallback(c, route, "", logoutWithAccess, func(r *http.Request) (int, any, *middleware.HTTPError) {
		now := time.Now().UTC()
		if !h.ctx.Mw.AllowAuthOperation("logout", middleware.AuthRefreshRateLimitKey(refreshToken, middleware.ClientIP(r)), now) {
			return 0, nil, rateLimitedHTTPError()
		}
		if err := h.ctx.Deps.AuthUC.LogoutByRefreshToken(r.Context(), middleware.RequestContext(r), refreshToken, now); err != nil {
			return 0, nil, middleware.MapError(err)
		}
		clearAuthCookies(c.Writer, h.ctx.Cfg)
		return http.StatusNoContent, nil, nil
	})
}

func (h Handler) GetV1AuthMe(c *gin.Context) {
	h.ctx.ServeAuthJSON(c, "auth.me.get", "", func(r *http.Request) (int, any, *middleware.HTTPError) {
		userID := middleware.UserID(r)
		if userID == 0 {
			return 0, nil, &middleware.HTTPError{Status: http.StatusUnauthorized, Code: "unauthorized", Message: "missing user"}
		}

		found, err := h.ctx.Deps.IamUC.GetOwnUser(r.Context(), middleware.RequestContext(r), userID)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		var permissions []string
		if !found.ForcePasswordChange {
			permissions, err = h.ctx.Deps.IamUC.ListEffectivePermissions(r.Context(), middleware.RequestContext(r), found.RoleID)
			if err != nil {
				return 0, nil, middleware.MapError(err)
			}
		}

		c.Header("Cache-Control", "no-store")
		c.Header("X-VMS-Session-Id", strconv.FormatUint(middleware.SessionID(r), 10))
		return http.StatusOK, openapi.UserResponse{Data: toOpenAPIUser(found, permissions...)}, nil
	})
}

func (h Handler) PatchV1AuthMePassword(c *gin.Context) {
	h.ctx.ServeAuthJSON(c, "auth.me.password.change", "", func(r *http.Request) (int, any, *middleware.HTTPError) {
		userID := middleware.UserID(r)
		if userID == 0 {
			return 0, nil, &middleware.HTTPError{Status: http.StatusUnauthorized, Code: "unauthorized", Message: "missing user"}
		}

		var req changeOwnPasswordRequestDTO
		if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
			return 0, nil, httpErr
		}
		if httpErr := shared.ValidateStruct(&req); httpErr != nil {
			return 0, nil, httpErr
		}

		updated, err := h.ctx.Deps.IamUC.UpdateOwnPassword(r.Context(), middleware.RequestContext(r), userID, middleware.SessionID(r), req.Password)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		// The password update revokes every session in the same transaction.
		clearAuthCookies(c.Writer, h.ctx.Cfg)
		c.Header("Cache-Control", "no-store")
		return http.StatusOK, openapi.UserResponse{Data: toOpenAPIUser(updated)}, nil
	})
}

func (h Handler) PostV1AuthRefresh(c *gin.Context) {
	h.ctx.ServePublicNoRateLimitJSON(c, "auth.refresh", func(r *http.Request) (int, any, *middleware.HTTPError) {
		req, httpErr := readRefreshTokenRequest(r, h.ctx.Cfg.AuthRefreshCookieName)
		if httpErr != nil {
			return 0, nil, httpErr
		}

		now := time.Now().UTC()
		if !h.ctx.Mw.AllowAuthOperation("refresh", middleware.AuthRefreshRateLimitKey(req.RefreshToken, middleware.ClientIP(r)), now) {
			return 0, nil, rateLimitedHTTPError()
		}

		res, err := h.ctx.Deps.AuthUC.Refresh(r.Context(), middleware.RequestContext(r), req.RefreshToken, now)
		if errors.Is(err, authuc.ErrPasswordChangeRequired) {
			return 0, nil, &middleware.HTTPError{Status: http.StatusForbidden, Code: "password_change_required", Message: "password change required"}
		}
		if errors.Is(err, authuc.ErrRefreshNotCurrent) {
			return 0, nil, &middleware.HTTPError{Status: http.StatusConflict, Code: "refresh_not_current", Message: "refresh token is no longer current"}
		}
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		writeAuthCookies(c.Writer, h.ctx.Cfg, res.AccessToken, res.RefreshToken)

		return http.StatusOK, openapi.LoginResponse{
			AccessToken:  res.AccessToken,
			RefreshToken: res.RefreshToken,
			TokenType:    res.TokenType,
			ExpiresIn:    h.ctx.Cfg.AccessTokenTTLSeconds,
		}, nil
	})
}

func rateLimitedHTTPError() *middleware.HTTPError {
	return &middleware.HTTPError{
		Status:  http.StatusTooManyRequests,
		Code:    "rate_limited",
		Message: "too many requests",
	}
}

func readClientCredentialsTokenRequest(r *http.Request) (clientCredentialsTokenRequestDTO, *middleware.HTTPError) {
	var req clientCredentialsTokenRequestDTO

	contentType := strings.ToLower(strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0]))
	switch contentType {
	case "", "application/x-www-form-urlencoded":
		if err := r.ParseForm(); err != nil {
			return clientCredentialsTokenRequestDTO{}, &middleware.HTTPError{
				Status:  http.StatusBadRequest,
				Code:    "bad_request",
				Message: "invalid form body",
			}
		}
		req.GrantType = r.PostFormValue("grant_type")
		req.ClientID = r.PostFormValue("client_id")
		req.ClientSecret = r.PostFormValue("client_secret")
	case "application/json":
		if httpErr := shared.DecodeJSON(r.Body, &req); httpErr != nil {
			return clientCredentialsTokenRequestDTO{}, httpErr
		}
	default:
		return clientCredentialsTokenRequestDTO{}, &middleware.HTTPError{
			Status:  http.StatusBadRequest,
			Code:    "bad_request",
			Message: "unsupported content type",
		}
	}

	req.Normalize()
	if httpErr := shared.ValidateStruct(&req); httpErr != nil {
		return clientCredentialsTokenRequestDTO{}, httpErr
	}
	return req, nil
}

func loginLockedError(err error) (authuc.LoginLockedError, bool) {
	var lockedErr authuc.LoginLockedError
	if !errors.As(err, &lockedErr) {
		return authuc.LoginLockedError{}, false
	}
	return lockedErr, true
}

func toOpenAPIUser(u iamuser.User, permissions ...string) openapi.User {
	out := openapi.User{
		Id:       int64(u.ID),
		Username: u.Username,
		Email:    openapi_types.Email(u.Email),
		FullName: u.FullName,
		RoleId:   int64(u.RoleID),
		Status:   openapi.UserStatus(u.Status),
	}
	if u.CondominiumID != 0 {
		value := int64(u.CondominiumID)
		out.CondominiumId = &value
	}
	out.Department = shared.StringPtrIfNonEmpty(u.Department)
	out.Phone = shared.StringPtrIfNonEmpty(u.Phone)
	out.AvatarUrl = shared.StringPtrIfNonEmpty(u.AvatarURL)
	out.ForcePasswordChange = shared.BoolPtrIfTrue(u.ForcePasswordChange)
	out.LastLogin = shared.TimePtrIfNonZero(u.LastLogin)
	out.PasswordChangedAt = shared.TimePtrIfNonZero(u.PasswordChangedAt)
	out.CreatedAt = shared.TimePtrIfNonZero(u.CreatedAt)
	out.UpdatedAt = shared.TimePtrIfNonZero(u.UpdatedAt)
	if len(permissions) > 0 {
		out.Permissions = &permissions
	}
	return out
}
