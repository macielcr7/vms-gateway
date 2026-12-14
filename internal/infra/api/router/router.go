package router

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	routingservice "github.com/macielcr7/vms-gateway/internal/application/service/routing"
	"github.com/macielcr7/vms-gateway/internal/config"
	apishared "github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	enginecallbackh "github.com/macielcr7/vms-gateway/internal/infra/api/handler/vms/engine_callback"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

func NewEngine(cfg config.Config, deps apishared.Dependencies, handler openapi.ServerInterface) *gin.Engine {
	r := gin.New()

	mw := middleware.New(cfg, deps.TokenVerifier, deps.AuthSessions, deps.RBAC, deps.Collector, deps.PublicLimiter, deps.AuthLimiter, deps.PublicMediaLimiter, deps.AuthAdmissionLimiter)
	openapiValidator, err := newOpenAPIRequestValidator()
	if err != nil {
		panic(err)
	}
	r.Use(browserCORSMiddleware(cfg))
	r.Use(func(c *gin.Context) {
		path := c.Request.URL.Path
		if deps.MediaTransfers.IsDraining() && path != "/readyz" && path != "/healthz" && path != "/metrics" &&
			path != "/internal/v1/system/metrics" && !strings.HasPrefix(path, "/internal/v1/engine/") {
			c.Header("Retry-After", "1")
			middleware.WriteError(c.Writer, http.StatusServiceUnavailable, "draining", "gateway is draining", nil)
			c.Abort()
			return
		}
		c.Next()
	})
	r.Use(limitControlBodies(cfg))
	r.Use(openapiValidator)

	openapi.RegisterHandlersWithOptions(r, handler, openapi.GinServerOptions{
		ErrorHandler: func(c *gin.Context, err error, statusCode int) {
			writeGeneratedOpenAPIError(c.Writer, statusCode, err)
		},
	})

	if err := registerGo2RTCProxyRoute(r, mw, cfg, deps); err != nil {
		panic(err)
	}
	registerOperationalRoutes(r, mw, cfg, deps)

	r.NoRoute(func(c *gin.Context) {
		middleware.WriteError(c.Writer, http.StatusNotFound, "not_found", "route not found", nil)
	})

	return r
}

func registerOperationalRoutes(r *gin.Engine, mw middleware.Middlewares, cfg config.Config, deps apishared.Dependencies) {
	internalEngineCallbacks := enginecallbackh.New(apishared.NewContext(cfg, deps))

	r.GET("/healthz", gin.WrapH(mw.WrapPublicNoRateLimit("healthz", http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		_ = req
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = jsonEncode(w, map[string]string{"status": "ok"})
	}))))

	r.GET("/readyz", gin.WrapH(mw.WrapPublicNoRateLimit("readyz", http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if deps.MediaTransfers.IsDraining() {
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = jsonEncode(w, map[string]string{"status": "draining"})
			return
		}
		ok, details := depsReady(
			req.Context(),
			deps.DatabaseReady,
			cfg.DatabaseGRPCAddr,
			cfg.EngineGRPCAddr,
			cfg.EngineRoutingMode,
			cfg.EngineDiscoveryEnabled,
			deps.EngineDir,
			cfg.CheckEngineReady,
			deps.Collector,
		)
		if deps.RabbitMQAvailable != nil {
			available := deps.RabbitMQAvailable()
			reportDependency(deps.Collector, "rabbitmq", available)
			if !available {
				details["rabbitmq"] = "publisher unavailable"
			}
		}
		if ok {
			w.WriteHeader(http.StatusOK)
			_ = jsonEncode(w, map[string]any{"status": "ready", "details": details})
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = jsonEncode(w, map[string]any{"status": "not_ready", "details": details})
	}))))

	r.GET("/metrics", gin.WrapH(mw.WrapAuth("metrics", "metrics.read", http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if deps.Collector == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		deps.Collector.Handler().ServeHTTP(w, req)
	}))))
	r.GET("/internal/v1/system/metrics", gin.WrapH(mw.WrapInternal("gateway.internal.system.metrics", http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if deps.Collector == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		deps.Collector.Handler().ServeHTTP(w, req)
	}))))

	r.POST("/internal/v1/engine/recordings/complete", internalEngineCallbacks.PostInternalV1EngineRecordingsComplete)
	r.POST("/internal/v1/engine/recordings/continuations/complete", internalEngineCallbacks.PostInternalV1EngineRecordingsComplete)
	r.POST("/internal/v1/engine/replays/complete", internalEngineCallbacks.PostInternalV1EngineReplaysComplete)
	r.POST("/internal/v1/engine/replays/attempts/complete", internalEngineCallbacks.PostInternalV1EngineReplaysComplete)
	r.POST("/internal/v1/engine/alerts/upsert", internalEngineCallbacks.PostInternalV1EngineAlertsUpsert)
	r.POST("/internal/v1/engine/video-quality", internalEngineCallbacks.PostInternalV1EngineVideoQuality)
	r.POST("/internal/v1/engine/connectivity", internalEngineCallbacks.PostInternalV1EngineConnectivity)
	r.POST("/internal/v1/engine/storage", internalEngineCallbacks.PostInternalV1EngineStorage)
	r.GET("/internal/v1/engine/live-producers/desired", internalEngineCallbacks.GetInternalV1EngineLiveProducersDesired)
	r.GET("/internal/v1/engine/preload-dvrs/desired", internalEngineCallbacks.GetInternalV1EnginePreloadDvrsDesired)
	r.GET("/internal/v1/engine/drain-config", internalEngineCallbacks.GetInternalV1EngineDrainConfig)
	r.GET("/internal/v1/engine/media-conversion-config", internalEngineCallbacks.GetInternalV1EngineMediaConversionConfig)
}

