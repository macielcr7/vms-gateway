package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultHTTPMaxBodyBytes    = 1 << 20
	DefaultHTTPMaxImportBytes  = 4 << 20
	DefaultHTTPBodyReadTimeout = 5 * time.Second
)

type Config struct {
	AutomaticDVRIDs                map[uint64]bool
	Port                           int
	LogLevel                       string
	HTTPMaxBodyBytes               int
	HTTPMaxImportBytes             int
	HTTPBodyReadTimeout            time.Duration
	HTTPShutdownTimeout            time.Duration
	HTTPDrainDelay                 time.Duration
	DatabaseRPCTimeout             time.Duration
	EngineRPCTimeout               time.Duration
	MediaStorageDriver             string
	MediaPlaybackStorageDriver     string
	MediaBasePath                  string
	MediaBucket                    string
	MediaPrefix                    string
	AWSRegion                      string
	AWSS3Endpoint                  string
	AWSS3ForcePathStyle            bool
	MediaFFmpegBin                 string
	MediaClipTimeoutSeconds        int
	MediaClipMaxDurationSeconds    int
	MediaSnapshotTimeoutSeconds    int
	MediaFFmpegMaxConcurrent       int
	MediaFFmpegMaxQueued           int
	MediaFFmpegQueueTimeout        time.Duration
	MediaGenerationMaxInputBytes   int64
	MediaGenerationMaxOutputBytes  int64
	MediaGenerationMaxTempBytes    int64
	MediaGenerationTempDir         string
	MediaGenerationTimeout         time.Duration
	MediaEvidenceRetention         time.Duration
	MediaLiveHTTPMaxConcurrent     int
	MediaWebSocketMaxConcurrent    int
	MediaPlaybackMaxConcurrent     int
	MediaUpstreamHeadersTimeout    time.Duration
	MediaHTTPIdleTimeout           time.Duration
	MediaWebSocketIdleTimeout      time.Duration
	CORSAllowedOrigins             []string
	Go2rtcPublicBaseURL            string
	Go2rtcProxyTargetURL           string
	EngineLiveOutputMode           string
	LivePlayerFrameAncestors       []string
	DatabaseGRPCAddr               string
	EngineGRPCAddr                 string
	EngineMetricsBaseURL           string
	RabbitMQURL                    string
	RabbitMQReconnectDelay         time.Duration
	EngineRoutingMode              string
	EngineRoutingHashVersion       string
	EngineDrainingEngineIDs        []string
	EngineDrainingPodNames         []string
	EngineDrainingConfigCacheSec   int
	EngineDiscoveryEnabled         bool
	EngineRerouteOnConflict        bool
	EngineHeadlessSvc              string
	EngineNamespace                string
	EngineDiscoveryResyncSeconds   int
	EngineRoutingRetryMax          int
	EngineConflictAlertEnabled     bool
	EngineConflictAlertThreshold   int
	EngineConflictAlertWindowSec   int
	EngineConflictAlertCooldownSec int
	CheckEngineReady               bool
	HTTPStack                      string
	EngineCallbackSecret           string

	// RBAC cache TTL (seconds). Documentado em `docs/security/rbac.md`.
	RbacCacheTTLSeconds int
	RbacCacheMaxEntries int

	// JWT config (MVP). Segredos reais só em prod via Secret.
	JwtSecret                      string
	JwtPreviousSecret              string
	JwtPreviousSecretAcceptUntil   time.Time
	AccessTokenTTLSeconds          int
	RefreshTokenTTLSeconds         int
	AuthAccessCookieName           string
	AuthRefreshCookieName          string
	AuthCookieDomain               string
	AuthCookiePath                 string
	AuthCookieSecure               bool
	AuthCookieSameSite             string
	AuthLockoutEnabled             bool
	AuthLockoutThreshold           int
	AuthLockoutWindowSec           int
	AuthLockoutBaseSec             int
	AuthLockoutMaxSec              int
	AuthSSOOIDCEnabled             bool
	AuthSSOOIDCProviderID          string
	AuthSSOOIDCProviderName        string
	AuthSSOOIDCIssuerURL           string
	AuthSSOOIDCClientID            string
	AuthSSOOIDCClientSecret        string
	AuthSSOOIDCRedirectURL         string
	AuthSSOOIDCScopes              []string
	AuthSSOOIDCAllowedEmailDomains []string
	AuthSSOOIDCTrustedHosts        []string
	AuthSSOPublicOrigin            string
	AuthSSOStateCookieName         string
	AuthSSOStateTTLSeconds         int

	// Rate limiting. Consulte ENVIRONMENT.md.
	RateLimitEnabled       bool
	RateLimitRpsPublic     int
	RateLimitBurstPublic   int
	RateLimitRpsAuth       int
	RateLimitBurstAuth     int
	RateLimitRpsMedia      int
	RateLimitBurstMedia    int
	RateLimitKeyTTLSeconds int
	RateLimitMaxKeys       int
	TrustedProxyCIDRs      []string
	AuthAdmissionRps       int
	AuthAdmissionBurst     int

	// Idempotency (MVP). TTL em segundos para chaves criadas pelo gateway.
	IdempotencyTTLSeconds   int
	IdempotencyWriteTimeout time.Duration

	// Timeouts do gateway para operações VMS (03.6).
	OpTimeoutPerCameraSeconds            int
	OpTimeoutGlobalSeconds               int
	OpTimeoutLiveStartSeconds            int
	BatchWorkers                         int
	BatchStartLimit                      int
	BatchControlLimit                    int
	BatchPerDVRLimit                     int
	StatusWriteTimeout                   time.Duration
	DownloadTimeMaxRangeSeconds          int
	ReplayMaxRangeCacheTTLSeconds        int
	LiveStreamSessionTTLSeconds          int
	LiveStreamPlayerURLSecret            string
	LiveStreamPlayerURLTTLSeconds        int
	LiveStreamCleanupIntervalSec         int
	LiveStreamCleanupBatchSize           int
	LiveStreamFencedStopsEnabled         bool
	RecordingFailoverAutoContinueEnabled bool
	RecordingFailoverAutoContinueMinSec  int

	// gRPC dial timeout (segundos) para criar conexões (não é o timeout das RPCs).
	GrpcDialTimeoutSeconds int
}

