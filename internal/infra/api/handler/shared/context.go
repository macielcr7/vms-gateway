package shared

import (
	"github.com/macielcr7/vms-gateway/internal/config"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
)

type Context struct {
	Cfg  config.Config
	Deps Dependencies
	Mw   middleware.Middlewares
}

func NewContext(cfg config.Config, deps Dependencies) *Context {
	mw := middleware.New(
		cfg,
		deps.TokenVerifier,
		deps.AuthSessions,
		deps.RBAC,
		deps.Collector,
		deps.PublicLimiter,
		deps.AuthLimiter,
		deps.PublicMediaLimiter,
	)
	return &Context{Cfg: cfg, Deps: deps, Mw: mw}
}
