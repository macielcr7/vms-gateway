package config

import (
	"testing"
)

func TestSSODeploymentSettings(t *testing.T) {
	t.Setenv("AUTH_SSO_PUBLIC_ORIGIN", "https://admin.example.org:9443")
	t.Setenv("AUTH_SSO_OIDC_ALLOWED_EMAIL_DOMAINS", "company.test, partner.test")
	t.Setenv("AUTH_SSO_OIDC_TRUSTED_HOSTS", "sso.internal:8443, profile.internal")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AuthSSOPublicOrigin != "https://admin.example.org:9443" ||
		len(cfg.AuthSSOOIDCAllowedEmailDomains) != 2 || cfg.AuthSSOOIDCAllowedEmailDomains[1] != "partner.test" ||
		len(cfg.AuthSSOOIDCTrustedHosts) != 2 || cfg.AuthSSOOIDCTrustedHosts[0] != "sso.internal:8443" {
		t.Fatal("SSO public origin, allowed domains or trusted authorities were not loaded")
	}
}

func TestAutomaticDVRIDs(t *testing.T) {
	for _, raw := range []string{"1,,2", "0", "bad", "1,-4"} {
		t.Setenv("VMS_AUTOMATIC_DVR_IDS", raw)
		if _, err := Load(); err == nil {
			t.Fatalf("invalid list accepted: %s", raw)
		}
	}
	t.Setenv("VMS_AUTOMATIC_DVR_IDS", "1, 2,1")
	if cfg, err := Load(); err != nil || !cfg.AutomaticDVRIDs[2] || len(cfg.AutomaticDVRIDs) != 2 {
		t.Fatal("invalid selection")
	}
	t.Setenv("VMS_AUTOMATIC_DVR_IDS", "")
	if cfg, err := Load(); err != nil || cfg.AutomaticDVRIDs != nil {
		t.Fatal("empty list should keep defaults")
	}
}