func Load() (Config, error) {
	var automatic map[uint64]bool
	if raw := strings.TrimSpace(os.Getenv("VMS_AUTOMATIC_DVR_IDS")); raw != "" {
		automatic = make(map[uint64]bool)
		for _, part := range strings.Split(raw, ",") {
			id, err := strconv.ParseUint(strings.TrimSpace(part), 10, 64)
			if err != nil || id == 0 {
				return Config{}, fmt.Errorf("VMS_AUTOMATIC_DVR_IDS requires comma-separated positive DVR IDs")
			}
			automatic[id] = true
		}
	}
	jwtPreviousSecret := envString("JWT_SECRET_PREVIOUS", "")
	jwtPreviousSecretAcceptUntil, err := envRFC3339Time("JWT_SECRET_PREVIOUS_ACCEPT_UNTIL")
	if err != nil {
		return Config{}, fmt.Errorf("JWT_SECRET_PREVIOUS_ACCEPT_UNTIL: %w", err)
	}
	if strings.TrimSpace(jwtPreviousSecret) != "" && jwtPreviousSecretAcceptUntil.IsZero() {
		return Config{}, fmt.Errorf("JWT_SECRET_PREVIOUS_ACCEPT_UNTIL is required when JWT_SECRET_PREVIOUS is set")
	}
	if strings.TrimSpace(jwtPreviousSecret) == "" && !jwtPreviousSecretAcceptUntil.IsZero() {
		return Config{}, fmt.Errorf("JWT_SECRET_PREVIOUS is required when JWT_SECRET_PREVIOUS_ACCEPT_UNTIL is set")
	}

	liveStreamPlayerURLSecret := strings.TrimSpace(envString("LIVE_STREAM_PLAYER_URL_SECRET", ""))
	if liveStreamPlayerURLSecret == "" {
		liveStreamPlayerURLSecret = envString("JWT_SECRET", "dev-change-me")
	}

	return Config{
		AutomaticDVRIDs:                      automatic,
		Port:                                 envInt("PORT", 8080),
		LogLevel:                             envString("LOG_LEVEL", "info"),
		HTTPMaxBodyBytes:                     envInt("HTTP_MAX_BODY_BYTES", DefaultHTTPMaxBodyBytes),
		HTTPMaxImportBytes:                   envInt("HTTP_MAX_IMPORT_BYTES", DefaultHTTPMaxImportBytes),
		HTTPBodyReadTimeout:                  envDuration("HTTP_BODY_READ_TIMEOUT", DefaultHTTPBodyReadTimeout),
		HTTPShutdownTimeout:                  envPositiveDuration("HTTP_SHUTDOWN_TIMEOUT", 25*time.Second),
		HTTPDrainDelay:                       max(0, envDuration("HTTP_DRAIN_DELAY", 3*time.Second)),
		DatabaseRPCTimeout:                   envPositiveDuration("DATABASE_RPC_TIMEOUT", 5*time.Second),
		EngineRPCTimeout:                     envPositiveDuration("ENGINE_RPC_TIMEOUT", 10*time.Second),
		MediaStorageDriver:                   envString("MEDIA_STORAGE_DRIVER", "local"),
		MediaPlaybackStorageDriver:           envString("MEDIA_PLAYBACK_STORAGE_DRIVER", ""),
		MediaBasePath:                        envString("MEDIA_BASE_PATH", "/data/media"),
		MediaBucket:                          envString("MEDIA_BUCKET", ""),
		MediaPrefix:                          envString("MEDIA_PREFIX", ""),
		AWSRegion:                            envString("AWS_REGION", ""),
		AWSS3Endpoint:                        envString("AWS_S3_ENDPOINT", ""),
		AWSS3ForcePathStyle:                  envBool("AWS_S3_FORCE_PATH_STYLE", false),
		MediaFFmpegBin:                       envString("MEDIA_FFMPEG_BIN", "ffmpeg"),
		MediaClipTimeoutSeconds:              envInt("MEDIA_CLIP_TIMEOUT_SECONDS", 30),
		MediaClipMaxDurationSeconds:          envInt("MEDIA_CLIP_MAX_DURATION_SECONDS", 300),
		MediaSnapshotTimeoutSeconds:          envInt("MEDIA_SNAPSHOT_TIMEOUT_SECONDS", 10),
		MediaFFmpegMaxConcurrent:             envPositiveInt("MEDIA_FFMPEG_MAX_CONCURRENT", 2),
		MediaFFmpegMaxQueued:                 max(0, envInt("MEDIA_FFMPEG_MAX_QUEUED", 4)),
		MediaFFmpegQueueTimeout:              envPositiveDuration("MEDIA_FFMPEG_QUEUE_TIMEOUT", 2*time.Second),
		MediaGenerationMaxInputBytes:         int64(envPositiveInt("MEDIA_GENERATION_MAX_INPUT_BYTES", 512<<20)),
		MediaGenerationMaxOutputBytes:        int64(envPositiveInt("MEDIA_GENERATION_MAX_OUTPUT_BYTES", 128<<20)),
		MediaGenerationMaxTempBytes:          int64(envPositiveInt("MEDIA_GENERATION_MAX_TEMP_BYTES", 768<<20)),
		MediaGenerationTempDir:               envString("MEDIA_GENERATION_TEMP_DIR", ""),
		MediaGenerationTimeout:               envPositiveDuration("MEDIA_GENERATION_TIMEOUT", 2*time.Minute),
		MediaEvidenceRetention:               envPositiveDuration("MEDIA_EVIDENCE_RETENTION", 30*24*time.Hour),
		MediaLiveHTTPMaxConcurrent:           envPositiveInt("MEDIA_LIVE_HTTP_MAX_CONCURRENT", 64),
		MediaWebSocketMaxConcurrent:          envPositiveInt("MEDIA_WEBSOCKET_MAX_CONCURRENT", 64),
		MediaPlaybackMaxConcurrent:           envPositiveInt("MEDIA_PLAYBACK_MAX_CONCURRENT", 32),
		MediaUpstreamHeadersTimeout:          envPositiveDuration("MEDIA_UPSTREAM_HEADERS_TIMEOUT", 5*time.Second),
		MediaHTTPIdleTimeout:                 envPositiveDuration("MEDIA_HTTP_IDLE_TIMEOUT", 30*time.Second),
		MediaWebSocketIdleTimeout:            envPositiveDuration("MEDIA_WEBSOCKET_IDLE_TIMEOUT", 2*time.Minute),
		CORSAllowedOrigins:                   envListRaw("CORS_ALLOWED_ORIGINS"),
		Go2rtcPublicBaseURL:                  envString("GO2RTC_PUBLIC_BASE_URL", ""),
		Go2rtcProxyTargetURL:                 envString("GO2RTC_PROXY_TARGET_URL", "http://go2rtc:1984"),
		EngineLiveOutputMode:                 envString("ENGINE_LIVE_OUTPUT_MODE", "tcp"),
		LivePlayerFrameAncestors:             envListRaw("LIVE_PLAYER_FRAME_ANCESTORS"),
		DatabaseGRPCAddr:                     envString("DATABASE_GRPC_ADDR", "vms-database:50051"),
		EngineGRPCAddr:                       envString("ENGINE_GRPC_ADDR", "vms-engine:50052"),
		EngineMetricsBaseURL:                 strings.TrimSpace(os.Getenv("ENGINE_METRICS_BASE_URL")),
		RabbitMQURL:                          envString("RABBITMQ_URL", "amqp://guest:guest@rabbitmq:5672/"),
		RabbitMQReconnectDelay:               envDuration("RABBITMQ_RECONNECT_DELAY", 2*time.Second),
		EngineRoutingMode:                    envString("ENGINE_ROUTING_MODE", "single"),
		EngineRoutingHashVersion:             envString("ENGINE_ROUTING_HASH_VERSION", "fnv1a-v1"),
		EngineDrainingEngineIDs:              envList("ENGINE_DRAINING_ENGINE_IDS"),
		EngineDrainingPodNames:               envList("ENGINE_DRAINING_POD_NAMES"),
		EngineDrainingConfigCacheSec:         envInt("ENGINE_DRAINING_CONFIG_CACHE_SECONDS", 30),
		EngineDiscoveryEnabled:               envBool("GATEWAY_ENGINE_DISCOVERY_ENABLED", false),
		EngineRerouteOnConflict:              envBool("GATEWAY_ENGINE_REROUTE_ON_CONFLICT_ENABLED", false),
		EngineHeadlessSvc:                    envString("ENGINE_HEADLESS_SERVICE", "vms-engine-headless"),
		EngineNamespace:                      envString("ENGINE_NAMESPACE", envString("POD_NAMESPACE", "default")),
		EngineDiscoveryResyncSeconds:         envInt("ENGINE_DISCOVERY_RESYNC_SECONDS", 1800),
		EngineRoutingRetryMax:                envInt("ENGINE_ROUTING_RETRY_MAX", 1),
		EngineConflictAlertEnabled:           envBool("ENGINE_CONFLICT_ALERT_ENABLED", true),
		EngineConflictAlertThreshold:         envInt("ENGINE_CONFLICT_ALERT_THRESHOLD", 5),
		EngineConflictAlertWindowSec:         envInt("ENGINE_CONFLICT_ALERT_WINDOW_SECONDS", 60),
		EngineConflictAlertCooldownSec:       envInt("ENGINE_CONFLICT_ALERT_COOLDOWN_SECONDS", 300),
		CheckEngineReady:                     envBool("CHECK_ENGINE_READY", false),
		HTTPStack:                            envString("HTTP_STACK", "gin"),
		EngineCallbackSecret:                 envString("ENGINE_CALLBACK_SECRET", "dev-engine-callback-secret"),
		RbacCacheTTLSeconds:                  envInt("RBAC_CACHE_TTL_SECONDS", 300),
		RbacCacheMaxEntries:                  envPositiveInt("RBAC_CACHE_MAX_ENTRIES", 1024),
		JwtSecret:                            envString("JWT_SECRET", "dev-change-me"),
		JwtPreviousSecret:                    jwtPreviousSecret,
		JwtPreviousSecretAcceptUntil:         jwtPreviousSecretAcceptUntil,
		AccessTokenTTLSeconds:                envInt("ACCESS_TOKEN_TTL_SECONDS", 900),
		RefreshTokenTTLSeconds:               envInt("REFRESH_TOKEN_TTL_SECONDS", 604800),
		AuthAccessCookieName:                 envString("AUTH_ACCESS_COOKIE_NAME", "vms_admin_access_token"),
		AuthRefreshCookieName:                envString("AUTH_REFRESH_COOKIE_NAME", "vms_admin_refresh_token"),
		AuthCookieDomain:                     envString("AUTH_COOKIE_DOMAIN", ""),
		AuthCookiePath:                       envString("AUTH_COOKIE_PATH", "/"),
		AuthCookieSecure:                     envBool("AUTH_COOKIE_SECURE", false),
		AuthCookieSameSite:                   envString("AUTH_COOKIE_SAMESITE", "Lax"),
		AuthLockoutEnabled:                   envBool("AUTH_LOCKOUT_ENABLED", true),
		AuthLockoutThreshold:                 envInt("AUTH_LOCKOUT_THRESHOLD", 5),
		AuthLockoutWindowSec:                 envInt("AUTH_LOCKOUT_WINDOW_SECONDS", 300),
		AuthLockoutBaseSec:                   envInt("AUTH_LOCKOUT_BASE_SECONDS", 60),
		AuthLockoutMaxSec:                    envInt("AUTH_LOCKOUT_MAX_SECONDS", 1800),
		AuthSSOOIDCEnabled:                   envBool("AUTH_SSO_OIDC_ENABLED", false),
		AuthSSOOIDCProviderID:                envString("AUTH_SSO_OIDC_PROVIDER_ID", "oidc"),
		AuthSSOOIDCProviderName:              envString("AUTH_SSO_OIDC_PROVIDER_NAME", "Entrar com SSO"),
		AuthSSOOIDCIssuerURL:                 envString("AUTH_SSO_OIDC_ISSUER_URL", ""),
		AuthSSOOIDCClientID:                  envString("AUTH_SSO_OIDC_CLIENT_ID", ""),
		AuthSSOOIDCClientSecret:              envString("AUTH_SSO_OIDC_CLIENT_SECRET", ""),
		AuthSSOOIDCRedirectURL:               envString("AUTH_SSO_OIDC_REDIRECT_URL", ""),
		AuthSSOOIDCScopes:                    envListRaw("AUTH_SSO_OIDC_SCOPES"),
		AuthSSOOIDCAllowedEmailDomains:       envListRaw("AUTH_SSO_OIDC_ALLOWED_EMAIL_DOMAINS"),
		AuthSSOOIDCTrustedHosts:              envListRaw("AUTH_SSO_OIDC_TRUSTED_HOSTS"),
		AuthSSOPublicOrigin:                  envString("AUTH_SSO_PUBLIC_ORIGIN", ""),
		AuthSSOStateCookieName:               envString("AUTH_SSO_STATE_COOKIE_NAME", "vms_admin_sso_state"),
		AuthSSOStateTTLSeconds:               envInt("AUTH_SSO_STATE_TTL_SECONDS", 300),
		RateLimitEnabled:                     envBool("RATE_LIMIT_ENABLED", true),
		RateLimitRpsPublic:                   envInt("RATE_LIMIT_RPS_PUBLIC", 2),
		RateLimitBurstPublic:                 envInt("RATE_LIMIT_BURST_PUBLIC", 5),
		RateLimitRpsAuth:                     envInt("RATE_LIMIT_RPS_AUTH", 10),
		RateLimitBurstAuth:                   envInt("RATE_LIMIT_BURST_AUTH", 20),
		RateLimitRpsMedia:                    envInt("RATE_LIMIT_RPS_MEDIA_PUBLIC", 30),
		RateLimitBurstMedia:                  envInt("RATE_LIMIT_BURST_MEDIA_PUBLIC", 60),
		RateLimitKeyTTLSeconds:               envPositiveInt("RATE_LIMIT_KEY_TTL_SECONDS", 300),
		RateLimitMaxKeys:                     envPositiveInt("RATE_LIMIT_MAX_KEYS", 10000),
		TrustedProxyCIDRs:                    envList("TRUSTED_PROXY_CIDRS"),
		AuthAdmissionRps:                     envPositiveInt("AUTH_ADMISSION_RPS", 100),
		AuthAdmissionBurst:                   envPositiveInt("AUTH_ADMISSION_BURST", 200),
		IdempotencyTTLSeconds:                envInt("IDEMPOTENCY_TTL_SECONDS", 604800),
		IdempotencyWriteTimeout:              envPositiveDuration("IDEMPOTENCY_WRITE_TIMEOUT", 2*time.Second),
		OpTimeoutPerCameraSeconds:            envInt("VMS_OP_TIMEOUT_PER_CAMERA_SECONDS", 10),
		OpTimeoutGlobalSeconds:               envInt("VMS_OP_TIMEOUT_GLOBAL_SECONDS", 30),
		OpTimeoutLiveStartSeconds:            envPositiveInt("VMS_OP_TIMEOUT_LIVE_START_SECONDS", 8),
		BatchWorkers:                         envPositiveInt("VMS_BATCH_WORKERS", 8),
		BatchStartLimit:                      envPositiveInt("VMS_BATCH_START_LIMIT", 32),
		BatchControlLimit:                    envPositiveInt("VMS_BATCH_CONTROL_LIMIT", 8),
		BatchPerDVRLimit:                     envPositiveInt("VMS_BATCH_PER_DVR_LIMIT", 2),
		StatusWriteTimeout:                   envPositiveDuration("VMS_STATUS_WRITE_TIMEOUT", 2*time.Second),
		DownloadTimeMaxRangeSeconds:          envInt("DOWNLOAD_TIME_MAX_RANGE_SECONDS", 3600),
		ReplayMaxRangeCacheTTLSeconds:        envInt("REPLAY_MAX_RANGE_CACHE_TTL_SECONDS", 60),
		LiveStreamSessionTTLSeconds:          envInt("LIVE_STREAM_SESSION_TTL_SECONDS", 90),
		LiveStreamPlayerURLSecret:            liveStreamPlayerURLSecret,
		LiveStreamPlayerURLTTLSeconds:        envInt("LIVE_STREAM_PLAYER_URL_TTL_SECONDS", 300),
		LiveStreamCleanupIntervalSec:         envInt("LIVE_STREAM_CLEANUP_INTERVAL_SECONDS", 30),
		LiveStreamCleanupBatchSize:           envInt("LIVE_STREAM_CLEANUP_BATCH_SIZE", 100),
		LiveStreamFencedStopsEnabled:         envBool("LIVE_STREAM_FENCED_STOPS_ENABLED", true),
		RecordingFailoverAutoContinueEnabled: envBool("RECORDING_FAILOVER_AUTO_CONTINUE_ENABLED", true),
		RecordingFailoverAutoContinueMinSec:  envInt("RECORDING_FAILOVER_AUTO_CONTINUE_MIN_SECONDS", 15),
		GrpcDialTimeoutSeconds:               envInt("GRPC_DIAL_TIMEOUT_SECONDS", 3),
	}, nil
}

