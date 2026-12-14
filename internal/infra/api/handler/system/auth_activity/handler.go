package authactivity

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	activitylogrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/auth/activity_log"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

type Handler struct {
	ctx *shared.Context
}

func New(ctx *shared.Context) Handler {
	return Handler{ctx: ctx}
}

func (h Handler) GetV1SystemAuthActivity(c *gin.Context, params openapi.GetV1SystemAuthActivityParams) {
	h.ctx.ServeAuthJSON(c, "system.auth_activity.list", "auth_activity.read", func(r *http.Request) (int, any, *middleware.HTTPError) {
		p, httpErr := shared.PaginationFromParams(params.Page, params.PerPage, nil, nil, nil)
		if httpErr != nil {
			return 0, nil, httpErr
		}

		filter := activitylogrepo.ListFilter{}
		if params.UserId != nil {
			if httpErr := shared.ValidateStruct(struct {
				UserID int64 `json:"user_id" valid:"required~must be greater than 0,positive"`
			}{UserID: *params.UserId}); httpErr != nil {
				return 0, nil, httpErr
			}
			filter.UserID = uint64(*params.UserId)
		}
		if params.Action != nil {
			filter.Action = strings.TrimSpace(*params.Action)
		}

		items, meta, err := h.ctx.Deps.AuthUC.ListActivityLogs(r.Context(), middleware.RequestContext(r), filter, p)
		if err != nil {
			return 0, nil, middleware.MapError(err)
		}

		out := make([]openapi.AuthActivityLog, 0, len(items))
		for _, item := range items {
			out = append(out, toOpenAPIAuthActivityLog(item))
		}

		return http.StatusOK, openapi.AuthActivityLogListResponse{
			Items: out,
			Meta: openapi.PaginationMeta{
				Page:    int(meta.Page),
				PerPage: int(meta.PerPage),
				Total:   int(meta.Total),
			},
		}, nil
	})
}

func (h Handler) GetV1SystemAuthActivityExport(c *gin.Context, params openapi.GetV1SystemAuthActivityExportParams) {
	handler := h.ctx.Mw.WrapAuth("system.auth_activity.export", "auth_activity.read", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		filter := activitylogrepo.ListFilter{}
		if params.UserId != nil {
			if httpErr := shared.ValidateStruct(struct {
				UserID int64 `json:"user_id" valid:"required~must be greater than 0,positive"`
			}{UserID: *params.UserId}); httpErr != nil {
				middleware.WriteError(w, httpErr.Status, httpErr.Code, httpErr.Message, httpErr.Details)
				return
			}
			filter.UserID = uint64(*params.UserId)
		}
		if params.Action != nil {
			filter.Action = strings.TrimSpace(*params.Action)
		}

		file, err := os.CreateTemp("", "vms-auth-activity-*.csv")
		if err != nil {
			httpErr := middleware.MapError(err)
			middleware.WriteError(w, httpErr.Status, httpErr.Code, httpErr.Message, httpErr.Details)
			return
		}
		defer os.Remove(file.Name())
		defer file.Close()

		size, err := h.ctx.Deps.AuthUC.WriteActivityLogsCSV(r.Context(), middleware.RequestContext(r), filter, file)
		if err != nil {
			httpErr := middleware.MapError(err)
			middleware.WriteError(w, httpErr.Status, httpErr.Code, httpErr.Message, httpErr.Details)
			return
		}

		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", buildAuthActivityExportFilename(filter)))
		w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
		w.WriteHeader(http.StatusOK)
		_, _ = io.Copy(w, io.NewSectionReader(file, 0, size))
	}))
	handler.ServeHTTP(c.Writer, c.Request)
}

func buildAuthActivityExportFilename(filter activitylogrepo.ListFilter) string {
	scope := "all"
	if filter.UserID != 0 {
		scope = fmt.Sprintf("user-%d", filter.UserID)
	}
	if action := strings.TrimSpace(filter.Action); action != "" {
		action = strings.NewReplacer(".", "-", " ", "-", "/", "-").Replace(action)
		scope = scope + "-" + action
	}
	return fmt.Sprintf("auth-activity-%s-%s.csv", scope, time.Now().UTC().Format("20060102T150405Z"))
}