func TestLoadDefaults(t *testing.T) {
	t.Setenv("PORT", "")
	t.Setenv("LOG_LEVEL", "")
	t.Setenv("DATABASE_GRPC_ADDR", "")
	t.Setenv("ENGINE_GRPC_ADDR", "")
	t.Setenv("ENGINE_DRAINING_ENGINE_IDS", "")
	t.Setenv("ENGINE_DRAINING_POD_NAMES", "")
	t.Setenv("ENGINE_DRAINING_CONFIG_CACHE_SECONDS", "")
	t.Setenv("GATEWAY_ENGINE_DISCOVERY_ENABLED", "")
	t.Setenv("GATEWAY_ENGINE_REROUTE_ON_CONFLICT_ENABLED", "")
	t.Setenv("ENGINE_CONFLICT_ALERT_ENABLED", "")
	t.Setenv("ENGINE_CONFLICT_ALERT_THRESHOLD", "")
	t.Setenv("ENGINE_CONFLICT_ALERT_WINDOW_SECONDS", "")
	t.Setenv("ENGINE_CONFLICT_ALERT_COOLDOWN_SECONDS", "")
	t.Setenv("CHECK_ENGINE_READY", "")
	t.Setenv("HTTP_STACK", "")
	t.Setenv("ENGINE_CALLBACK_SECRET", "")
	t.Setenv("RBAC_CACHE_TTL_SECONDS", "")
	t.Setenv("JWT_SECRET", "")
	t.Setenv("JWT_SECRET_PREVIOUS", "")
	t.Setenv("JWT_SECRET_PREVIOUS_ACCEPT_UNTIL", "")
	t.Setenv("ACCESS_TOKEN_TTL_SECONDS", "")
	t.Setenv("REFRESH_TOKEN_TTL_SECONDS", "")
	t.Setenv("AUTH_ACCESS_COOKIE_NAME", "")
	t.Setenv("AUTH_REFRESH_COOKIE_NAME", "")
	t.Setenv("AUTH_COOKIE_DOMAIN", "")
	t.Setenv("AUTH_COOKIE_PATH", "")
	t.Setenv("AUTH_COOKIE_SECURE", "")
	t.Setenv("AUTH_COOKIE_SAMESITE", "")
	t.Setenv("AUTH_LOCKOUT_ENABLED", "")
	t.Setenv("AUTH_LOCKOUT_THRESHOLD", "")
	t.Setenv("AUTH_LOCKOUT_WINDOW_SECONDS", "")
	t.Setenv("AUTH_LOCKOUT_BASE_SECONDS", "")
	t.Setenv("AUTH_LOCKOUT_MAX_SECONDS", "")
	t.Setenv("RATE_LIMIT_ENABLED", "")
	t.Setenv("RATE_LIMIT_RPS_PUBLIC", "")
	t.Setenv("RATE_LIMIT_BURST_PUBLIC", "")
	t.Setenv("RATE_LIMIT_RPS_AUTH", "")
	t.Setenv("RATE_LIMIT_BURST_AUTH", "")
	t.Setenv("RATE_LIMIT_RPS_MEDIA_PUBLIC", "")
	t.Setenv("RATE_LIMIT_BURST_MEDIA_PUBLIC", "")
	t.Setenv("IDEMPOTENCY_TTL_SECONDS", "")
	t.Setenv("VMS_OP_TIMEOUT_PER_CAMERA_SECONDS", "")
	t.Setenv("VMS_OP_TIMEOUT_GLOBAL_SECONDS", "")
	t.Setenv("VMS_OP_TIMEOUT_LIVE_START_SECONDS", "")
	t.Setenv("DOWNLOAD_TIME_MAX_RANGE_SECONDS", "")
	t.Setenv("REPLAY_MAX_RANGE_CACHE_TTL_SECONDS", "")
	t.Setenv("RECORDING_FAILOVER_AUTO_CONTINUE_ENABLED", "")
	t.Setenv("RECORDING_FAILOVER_AUTO_CONTINUE_MIN_SECONDS", "")
	t.Setenv("GRPC_DIAL_TIMEOUT_SECONDS", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() err=%v", err)
	}
	if cfg.Port != 8080 {
		t.Fatalf("Port: got %d", cfg.Port)
	}
	if cfg.LogLevel != "info" {
		t.Fatalf("LogLevel: got %q", cfg.LogLevel)
	}
	if cfg.EngineDiscoveryEnabled {
		t.Fatalf("expected default EngineDiscoveryEnabled=false")
	}
	if len(cfg.EngineDrainingEngineIDs) != 0 {
		t.Fatalf("expected no draining engine ids by default")
	}
	if len(cfg.EngineDrainingPodNames) != 0 {
		t.Fatalf("expected no draining pod names by default")
	}
	if cfg.EngineDrainingConfigCacheSec != 30 {
		t.Fatalf("EngineDrainingConfigCacheSec: got %d", cfg.EngineDrainingConfigCacheSec)
	}
	if cfg.EngineRerouteOnConflict {
		t.Fatalf("expected default EngineRerouteOnConflict=false")
	}
	if !cfg.EngineConflictAlertEnabled {
		t.Fatalf("expected default EngineConflictAlertEnabled=true")
	}
	if cfg.EngineConflictAlertThreshold != 5 {
		t.Fatalf("EngineConflictAlertThreshold: got %d", cfg.EngineConflictAlertThreshold)
	}
	if cfg.EngineConflictAlertWindowSec != 60 {
		t.Fatalf("EngineConflictAlertWindowSec: got %d", cfg.EngineConflictAlertWindowSec)
	}
	if cfg.EngineConflictAlertCooldownSec != 300 {
		t.Fatalf("EngineConflictAlertCooldownSec: got %d", cfg.EngineConflictAlertCooldownSec)
	}
	if cfg.CheckEngineReady {
		t.Fatalf("expected default CheckEngineReady=false")
	}
	if cfg.HTTPStack != "gin" {
		t.Fatalf("HTTPStack: got %q", cfg.HTTPStack)
	}
	if cfg.EngineCallbackSecret == "" {
		t.Fatalf("EngineCallbackSecret must not be empty")
	}
	if cfg.DatabaseGRPCAddr == "" || cfg.EngineGRPCAddr == "" {
		t.Fatalf("grpc addrs must not be empty")
	}
	if cfg.RbacCacheTTLSeconds != 300 {
		t.Fatalf("RbacCacheTTLSeconds: got %d", cfg.RbacCacheTTLSeconds)
	}
	if cfg.JwtSecret == "" {
		t.Fatalf("JwtSecret must not be empty")
	}
	if cfg.JwtPreviousSecret != "" {
		t.Fatalf("JwtPreviousSecret: got %q", cfg.JwtPreviousSecret)
	}
	if !cfg.JwtPreviousSecretAcceptUntil.IsZero() {
		t.Fatalf("JwtPreviousSecretAcceptUntil: got %v", cfg.JwtPreviousSecretAcceptUntil)
	}
	if cfg.AccessTokenTTLSeconds != 900 {
		t.Fatalf("AccessTokenTTLSeconds: got %d", cfg.AccessTokenTTLSeconds)
	}
	if cfg.RefreshTokenTTLSeconds != 604800 {
		t.Fatalf("RefreshTokenTTLSeconds: got %d", cfg.RefreshTokenTTLSeconds)
	}
	if cfg.AuthAccessCookieName != "vms_admin_access_token" {
		t.Fatalf("AuthAccessCookieName: got %q", cfg.AuthAccessCookieName)
	}
	if cfg.AuthRefreshCookieName != "vms_admin_refresh_token" {
		t.Fatalf("AuthRefreshCookieName: got %q", cfg.AuthRefreshCookieName)
	}
	if cfg.AuthCookiePath != "/" {
		t.Fatalf("AuthCookiePath: got %q", cfg.AuthCookiePath)
	}
	if cfg.AuthCookieDomain != "" {
		t.Fatalf("AuthCookieDomain: got %q", cfg.AuthCookieDomain)
	}
	if cfg.AuthCookieSecure {
		t.Fatalf("AuthCookieSecure: expected default false")
	}
	if cfg.AuthCookieSameSite != "Lax" {
		t.Fatalf("AuthCookieSameSite: got %q", cfg.AuthCookieSameSite)
	}
	if cfg.OpTimeoutLiveStartSeconds != 8 {
		t.Fatalf("OpTimeoutLiveStartSeconds: got %d", cfg.OpTimeoutLiveStartSeconds)
	}
	if !cfg.AuthLockoutEnabled {
		t.Fatalf("AuthLockoutEnabled: expected default true")
	}
	if cfg.AuthLockoutThreshold != 5 || cfg.AuthLockoutWindowSec != 300 {
		t.Fatalf("auth lockout threshold/window defaults mismatch")
	}
	if cfg.AuthLockoutBaseSec != 60 || cfg.AuthLockoutMaxSec != 1800 {
		t.Fatalf("auth lockout duration defaults mismatch")
	}
	if !cfg.RateLimitEnabled {
		t.Fatalf("RateLimitEnabled: expected default true")
	}
	if cfg.RateLimitRpsPublic != 2 || cfg.RateLimitBurstPublic != 5 {
		t.Fatalf("public rate limit defaults mismatch")
	}
	if cfg.RateLimitRpsAuth != 10 || cfg.RateLimitBurstAuth != 20 {
		t.Fatalf("auth rate limit defaults mismatch")
	}
	if cfg.RateLimitRpsMedia != 30 || cfg.RateLimitBurstMedia != 60 {
		t.Fatalf("public media rate limit defaults mismatch")
	}
	if cfg.IdempotencyTTLSeconds != 604800 {
		t.Fatalf("IdempotencyTTLSeconds: got %d", cfg.IdempotencyTTLSeconds)
	}
	if cfg.OpTimeoutPerCameraSeconds != 10 || cfg.OpTimeoutGlobalSeconds != 30 {
		t.Fatalf("op timeouts defaults mismatch")
	}
	if cfg.DownloadTimeMaxRangeSeconds != 3600 {
		t.Fatalf("DownloadTimeMaxRangeSeconds: got %d", cfg.DownloadTimeMaxRangeSeconds)
	}
	if cfg.ReplayMaxRangeCacheTTLSeconds != 60 {
		t.Fatalf("ReplayMaxRangeCacheTTLSeconds: got %d", cfg.ReplayMaxRangeCacheTTLSeconds)
	}
	if !cfg.RecordingFailoverAutoContinueEnabled {
		t.Fatalf("RecordingFailoverAutoContinueEnabled: expected default true")
	}
	if cfg.RecordingFailoverAutoContinueMinSec != 15 {
		t.Fatalf("RecordingFailoverAutoContinueMinSec: got %d", cfg.RecordingFailoverAutoContinueMinSec)
	}
	if cfg.GrpcDialTimeoutSeconds != 3 {
		t.Fatalf("GrpcDialTimeoutSeconds: got %d", cfg.GrpcDialTimeoutSeconds)
	}
}