func depsReady(
	ctx context.Context,
	databaseReady func(context.Context) error,
	databaseAddr string,
	engineAddr string,
	routingMode string,
	discoveryEnabled bool,
	engineDir routingservice.EngineDirectory,
	checkEngine bool,
	collector engineMetricsCollector,
) (bool, map[string]string) {
	out := map[string]string{}
	check := func(name, addr string) bool { return tcpCheck(name, addr, 250*time.Millisecond, out) }

	var okDB bool
	if databaseReady == nil {
		okDB = check("vms-database", databaseAddr)
	} else {
		probeCtx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		err := databaseReady(probeCtx)
		cancel()
		okDB = err == nil
		if !okDB {
			out["vms-database"] = "functional database check failed"
		}
	}
	reportDependency(collector, "database", okDB)

	var okEngine bool
	switch strings.ToLower(strings.TrimSpace(routingMode)) {
	case "kubernetes":
		if discoveryEnabled {
			okEngine = engineDiscoveryCheck(ctx, engineDir, out, collector)
			break
		}
		fallthrough
	default:
		okEngine = check("vms-engine", engineAddr)
		if collector != nil {
			if okEngine {
				collector.SetEnginesReady(1)
			} else {
				collector.SetEnginesReady(0)
			}
		}
	}
	reportDependency(collector, "engine", okEngine)
	return okDB && (!checkEngine || okEngine), out
}

func reportDependency(collector any, name string, ready bool) {
	if metrics, ok := collector.(interface{ SetDependencyReady(string, bool) }); ok {
		metrics.SetDependencyReady(name, ready)
	}
}

type engineMetricsCollector interface {
	SetEnginesReady(count int)
}

func engineDiscoveryCheck(ctx context.Context, engineDir routingservice.EngineDirectory, out map[string]string, collector engineMetricsCollector) bool {
	if engineDir == nil {
		out["vms-engine"] = "engine directory not configured"
		if collector != nil {
			collector.SetEnginesReady(0)
		}
		return false
	}

	targets, err := engineDir.ListReady(ctx)
	if err != nil {
		out["vms-engine"] = err.Error()
		if collector != nil {
			collector.SetEnginesReady(0)
		}
		return false
	}
	if collector != nil {
		collector.SetEnginesReady(len(targets))
	}
	if len(targets) == 0 {
		out["vms-engine"] = "no ready engine targets"
		return false
	}
	return true
}

func tcpCheck(name, addr string, timeout time.Duration, out map[string]string) bool {
	if !strings.Contains(addr, ":") {
		out[name] = "missing port"
		return false
	}
	c, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		out[name] = err.Error()
		return false
	}
	_ = c.Close()
	return true
}

func jsonEncode(w http.ResponseWriter, v any) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}
