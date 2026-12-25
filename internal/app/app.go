package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	appinterfaces "github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	"github.com/macielcr7/vms-gateway/internal/application/service/system/videoperformance"
	"github.com/macielcr7/vms-gateway/internal/application/service/system/videoreception"
	authuc "github.com/macielcr7/vms-gateway/internal/application/usecase/auth"
	cataloguc "github.com/macielcr7/vms-gateway/internal/application/usecase/catalog"
	iamuc "github.com/macielcr7/vms-gateway/internal/application/usecase/iam"
	systemuc "github.com/macielcr7/vms-gateway/internal/application/usecase/system"
	vmsopsuc "github.com/macielcr7/vms-gateway/internal/application/usecase/vms-ops"
	"github.com/macielcr7/vms-gateway/internal/config"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	apihandler "github.com/macielcr7/vms-gateway/internal/infra/api/handler"
	apishared "github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	vmsshared "github.com/macielcr7/vms-gateway/internal/infra/api/handler/vms/shared"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
	apirouter "github.com/macielcr7/vms-gateway/internal/infra/api/router"
	manualconversionrabbitmq "github.com/macielcr7/vms-gateway/internal/infra/messaging/rabbitmq"
	authactivityloggrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/auth/activity_log/grpcdb"
	authusergrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/auth/auth_user/grpcdb"
	loginlockoutgrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/auth/login_lockout/grpcdb"
	authserviceaccountgrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/auth/service_account/grpcdb"
	authsessiongrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/auth/session/grpcdb"
	cameragrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/catalog/camera/grpcdb"
	condominiumgrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/catalog/condominium/grpcdb"
	dvrgrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/catalog/dvr/grpcdb"
	externalidentitygrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/iam/external_identity/grpcdb"
	identityprovidergrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/iam/identity_provider/grpcdb"
	permissiongrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/iam/permission/grpcdb"
	rolegrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/iam/role/grpcdb"
	rolepermissiongrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/iam/role_permission/grpcdb"
	serviceaccountgrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/iam/service_account/grpcdb"
	usergrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/iam/user/grpcdb"
	idempotencygrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/idempotency/key/grpcdb"
	leasedvrgrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/lease/dvr_engine_lease/grpcdb"
	grpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	systemalertgrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/system/alert/grpcdb"
	systemconfiggrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/system/config/grpcdb"
	systemdevicehealthsnapshotgrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/system/device_health_snapshot/grpcdb"
	systemexternaleventgrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/system/external_event/grpcdb"
	receptiongrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/system/video_reception/grpcdb"
	systemwebhookgrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/system/webhook/grpcdb"
	bulkoperationjobgrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/vms/bulk_operation_job/grpcdb"
	cameragroupgrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/vms/camera_group/grpcdb"
	evidenceartifactgrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/vms/evidence_artifact/grpcdb"
	livestreamsessiongrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/vms/live_stream_session/grpcdb"
	livewalllayoutgrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/vms/live_wall_layout/grpcdb"
	periodrecordingrequestgrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/vms/period_recording_request/grpcdb"
	recordinggrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/vms/recording/grpcdb"
	recordingpolicygrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/vms/recording_policy/grpcdb"
	recordingpolicybindinggrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/vms/recording_policy_binding/grpcdb"
	recordingschedulegrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/vms/recording_schedule/grpcdb"
	replaysessiongrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/vms/replay_session/grpcdb"
	authjwt "github.com/macielcr7/vms-gateway/internal/infra/service/shared/authjwt"
	"github.com/macielcr7/vms-gateway/internal/infra/service/shared/metrics"
	ratelimit "github.com/macielcr7/vms-gateway/internal/infra/service/shared/ratelimit"
	"github.com/macielcr7/vms-gateway/internal/infra/service/shared/rbac"
	ssooidc "github.com/macielcr7/vms-gateway/internal/infra/service/shared/ssooidc"
	systemconfig "github.com/macielcr7/vms-gateway/internal/infra/service/shared/systemconfig"
	"github.com/macielcr7/vms-gateway/internal/infra/service/system/enginemetrics"
	"github.com/macielcr7/vms-gateway/internal/infra/service/system/go2rtcmetrics"
	s3playback "github.com/macielcr7/vms-gateway/internal/infra/storage/s3"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