func TestLiveStartTimeoutConfiguration(t *testing.T) {
	for _, tc := range []struct {
		name, value string
		want        int
	}{
		{"positive", "12", 12},
		{"zero", "0", 8},
		{"negative", "-1", 8},
		{"invalid", "invalid", 8},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("VMS_OP_TIMEOUT_LIVE_START_SECONDS", tc.value)
			cfg, err := Load()
			if err != nil || cfg.OpTimeoutLiveStartSeconds != tc.want {
				t.Fatalf("timeout=%d err=%v, want %d", cfg.OpTimeoutLiveStartSeconds, err, tc.want)
			}
		})
	}
}

func TestLoadJWTSecretRotation(t *testing.T) {
	t.Setenv("JWT_SECRET_PREVIOUS", "old-secret")
	t.Setenv("JWT_SECRET_PREVIOUS_ACCEPT_UNTIL", "2026-03-11T12:00:00Z")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() err=%v", err)
	}
	if cfg.JwtPreviousSecret != "old-secret" {
		t.Fatalf("JwtPreviousSecret: got %q", cfg.JwtPreviousSecret)
	}
	want := "2026-03-11T12:00:00Z"
	if got := cfg.JwtPreviousSecretAcceptUntil.Format("2006-01-02T15:04:05Z07:00"); got != want {
		t.Fatalf("JwtPreviousSecretAcceptUntil: got %q want %q", got, want)
	}
}