// PlaybackStorageDriver selects the playback override or falls back to the shared driver.
func (c Config) PlaybackStorageDriver() string {
	if override := strings.TrimSpace(c.MediaPlaybackStorageDriver); override != "" {
		return override
	}
	return c.MediaStorageDriver
}

func envRFC3339Time(key string) (time.Time, error) {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return time.Time{}, nil
	}
	parsed, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return time.Time{}, err
	}
	return parsed.UTC(), nil
}

func envString(key, def string) string {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	return v
}

func envInt(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	i, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return i
}

func envPositiveInt(key string, def int) int {
	v := envInt(key, def)
	if v <= 0 {
		return def
	}
	return v
}

func envBool(key string, def bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	switch v {
	case "1", "true", "TRUE", "yes", "YES", "y", "Y":
		return true
	case "0", "false", "FALSE", "no", "NO", "n", "N":
		return false
	default:
		return def
	}
}

func envDuration(key string, def time.Duration) time.Duration {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return def
	}
	parsed, err := time.ParseDuration(v)
	if err != nil {
		return def
	}
	return parsed
}

func envPositiveDuration(key string, def time.Duration) time.Duration {
	v := envDuration(key, def)
	if v <= 0 {
		return def
	}
	return v
}

func envList(key string) []string {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, part := range parts {
		normalized := strings.ToLower(strings.TrimSpace(part))
		if normalized == "" {
			continue
		}
		if _, exists := seen[normalized]; exists {
			continue
		}
		seen[normalized] = struct{}{}
		out = append(out, normalized)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func envListRaw(key string) []string {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, part := range parts {
		normalized := strings.TrimSpace(part)
		if normalized == "" {
			continue
		}
		if _, exists := seen[normalized]; exists {
			continue
		}
		seen[normalized] = struct{}{}
		out = append(out, normalized)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