func Run(ctx context.Context, cfg config.Config) error {
	select {
	case <-ctx.Done():
		return nil
	default:
	}
	serviceCtx, cancelService := context.WithCancel(context.WithoutCancel(ctx))
	defer cancelService()
	var playbackStore appinterfaces.MediaPlaybackStore
	var evidenceStore appinterfaces.MediaEvidenceStore
	if strings.EqualFold(strings.TrimSpace(cfg.PlaybackStorageDriver()), "s3") {
		store, err := s3playback.NewPlaybackStore(ctx, s3playback.Config{
			Bucket: cfg.MediaBucket, Prefix: cfg.MediaPrefix, Region: cfg.AWSRegion,
			Endpoint: cfg.AWSS3Endpoint, ForcePathStyle: cfg.AWSS3ForcePathStyle,
		})
		if err != nil {
			return fmt.Errorf("configure media playback: %w", err)
		}
		playbackStore = store
		evidenceStore = store
	}

	dbDial, err := grpcdb.Dial(ctx, cfg.DatabaseGRPCAddr, time.Duration(cfg.GrpcDialTimeoutSeconds)*time.Second, cfg.DatabaseRPCTimeout)
	if err != nil {
		return err
	}
	defer func() { _ = dbDial.Conn.Close() }()

	collector := metrics.NewCollector()
	mediaTransfers := middleware.NewMediaTransfers(cfg, collector)
	mediaGenerator := vmsshared.NewMediaGenerator(vmsshared.MediaGenerationConfig{
		StorageDriver: cfg.PlaybackStorageDriver(), BasePath: cfg.MediaBasePath, Source: playbackStore,
		FFmpegBin:       cfg.MediaFFmpegBin,
		SnapshotTimeout: time.Duration(cfg.MediaSnapshotTimeoutSeconds) * time.Second,
		ClipTimeout:     time.Duration(cfg.MediaClipTimeoutSeconds) * time.Second,
		MaxClipDuration: time.Duration(cfg.MediaClipMaxDurationSeconds) * time.Second,
		MaxConcurrent:   cfg.MediaFFmpegMaxConcurrent, MaxQueued: cfg.MediaFFmpegMaxQueued,
		QueueTimeout: cfg.MediaFFmpegQueueTimeout, OperationTimeout: cfg.MediaGenerationTimeout,
		MaxInputBytes: cfg.MediaGenerationMaxInputBytes, MaxOutputBytes: cfg.MediaGenerationMaxOutputBytes,
		MaxTempBytes: cfg.MediaGenerationMaxTempBytes, TempDir: cfg.MediaGenerationTempDir,
	})
	systemAlertsRepo := systemalertgrpcdb.New(dbDial.Client)
	systemConfigsRepo := systemconfiggrpcdb.New(dbDial.Client)
	systemDeviceHealthSnapshotsRepo := systemdevicehealthsnapshotgrpcdb.New(dbDial.Client)
	systemExternalEventsRepo := systemexternaleventgrpcdb.New(dbDial.Client)
	systemWebhooksRepo := systemwebhookgrpcdb.New(dbDial.Client)

	enginePort, mediaConversionConfigNotifier, engineDir, engineClose, err := buildEnginePort(serviceCtx, cfg, dbDial.Client, systemAlertsRepo, collector)
	if err != nil {
		_ = dbDial.Conn.Close()
		return err
	}
	defer func() {
		if engineClose != nil {
			_ = engineClose()
		}
	}()

	jwtSvc := authjwt.HS256Service{
		Secret:              []byte(cfg.JwtSecret),
		PreviousSecret:      []byte(cfg.JwtPreviousSecret),
		PreviousAcceptUntil: cfg.JwtPreviousSecretAcceptUntil,
	}

	var publicLimiter, authLimiter, publicMediaLimiter, authAdmissionLimiter *ratelimit.Limiter
	if cfg.RateLimitEnabled {
		newLimiter := func(rate, burst int) *ratelimit.Limiter {
			return ratelimit.NewWithLimits(float64(rate), burst, time.Duration(cfg.RateLimitKeyTTLSeconds)*time.Second, cfg.RateLimitMaxKeys)
		}
		publicLimiter = newLimiter(cfg.RateLimitRpsPublic, cfg.RateLimitBurstPublic)
		authLimiter = newLimiter(cfg.RateLimitRpsAuth, cfg.RateLimitBurstAuth)
		publicMediaLimiter = newLimiter(cfg.RateLimitRpsMedia, cfg.RateLimitBurstMedia)
		authAdmissionLimiter = newLimiter(cfg.AuthAdmissionRps, cfg.AuthAdmissionBurst)
	}

	rolePermissionsRepo := rolepermissiongrpcdb.New(dbDial.Client)
	rbacChecker := rbac.NewCheckerWithLimit(rolePermissionsRepo, time.Duration(cfg.RbacCacheTTLSeconds)*time.Second, cfg.RbacCacheMaxEntries)

	authUsersRepo := authusergrpcdb.New(dbDial.Client)
	authActivityLogsRepo := authactivityloggrpcdb.New(dbDial.Client)
	loginLockoutsRepo := loginlockoutgrpcdb.New(dbDial.Client)
	authServiceAccountsRepo := authserviceaccountgrpcdb.New(dbDial.Client)
	sessionsRepo := authsessiongrpcdb.New(dbDial.Client)
	condominiumsRepo := condominiumgrpcdb.New(dbDial.Client)
	dvrsRepo := dvrgrpcdb.New(dbDial.Client)
	camerasRepo := cameragrpcdb.New(dbDial.Client)
	usersRepo := usergrpcdb.New(dbDial.Client)
	serviceAccountsRepo := serviceaccountgrpcdb.New(dbDial.Client)
	identityProvidersRepo := identityprovidergrpcdb.New(dbDial.Client)
	externalIdentitiesRepo := externalidentitygrpcdb.New(dbDial.Client)
	rolesRepo := rolegrpcdb.New(dbDial.Client)
	permissionsRepo := permissiongrpcdb.New(dbDial.Client)
	idempotencyRepo := idempotencygrpcdb.New(dbDial.Client)
	cameragroupsRepo := cameragroupgrpcdb.New(dbDial.Client)
	bulkOperationJobsRepo := bulkoperationjobgrpcdb.New(dbDial.Client)
	evidenceArtifactsRepo := evidenceartifactgrpcdb.New(dbDial.Client)
	liveWallLayoutsRepo := livewalllayoutgrpcdb.New(dbDial.Client)
	liveStreamSessionsRepo := livestreamsessiongrpcdb.New(dbDial.Client)
	periodRecordingRequestsRepo := periodrecordingrequestgrpcdb.New(dbDial.Client)
	recordingPoliciesRepo := recordingpolicygrpcdb.New(dbDial.Client)
	recordingPolicyBindingsRepo := recordingpolicybindinggrpcdb.New(dbDial.Client)
	recordingSchedulesRepo := recordingschedulegrpcdb.New(dbDial.Client)
	recordingsRepo := recordinggrpcdb.New(dbDial.Client)
	replaySessionsRepo := replaysessiongrpcdb.New(dbDial.Client)
	manualConversionPublisher := manualconversionrabbitmq.NewManualConversionPublisher(manualconversionrabbitmq.Config{
		URL:            cfg.RabbitMQURL,
		ReconnectDelay: cfg.RabbitMQReconnectDelay,
	}, slog.Default())
	dvrImportPublisher := manualconversionrabbitmq.NewDvrImportPublisher(manualconversionrabbitmq.DvrImportRuntimeConfig{
		URL:            cfg.RabbitMQURL,
		ReconnectDelay: cfg.RabbitMQReconnectDelay,
	}, slog.Default())
	replayMaxRangeProvider := systemconfig.NewReplayMaxRangeProvider(
		dbDial.Client.System,
		time.Duration(cfg.ReplayMaxRangeCacheTTLSeconds)*time.Second,
		time.Duration(cfg.DownloadTimeMaxRangeSeconds)*time.Second,
	)

	authUC := authuc.Usecase{
		AuthUsers:                 authUsersRepo,
		Users:                     usersRepo,
		Roles:                     rolesRepo,
		IdentityProviders:         identityProvidersRepo,
		ExternalIdentities:        externalIdentitiesRepo,
		ActivityLogs:              authActivityLogsRepo,
		LoginLockouts:             loginLockoutsRepo,
		ServiceAccounts:           authServiceAccountsRepo,
		Sessions:                  sessionsRepo,
		TokenSigner:               jwtSvc,
		Observer:                  collector,
		RBACCache:                 rbacChecker,
		AccessTTL:                 time.Duration(cfg.AccessTokenTTLSeconds) * time.Second,
		RefreshTTL:                time.Duration(cfg.RefreshTokenTTLSeconds) * time.Second,
		LoginLockoutEnabled:       cfg.AuthLockoutEnabled,
		LoginLockoutThreshold:     uint32(cfg.AuthLockoutThreshold),
		LoginLockoutWindowSeconds: uint32(cfg.AuthLockoutWindowSec),
		LoginLockoutBaseSeconds:   uint32(cfg.AuthLockoutBaseSec),
		LoginLockoutMaxSeconds:    uint32(cfg.AuthLockoutMaxSec),
	}
	var ssoBootstrapConfig *appinterfaces.SSOProviderConfig
	if cfg.AuthSSOOIDCEnabled {
		ssoBootstrapConfig = &appinterfaces.SSOProviderConfig{
			ID:                  cfg.AuthSSOOIDCProviderID,
			Name:                cfg.AuthSSOOIDCProviderName,
			Type:                "oidc",
			IssuerURL:           cfg.AuthSSOOIDCIssuerURL,
			ClientID:            cfg.AuthSSOOIDCClientID,
			ClientSecret:        cfg.AuthSSOOIDCClientSecret,
			RedirectURL:         cfg.AuthSSOOIDCRedirectURL,
			Scopes:              cfg.AuthSSOOIDCScopes,
			AllowedEmailDomains: cfg.AuthSSOOIDCAllowedEmailDomains,
		}
	}
	authUC.SSOBootstrapConfig = ssoBootstrapConfig
	ssoProvider := ssooidc.New(ssooidc.Config{
		Enabled:      cfg.AuthSSOOIDCEnabled,
		ProviderID:   cfg.AuthSSOOIDCProviderID,
		ProviderName: cfg.AuthSSOOIDCProviderName,
		IssuerURL:    cfg.AuthSSOOIDCIssuerURL,
		ClientID:     cfg.AuthSSOOIDCClientID,
		ClientSecret: cfg.AuthSSOOIDCClientSecret,
		RedirectURL:  cfg.AuthSSOOIDCRedirectURL,
		Scopes:       cfg.AuthSSOOIDCScopes,
		TrustedHosts: cfg.AuthSSOOIDCTrustedHosts,
	})
	ssoProviderFactory := ssooidc.NewRegistry(cfg.AuthSSOOIDCTrustedHosts...)
	catalogUC := cataloguc.Usecase{
		Condominiums: condominiumsRepo,
		Dvrs:         dvrsRepo,
		Cameras:      camerasRepo,
	}
	iamUC := iamuc.Usecase{
		SSOBootstrapConfig: ssoBootstrapConfig,
		SSOChecker:         ssooidc.ConnectionChecker{TrustedHosts: cfg.AuthSSOOIDCTrustedHosts},
		SSOTests:           identityProvidersRepo,
		Users:              usersRepo,
		ServiceAccounts:    serviceAccountsRepo,
		IdentityProviders:  identityProvidersRepo,
		ExternalIdentities: externalIdentitiesRepo,
		Roles:              rolesRepo,
		Permissions:        permissionsRepo,
		RolePermissions:    rolePermissionsRepo,
		ActivityLogs:       authActivityLogsRepo,
		RBACCache:          rbacChecker,
	}
	systemUC := systemuc.Usecase{
		Alerts:                systemAlertsRepo,
		Events:                systemAlertsRepo,
		ExternalEvents:        systemExternalEventsRepo,
		DeviceHealthEvents:    systemAlertsRepo,
		Connectivity:          systemAlertsRepo,
		Storage:               systemAlertsRepo,
		DeviceHealthSnapshots: systemDeviceHealthSnapshotsRepo,
		FleetInventory:        systemDeviceHealthSnapshotsRepo,
		Webhooks:              systemWebhooksRepo,
		AlertCounts:           systemAlertsRepo,
		Configs:               systemConfigsRepo,
		Dvrs:                  dvrsRepo,
		Cameras:               camerasRepo,
		ActivityLogs:          authActivityLogsRepo,
		ActivityLogWrites:     authActivityLogsRepo,
		Leases:                leasedvrgrpcdb.New(dbDial.Client),
		EngineDirectory:       engineDir,
	}
	vmsUC := vmsopsuc.Usecase{
		AutomaticDVRIDs:                         cfg.AutomaticDVRIDs,
		Dvrs:                                    dvrsRepo,
		Cameras:                                 camerasRepo,
		Alerts:                                  systemAlertsRepo,
		Configs:                                 systemConfigsRepo,
		CameraGroups:                            cameragroupsRepo,
		BulkOperationJobs:                       bulkOperationJobsRepo,
		EvidenceArtifacts:                       evidenceArtifactsRepo,
		ActivityLogs:                            authActivityLogsRepo,
		LiveWallLayouts:                         liveWallLayoutsRepo,
		LiveStreamSessions:                      liveStreamSessionsRepo,
		PeriodRecordingRequests:                 periodRecordingRequestsRepo,
		RecordingPolicies:                       recordingPoliciesRepo,
		RecordingPolicyBindings:                 recordingPolicyBindingsRepo,
		RecordingSchedules:                      recordingSchedulesRepo,
		RecordingRecovery:                       recordingSchedulesRepo,
		Recordings:                              recordingsRepo,
		RecordingConversions:                    recordingsRepo,
		ReplaySessions:                          replaySessionsRepo,
		ReplayConversions:                       replaySessionsRepo,
		Engine:                                  enginePort,
		ManualConversionPublisher:               manualConversionPublisher,
		DvrImportJobPublisher:                   dvrImportPublisher,
		ReplayMaxRangeProvider:                  replayMaxRangeProvider,
		LiveStreamObserver:                      collector,
		PerCameraTimeout:                        time.Duration(cfg.OpTimeoutPerCameraSeconds) * time.Second,
		GlobalTimeout:                           time.Duration(cfg.OpTimeoutGlobalSeconds) * time.Second,
		LiveStartTimeout:                        time.Duration(cfg.OpTimeoutLiveStartSeconds) * time.Second,
		BatchWorkers:                            cfg.BatchWorkers,
		BatchAdmission:                          vmsopsuc.NewBatchAdmission(cfg.BatchStartLimit, cfg.BatchControlLimit, cfg.BatchPerDVRLimit),
		StatusWriteTimeout:                      cfg.StatusWriteTimeout,
		LiveStreamSessionTTLSeconds:             uint32(cfg.LiveStreamSessionTTLSeconds),
		PauseLiveStreamReconciliation:           !cfg.LiveStreamFencedStopsEnabled,
		RecordingFailoverAutoContinueEnabled:    cfg.RecordingFailoverAutoContinueEnabled,
		RecordingFailoverAutoContinueMinSeconds: uint32(cfg.RecordingFailoverAutoContinueMinSec),
	}

	cleanupInterval := time.Duration(cfg.LiveStreamCleanupIntervalSec) * time.Second
	if !cfg.LiveStreamFencedStopsEnabled {
		cleanupInterval = 0
	}
	cleanupDone := startLiveStreamCleanup(
		serviceCtx,
		vmsUC,
		cleanupInterval,
		uint32(cfg.LiveStreamCleanupBatchSize),
		collector,
	)
	var workers sync.WaitGroup
	workers.Go(func() {
		<-cleanupDone
	})
	workers.Go(func() {
		if err := manualConversionPublisher.Run(serviceCtx); err != nil {
			slog.Warn("manual conversion publisher stopped", "err", err)
		}
	})
	workers.Go(func() {
		if err := dvrImportPublisher.Run(serviceCtx); err != nil {
			slog.Warn("dvr import publisher stopped", "err", err)
		}
	})
	workers.Go(func() {
		worker := manualconversionrabbitmq.NewDvrImportWorker(manualconversionrabbitmq.DvrImportRuntimeConfig{
			URL:            cfg.RabbitMQURL,
			ReconnectDelay: cfg.RabbitMQReconnectDelay,
			Prefetch:       1,
		}, vmsUC, slog.Default())
		if err := worker.Run(serviceCtx); err != nil {
			slog.Warn("dvr import worker stopped", "err", err)
		}
	})
	defer func() {
		cancelService()
		done := make(chan struct{})
		go func() {
			workers.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			slog.Warn("gateway workers exceeded shutdown budget")
		}
	}()

	var router http.Handler
	switch strings.ToLower(strings.TrimSpace(cfg.HTTPStack)) {
	case "", "gin":
		var performance func() videoperformance.Snapshot
		// A load-balanced set of engines cannot share one cumulative series.
		mode := strings.ToLower(strings.TrimSpace(cfg.EngineRoutingMode))
		if cfg.EngineMetricsBaseURL != "" && (mode == "" || mode == "single") {
			client, err := enginemetrics.New(cfg.EngineMetricsBaseURL)
			if err != nil {
				return fmt.Errorf("invalid ENGINE_METRICS_BASE_URL: %w", err)
			}
			monitor := videoperformance.New(client)
			workers.Go(func() { monitor.Run(serviceCtx) })
			performance = monitor.Snapshot
		}
		var playback func() videoperformance.Playback
		if (mode == "" || mode == "single") && strings.TrimSpace(cfg.Go2rtcProxyTargetURL) != "" {
			client, err := go2rtcmetrics.New(cfg.Go2rtcProxyTargetURL)
			if err != nil {
				slog.Warn("playback collection disabled: invalid go2rtc target")
			} else {
				monitor := videoperformance.NewPlayback(client)
				workers.Go(func() { monitor.Run(serviceCtx) })
				playback = monitor.Snapshot
			}
		}
		deps := apishared.Dependencies{
			VideoPlayback:                 playback,
			VideoPerformance:              performance,
			VideoReception:                videoreception.Service{Repo: receptiongrpcdb.New(dbDial.Client)},
			AuthUC:                        authUC,
			CatalogUC:                     catalogUC,
			IamUC:                         iamUC,
			SystemUC:                      systemUC,
			VmsUC:                         vmsUC,
			TokenVerifier:                 jwtSvc,
			SSOProvider:                   ssoProvider,
			SSOProviderFactory:            ssoProviderFactory,
			SSOBootstrapConfig:            ssoBootstrapConfig,
			AuthSessions:                  sessionsRepo,
			Idempotency:                   idempotencyRepo,
			EngineDir:                     engineDir,
			MediaConversionConfigNotifier: mediaConversionConfigNotifier,
			MediaPlaybackStore:            playbackStore,
			MediaEvidenceStore:            evidenceStore,
			MediaGenerator:                mediaGenerator,
			MediaTransfers:                mediaTransfers,
			DatabaseReady: func(ctx context.Context) error {
				_, err := systemConfigsRepo.GetValue(ctx, requestcontext.RequestContext{SourceService: "vms-gateway"}, "recording.retention_days")
				if errors.Is(err, appinterfaces.ErrNotFound) {
					return nil
				}
				return err
			},
			RabbitMQAvailable:    manualConversionPublisher.Available,
			RBAC:                 rbacChecker,
			Collector:            collector,
			PublicLimiter:        publicLimiter,
			AuthLimiter:          authLimiter,
			PublicMediaLimiter:   publicMediaLimiter,
			AuthAdmissionLimiter: authAdmissionLimiter,
		}
		openapiHandler := apihandler.New(cfg, deps)
		router = apirouter.NewEngine(cfg, deps, openapiHandler)
	case "nethttp":
		return fmt.Errorf("HTTP_STACK=%q is no longer supported; use %q", "nethttp", "gin")
	default:
		return fmt.Errorf("unknown HTTP_STACK: %q", cfg.HTTPStack)
	}

	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Port),
		Handler:           otelhttp.NewHandler(router, "vms-gateway-http"),
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
		return drainHTTP(srv, mediaTransfers, cfg.HTTPShutdownTimeout, cfg.HTTPDrainDelay)
	case err := <-errCh:
		mediaTransfers.CloseActive()
		if err == nil || err == http.ErrServerClosed {
			return nil
		}
		return err
	}
}