func TestLoadJWTSecretRotationRequiresWindow(t *testing.T) {
	t.Setenv("JWT_SECRET_PREVIOUS", "old-secret")
	t.Setenv("JWT_SECRET_PREVIOUS_ACCEPT_UNTIL", "")

	if _, err := Load(); err == nil {
		t.Fatalf("expected error when previous secret window is missing")
	}
}

func TestLoadJWTSecretRotationRejectsInvalidWindow(t *testing.T) {
	t.Setenv("JWT_SECRET_PREVIOUS", "old-secret")
	t.Setenv("JWT_SECRET_PREVIOUS_ACCEPT_UNTIL", "invalid")

	if _, err := Load(); err == nil {
		t.Fatalf("expected error for invalid previous secret window")
	}
}

func TestLoadDrainLists(t *testing.T) {
	t.Setenv("ENGINE_DRAINING_ENGINE_IDS", " engine-a ,ENGINE-b, engine-a ")
	t.Setenv("ENGINE_DRAINING_POD_NAMES", " pod-a ,, POD-b ")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() err=%v", err)
	}
	if got, want := len(cfg.EngineDrainingEngineIDs), 2; got != want {
		t.Fatalf("EngineDrainingEngineIDs len=%d want=%d", got, want)
	}
	if cfg.EngineDrainingEngineIDs[0] != "engine-a" || cfg.EngineDrainingEngineIDs[1] != "engine-b" {
		t.Fatalf("unexpected EngineDrainingEngineIDs=%v", cfg.EngineDrainingEngineIDs)
	}
	if got, want := len(cfg.EngineDrainingPodNames), 2; got != want {
		t.Fatalf("EngineDrainingPodNames len=%d want=%d", got, want)
	}
	if cfg.EngineDrainingPodNames[0] != "pod-a" || cfg.EngineDrainingPodNames[1] != "pod-b" {
		t.Fatalf("unexpected EngineDrainingPodNames=%v", cfg.EngineDrainingPodNames)
	}
}

func TestLoadRecordingFailoverAutoContinue(t *testing.T) {
	t.Setenv("RECORDING_FAILOVER_AUTO_CONTINUE_ENABLED", "false")
	t.Setenv("RECORDING_FAILOVER_AUTO_CONTINUE_MIN_SECONDS", "42")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() err=%v", err)
	}
	if cfg.RecordingFailoverAutoContinueEnabled {
		t.Fatalf("expected RecordingFailoverAutoContinueEnabled=false")
	}
	if cfg.RecordingFailoverAutoContinueMinSec != 42 {
		t.Fatalf("RecordingFailoverAutoContinueMinSec=%d want 42", cfg.RecordingFailoverAutoContinueMinSec)
	}
}
