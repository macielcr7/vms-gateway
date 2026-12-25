package handler

import (
	"github.com/gin-gonic/gin"

	"github.com/macielcr7/vms-gateway/internal/config"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/auth"
	camerah "github.com/macielcr7/vms-gateway/internal/infra/api/handler/catalog/camera"
	condominiumh "github.com/macielcr7/vms-gateway/internal/infra/api/handler/catalog/condominium"
	dvrh "github.com/macielcr7/vms-gateway/internal/infra/api/handler/catalog/dvr"
	permissionh "github.com/macielcr7/vms-gateway/internal/infra/api/handler/iam/permission"
	roleh "github.com/macielcr7/vms-gateway/internal/infra/api/handler/iam/role"
	rolepermissionh "github.com/macielcr7/vms-gateway/internal/infra/api/handler/iam/role_permission"
	serviceaccounth "github.com/macielcr7/vms-gateway/internal/infra/api/handler/iam/service_account"
	userh "github.com/macielcr7/vms-gateway/internal/infra/api/handler/iam/user"
	"github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	systemalerth "github.com/macielcr7/vms-gateway/internal/infra/api/handler/system/alert"
	alertingconfigh "github.com/macielcr7/vms-gateway/internal/infra/api/handler/system/alerting_config"
	authactivityh "github.com/macielcr7/vms-gateway/internal/infra/api/handler/system/auth_activity"
	dashboardsummaryh "github.com/macielcr7/vms-gateway/internal/infra/api/handler/system/dashboard_summary"
	engineroutingconfigh "github.com/macielcr7/vms-gateway/internal/infra/api/handler/system/engine_routing_config"
	mediaconversionconfigh "github.com/macielcr7/vms-gateway/internal/infra/api/handler/system/media_conversion_config"
	systemssoh "github.com/macielcr7/vms-gateway/internal/infra/api/handler/system/sso"
	systemwebhookh "github.com/macielcr7/vms-gateway/internal/infra/api/handler/system/webhook"
	bulkoperationjobsh "github.com/macielcr7/vms-gateway/internal/infra/api/handler/vms/bulk_operation_jobs"
	cameragroupsh "github.com/macielcr7/vms-gateway/internal/infra/api/handler/vms/camera_groups"
	downloadtimeh "github.com/macielcr7/vms-gateway/internal/infra/api/handler/vms/download_time"
	dvrsynch "github.com/macielcr7/vms-gateway/internal/infra/api/handler/vms/dvr_sync"
	evidenceh "github.com/macielcr7/vms-gateway/internal/infra/api/handler/vms/evidence"
	livewalllayoutsh "github.com/macielcr7/vms-gateway/internal/infra/api/handler/vms/live_wall_layouts"
	periodrecordingrequestsh "github.com/macielcr7/vms-gateway/internal/infra/api/handler/vms/period_recording_requests"
	recordingpolicyh "github.com/macielcr7/vms-gateway/internal/infra/api/handler/vms/recording_policy"
	recordingprofilesh "github.com/macielcr7/vms-gateway/internal/infra/api/handler/vms/recording_profiles"
	recordingschedulesh "github.com/macielcr7/vms-gateway/internal/infra/api/handler/vms/recording_schedules"
	recordingsh "github.com/macielcr7/vms-gateway/internal/infra/api/handler/vms/recordings"
	replaysh "github.com/macielcr7/vms-gateway/internal/infra/api/handler/vms/replays"
	streamsh "github.com/macielcr7/vms-gateway/internal/infra/api/handler/vms/streams"
	openapi "github.com/macielcr7/vms-gateway/internal/infra/api/openapi"
)

type Server struct {
	auth                  auth.Handler
	catalogCamera         camerah.Handler
	catalogCondominium    condominiumh.Handler
	catalogDvr            dvrh.Handler
	iamPermission         permissionh.Handler
	iamRole               roleh.Handler
	iamRolePerm           rolepermissionh.Handler
	iamServiceAccount     serviceaccounth.Handler
	iamUser               userh.Handler
	systemAlert           systemalerth.Handler
	systemAuthActivity    authactivityh.Handler
	systemDashboard       dashboardsummaryh.Handler
	systemAlertingConfig  alertingconfigh.Handler
	systemWebhook         systemwebhookh.Handler
	systemEngineRouting   engineroutingconfigh.Handler
	systemMediaConversion mediaconversionconfigh.Handler
	systemSSO             systemssoh.Handler
	vmsDownload           downloadtimeh.Handler
	vmsBulkOperationJobs  bulkoperationjobsh.Handler
	vmsCameraGroups       cameragroupsh.Handler
	vmsDvrSync            dvrsynch.Handler
	vmsEvidence           evidenceh.Handler
	vmsLiveWallLayouts    livewalllayoutsh.Handler
	vmsPeriodRequests     periodrecordingrequestsh.Handler
	vmsRecordingPolicy    recordingpolicyh.Handler
	vmsRecordingProfiles  recordingprofilesh.Handler
	vmsRecordingSchedules recordingschedulesh.Handler
	vmsReplays            replaysh.Handler
	vmsRecordings         recordingsh.Handler
	vmsStreams            streamsh.Handler
}

func New(cfg config.Config, deps shared.Dependencies) *Server {
	ctx := shared.NewContext(cfg, deps)
	return &Server{
		auth:                  auth.New(ctx),
		catalogCamera:         camerah.New(ctx),
		catalogCondominium:    condominiumh.New(ctx),
		catalogDvr:            dvrh.New(ctx),
		iamPermission:         permissionh.New(ctx),
		iamRole:               roleh.New(ctx),
		iamRolePerm:           rolepermissionh.New(ctx),
		iamServiceAccount:     serviceaccounth.New(ctx),
		iamUser:               userh.New(ctx),
		systemAlert:           systemalerth.New(ctx),
		systemAuthActivity:    authactivityh.New(ctx),
		systemDashboard:       dashboardsummaryh.New(ctx),
		systemAlertingConfig:  alertingconfigh.New(ctx),
		systemWebhook:         systemwebhookh.New(ctx),
		systemEngineRouting:   engineroutingconfigh.New(ctx),
		systemMediaConversion: mediaconversionconfigh.New(ctx),
		systemSSO:             systemssoh.New(ctx),
		vmsDownload:           downloadtimeh.New(ctx),
		vmsBulkOperationJobs:  bulkoperationjobsh.New(ctx),
		vmsCameraGroups:       cameragroupsh.New(ctx),
		vmsDvrSync:            dvrsynch.New(ctx),
		vmsEvidence:           evidenceh.New(ctx),
		vmsLiveWallLayouts:    livewalllayoutsh.New(ctx),
		vmsPeriodRequests:     periodrecordingrequestsh.New(ctx),
		vmsRecordingPolicy:    recordingpolicyh.New(ctx),
		vmsRecordingProfiles:  recordingprofilesh.New(ctx),
		vmsRecordingSchedules: recordingschedulesh.New(ctx),
		vmsReplays:            replaysh.New(ctx),
		vmsRecordings:         recordingsh.New(ctx),
		vmsStreams:            streamsh.New(ctx),
	}
}

var _ openapi.ServerInterface = (*Server)(nil)

func (s *Server) PostV1AuthLogin(c *gin.Context)  { s.auth.PostV1AuthLogin(c) }
func (s *Server) PostV1AuthToken(c *gin.Context)  { s.auth.PostV1AuthToken(c) }
func (s *Server) PostV1AuthLogout(c *gin.Context) { s.auth.PostV1AuthLogout(c) }
func (s *Server) GetV1AuthMe(c *gin.Context)      { s.auth.GetV1AuthMe(c) }
func (s *Server) GetV1AuthSsoProviders(c *gin.Context) {
	s.auth.GetV1AuthSsoProviders(c)
}
func (s *Server) GetV1AuthSsoProviderIdCallback(c *gin.Context, providerId string, params openapi.GetV1AuthSsoProviderIdCallbackParams) {
	s.auth.GetV1AuthSsoProviderIdCallback(c, providerId, params)
}
func (s *Server) GetV1AuthSsoProviderIdStart(c *gin.Context, providerId string, params openapi.GetV1AuthSsoProviderIdStartParams) {
	s.auth.GetV1AuthSsoProviderIdStart(c, providerId, params)
}
func (s *Server) PatchV1AuthMePassword(c *gin.Context) {
	s.auth.PatchV1AuthMePassword(c)
}
func (s *Server) PostV1AuthRefresh(c *gin.Context) { s.auth.PostV1AuthRefresh(c) }
func (s *Server) GetV1DatabaseCameras(c *gin.Context, params openapi.GetV1DatabaseCamerasParams) {
	s.catalogCamera.GetV1DatabaseCameras(c, params)
}
func (s *Server) GetV1DatabaseCondominiums(c *gin.Context, params openapi.GetV1DatabaseCondominiumsParams) {
	s.catalogCondominium.GetV1DatabaseCondominiums(c, params)
}
func (s *Server) PostV1DatabaseCameras(c *gin.Context) { s.catalogCamera.PostV1DatabaseCameras(c) }
func (s *Server) PostV1DatabaseCamerasImportJobs(c *gin.Context) {
	s.catalogCamera.PostV1DatabaseCamerasImportJobs(c)
}
func (s *Server) PostV1DatabaseCondominiums(c *gin.Context) {
	s.catalogCondominium.PostV1DatabaseCondominiums(c)
}
func (s *Server) DeleteV1DatabaseCamerasId(c *gin.Context, id int64) {
	s.catalogCamera.DeleteV1DatabaseCamerasId(c, id)
}
func (s *Server) DeleteV1DatabaseCondominiumsId(c *gin.Context, id int64) {
	s.catalogCondominium.DeleteV1DatabaseCondominiumsId(c, id)
}
func (s *Server) GetV1DatabaseCamerasId(c *gin.Context, id int64) {
	s.catalogCamera.GetV1DatabaseCamerasId(c, id)
}
func (s *Server) GetV1DatabaseCondominiumsId(c *gin.Context, id int64) {
	s.catalogCondominium.GetV1DatabaseCondominiumsId(c, id)
}
func (s *Server) PatchV1DatabaseCamerasId(c *gin.Context, id int64) {
	s.catalogCamera.PatchV1DatabaseCamerasId(c, id)
}
func (s *Server) PatchV1DatabaseCondominiumsId(c *gin.Context, id int64) {
	s.catalogCondominium.PatchV1DatabaseCondominiumsId(c, id)
}
func (s *Server) GetV1DatabaseDvrs(c *gin.Context, params openapi.GetV1DatabaseDvrsParams) {
	s.catalogDvr.GetV1DatabaseDvrs(c, params)
}
func (s *Server) PostV1DatabaseDvrs(c *gin.Context) { s.catalogDvr.PostV1DatabaseDvrs(c) }
func (s *Server) PostV1DatabaseDvrsImportJobs(c *gin.Context) {
	s.catalogDvr.PostV1DatabaseDvrsImportJobs(c)
}
func (s *Server) DeleteV1DatabaseDvrsId(c *gin.Context, id int64) {
	s.catalogDvr.DeleteV1DatabaseDvrsId(c, id)
}
func (s *Server) GetV1DatabaseDvrsId(c *gin.Context, id int64) {
	s.catalogDvr.GetV1DatabaseDvrsId(c, id)
}
func (s *Server) PatchV1DatabaseDvrsId(c *gin.Context, id int64) {
	s.catalogDvr.PatchV1DatabaseDvrsId(c, id)
}
func (s *Server) GetV1DatabasePermissions(c *gin.Context, params openapi.GetV1DatabasePermissionsParams) {
	s.iamPermission.GetV1DatabasePermissions(c, params)
}
func (s *Server) PostV1DatabasePermissions(c *gin.Context) {
	s.iamPermission.PostV1DatabasePermissions(c)
}
func (s *Server) DeleteV1DatabasePermissionsId(c *gin.Context, id int64) {
	s.iamPermission.DeleteV1DatabasePermissionsId(c, id)
}
func (s *Server) GetV1DatabasePermissionsId(c *gin.Context, id int64) {
	s.iamPermission.GetV1DatabasePermissionsId(c, id)
}
func (s *Server) PatchV1DatabasePermissionsId(c *gin.Context, id int64) {
	s.iamPermission.PatchV1DatabasePermissionsId(c, id)
}
func (s *Server) GetV1DatabaseRolePermissions(c *gin.Context, params openapi.GetV1DatabaseRolePermissionsParams) {
	s.iamRolePerm.GetV1DatabaseRolePermissions(c, params)
}
func (s *Server) PostV1DatabaseRolePermissions(c *gin.Context) {
	s.iamRolePerm.PostV1DatabaseRolePermissions(c)
}
func (s *Server) DeleteV1DatabaseRolePermissionsId(c *gin.Context, id int64) {
	s.iamRolePerm.DeleteV1DatabaseRolePermissionsId(c, id)
}
func (s *Server) GetV1DatabaseRolePermissionsId(c *gin.Context, id int64) {
	s.iamRolePerm.GetV1DatabaseRolePermissionsId(c, id)
}
func (s *Server) PatchV1DatabaseRolePermissionsId(c *gin.Context, id int64) {
	s.iamRolePerm.PatchV1DatabaseRolePermissionsId(c, id)
}
func (s *Server) GetV1DatabaseRoles(c *gin.Context, params openapi.GetV1DatabaseRolesParams) {
	s.iamRole.GetV1DatabaseRoles(c, params)
}
func (s *Server) PostV1DatabaseRoles(c *gin.Context) { s.iamRole.PostV1DatabaseRoles(c) }
func (s *Server) DeleteV1DatabaseRolesId(c *gin.Context, id int64) {
	s.iamRole.DeleteV1DatabaseRolesId(c, id)
}
func (s *Server) GetV1DatabaseRolesId(c *gin.Context, id int64) {
	s.iamRole.GetV1DatabaseRolesId(c, id)
}
func (s *Server) PatchV1DatabaseRolesId(c *gin.Context, id int64) {
	s.iamRole.PatchV1DatabaseRolesId(c, id)
}
func (s *Server) GetV1DatabaseUsers(c *gin.Context, params openapi.GetV1DatabaseUsersParams) {
	s.iamUser.GetV1DatabaseUsers(c, params)
}
func (s *Server) GetV1DatabaseServiceAccounts(c *gin.Context, params openapi.GetV1DatabaseServiceAccountsParams) {
	s.iamServiceAccount.GetV1DatabaseServiceAccounts(c, params)
}
func (s *Server) PostV1DatabaseServiceAccounts(c *gin.Context) {
	s.iamServiceAccount.PostV1DatabaseServiceAccounts(c)
}
func (s *Server) DeleteV1DatabaseServiceAccountsId(c *gin.Context, id int64) {
	s.iamServiceAccount.DeleteV1DatabaseServiceAccountsId(c, id)
}
func (s *Server) GetV1DatabaseServiceAccountsId(c *gin.Context, id int64) {
	s.iamServiceAccount.GetV1DatabaseServiceAccountsId(c, id)
}
func (s *Server) PatchV1DatabaseServiceAccountsId(c *gin.Context, id int64) {
	s.iamServiceAccount.PatchV1DatabaseServiceAccountsId(c, id)
}
func (s *Server) PostV1DatabaseServiceAccountsIdRotateSecret(c *gin.Context, id int64) {
	s.iamServiceAccount.PostV1DatabaseServiceAccountsIdRotateSecret(c, id)
}
func (s *Server) GetV1SystemStorageIncidents(c *gin.Context, p openapi.GetV1SystemStorageIncidentsParams) {
	s.systemAlert.GetV1SystemStorageIncidents(c, p)
}
func (s *Server) PatchV1SystemStorageIncidentsIncidentId(c *gin.Context, incidentID int64) {
	s.systemAlert.PatchV1SystemStorageIncidentsIncidentId(c, incidentID)
}
func (s *Server) GetV1SystemAlerts(c *gin.Context, params openapi.GetV1SystemAlertsParams) {
	s.systemAlert.GetV1SystemAlerts(c, params)
}
func (s *Server) GetV1SystemEvents(c *gin.Context, params openapi.GetV1SystemEventsParams) {
	s.systemAlert.GetV1SystemEvents(c, params)
}
func (s *Server) GetV1SystemEventsEventIdAcknowledgements(c *gin.Context, eventId int64) {
	s.systemAlert.GetV1SystemEventsEventIdAcknowledgements(c, eventId)
}
func (s *Server) GetV1SystemDeviceHealthEvents(c *gin.Context, params openapi.GetV1SystemDeviceHealthEventsParams) {
	s.systemAlert.GetV1SystemDeviceHealthEvents(c, params)
}
func (s *Server) GetV1SystemDeviceHealthEventsExport(c *gin.Context, params openapi.GetV1SystemDeviceHealthEventsExportParams) {
	s.systemAlert.GetV1SystemDeviceHealthEventsExport(c, params)
}
func (s *Server) GetV1SystemAuthActivity(c *gin.Context, params openapi.GetV1SystemAuthActivityParams) {
	s.systemAuthActivity.GetV1SystemAuthActivity(c, params)
}
func (s *Server) GetV1SystemAuthActivityExport(c *gin.Context, params openapi.GetV1SystemAuthActivityExportParams) {
	s.systemAuthActivity.GetV1SystemAuthActivityExport(c, params)
}
func (s *Server) GetV1SystemDashboardSummary(c *gin.Context) {
	s.systemDashboard.GetV1SystemDashboardSummary(c)
}
func (s *Server) GetV1SystemVideoReception(c *gin.Context, params openapi.GetV1SystemVideoReceptionParams) {
	s.systemDashboard.GetV1SystemVideoReception(c, params)
}

func (s *Server) PostV1SystemVideoReception(c *gin.Context) {
	s.systemDashboard.PostV1SystemVideoReception(c)
}

func (s *Server) GetV1SystemVideoPerformance(c *gin.Context) {
	s.systemDashboard.GetV1SystemVideoPerformance(c)
}
func (s *Server) GetV1SystemFleetAttention(c *gin.Context, params openapi.GetV1SystemFleetAttentionParams) {
	s.systemDashboard.GetV1SystemFleetAttention(c, params)
}
func (s *Server) GetV1SystemFleetInventory(c *gin.Context, params openapi.GetV1SystemFleetInventoryParams) {
	s.systemDashboard.GetV1SystemFleetInventory(c, params)
}
func (s *Server) GetV1SystemFleetInventoryExport(c *gin.Context, params openapi.GetV1SystemFleetInventoryExportParams) {
	s.systemDashboard.GetV1SystemFleetInventoryExport(c, params)
}
func (s *Server) GetV1SystemAlertingMaintenanceConfig(c *gin.Context) {
	s.systemAlertingConfig.GetV1SystemAlertingMaintenanceConfig(c)
}
func (s *Server) GetV1SystemWebhooks(c *gin.Context, params openapi.GetV1SystemWebhooksParams) {
	s.systemWebhook.GetV1SystemWebhooks(c, params)
}
func (s *Server) GetV1SystemWebhooksDeliveries(c *gin.Context, params openapi.GetV1SystemWebhooksDeliveriesParams) {
	s.systemWebhook.GetV1SystemWebhooksDeliveries(c, params)
}
func (s *Server) GetV1SystemSsoExternalIdentities(c *gin.Context, params openapi.GetV1SystemSsoExternalIdentitiesParams) {
	s.systemSSO.GetV1SystemSsoExternalIdentities(c, params)
}
func (s *Server) PostV1SystemSsoExternalIdentities(c *gin.Context) {
	s.systemSSO.PostV1SystemSsoExternalIdentities(c)
}
func (s *Server) PostV1SystemSsoIdentityProvidersProviderKeyTest(c *gin.Context, providerKey string) {
	s.systemSSO.PostV1SystemSsoIdentityProvidersProviderKeyTest(c, providerKey)
}
func (s *Server) DeleteV1SystemSsoExternalIdentitiesExternalIdentityId(c *gin.Context, externalIdentityId int64) {
	s.systemSSO.DeleteV1SystemSsoExternalIdentitiesExternalIdentityId(c, externalIdentityId)
}
func (s *Server) PostV1SystemSsoExternalIdentitiesExternalIdentityIdRebind(c *gin.Context, externalIdentityId int64) {
	s.systemSSO.PostV1SystemSsoExternalIdentitiesExternalIdentityIdRebind(c, externalIdentityId)
}
func (s *Server) GetV1SystemSsoIdentityProviders(c *gin.Context) {
	s.systemSSO.GetV1SystemSsoIdentityProviders(c)
}
func (s *Server) PostV1SystemSsoIdentityProviders(c *gin.Context) {
	s.systemSSO.PostV1SystemSsoIdentityProviders(c)
}
func (s *Server) PatchV1SystemSsoIdentityProvidersProviderKey(c *gin.Context, providerKey string) {
	s.systemSSO.PatchV1SystemSsoIdentityProvidersProviderKey(c, providerKey)
}
func (s *Server) GetV1VmsBulkOperationJobs(c *gin.Context, params openapi.GetV1VmsBulkOperationJobsParams) {
	s.vmsBulkOperationJobs.GetV1VmsBulkOperationJobs(c, params)
}
func (s *Server) GetV1VmsBulkOperationJobsJobId(c *gin.Context, jobId int64, params openapi.GetV1VmsBulkOperationJobsJobIdParams) {
	s.vmsBulkOperationJobs.GetV1VmsBulkOperationJobsJobId(c, jobId, params)
}
func (s *Server) GetV1VmsBulkOperationJobsJobIdItems(c *gin.Context, jobId int64, params openapi.GetV1VmsBulkOperationJobsJobIdItemsParams) {
	s.vmsBulkOperationJobs.GetV1VmsBulkOperationJobsJobIdItems(c, jobId, params)
}
func (s *Server) PostV1VmsDvrsImportJobs(c *gin.Context) {
	s.vmsDvrSync.PostV1VmsDvrsImportJobs(c)
}
func (s *Server) PostV1SystemWebhooksEndpointIdTest(c *gin.Context, endpointId int64) {
	s.systemWebhook.PostV1SystemWebhooksEndpointIdTest(c, endpointId)
}
func (s *Server) PostV1SystemWebhooksDeliveriesDeliveryIdRetry(c *gin.Context, deliveryId int64) {
	s.systemWebhook.PostV1SystemWebhooksDeliveriesDeliveryIdRetry(c, deliveryId)
}
func (s *Server) GetV1SystemEngineRoutingDrainConfig(c *gin.Context) {
	s.systemEngineRouting.GetV1SystemEngineRoutingDrainConfig(c)
}
func (s *Server) GetV1SystemEngineRoutingDrainStatus(c *gin.Context) {
	s.systemEngineRouting.GetV1SystemEngineRoutingDrainStatus(c)
}
func (s *Server) GetV1SystemMediaConversionConfig(c *gin.Context) {
	s.systemMediaConversion.GetV1SystemMediaConversionConfig(c)
}
func (s *Server) GetV1VmsEvidence(c *gin.Context, params openapi.GetV1VmsEvidenceParams) {
	s.vmsEvidence.GetV1VmsEvidence(c, params)
}
func (s *Server) GetV1VmsEvidenceKindId(c *gin.Context, kind openapi.EvidenceArtifactKind, id int64) {
	s.vmsEvidence.GetV1VmsEvidenceKindId(c, string(kind), id)
}
func (s *Server) GetV1VmsEvidenceKindIdDownload(c *gin.Context, kind openapi.EvidenceArtifactKind, id int64) {
	s.vmsEvidence.GetV1VmsEvidenceKindIdDownload(c, string(kind), id)
}
func (s *Server) PostV1SystemEngineRoutingDrainEvacuationStart(c *gin.Context) {
	s.systemEngineRouting.PostV1SystemEngineRoutingDrainEvacuationStart(c)
}
func (s *Server) PostV1SystemEngineRoutingDrainEvacuationFinish(c *gin.Context) {
	s.systemEngineRouting.PostV1SystemEngineRoutingDrainEvacuationFinish(c)
}
func (s *Server) PostV1SystemEngineRoutingDrainEvacuationAbort(c *gin.Context) {
	s.systemEngineRouting.PostV1SystemEngineRoutingDrainEvacuationAbort(c)
}
func (s *Server) PostV1SystemEngineRoutingDrainEvacuationAdvance(c *gin.Context) {
	s.systemEngineRouting.PostV1SystemEngineRoutingDrainEvacuationAdvance(c)
}
func (s *Server) PostV1SystemEngineRoutingDrainEvacuationReadyForStop(c *gin.Context) {
	s.systemEngineRouting.PostV1SystemEngineRoutingDrainEvacuationReadyForStop(c)
}
func (s *Server) PostV1DatabaseUsers(c *gin.Context) { s.iamUser.PostV1DatabaseUsers(c) }
func (s *Server) DeleteV1DatabaseUsersId(c *gin.Context, id int64) {
	s.iamUser.DeleteV1DatabaseUsersId(c, id)
}
func (s *Server) GetV1DatabaseUsersId(c *gin.Context, id int64) {
	s.iamUser.GetV1DatabaseUsersId(c, id)
}
func (s *Server) PatchV1DatabaseUsersId(c *gin.Context, id int64) {
	s.iamUser.PatchV1DatabaseUsersId(c, id)
}
func (s *Server) PostV1SystemAlertsAlertIdAcknowledge(c *gin.Context, alertId int64) {
	s.systemAlert.PostV1SystemAlertsAlertIdAcknowledge(c, alertId)
}
func (s *Server) PostV1SystemEventsEventIdAcknowledge(c *gin.Context, eventId int64) {
	s.systemAlert.PostV1SystemEventsEventIdAcknowledge(c, eventId)
}
func (s *Server) PostV1SystemAlertsAlertIdResolve(c *gin.Context, alertId int64) {
	s.systemAlert.PostV1SystemAlertsAlertIdResolve(c, alertId)
}
func (s *Server) PostV1SystemEventsEventIdResolve(c *gin.Context, eventId int64) {
	s.systemAlert.PostV1SystemEventsEventIdResolve(c, eventId)
}
func (s *Server) PostV1SystemExternalEvents(c *gin.Context) {
	s.systemAlert.PostV1SystemExternalEvents(c)
}
func (s *Server) PostV1SystemWebhooks(c *gin.Context) {
	s.systemWebhook.PostV1SystemWebhooks(c)
}
func (s *Server) PutV1SystemAlertingMaintenanceConfig(c *gin.Context) {
	s.systemAlertingConfig.PutV1SystemAlertingMaintenanceConfig(c)
}
func (s *Server) PatchV1SystemWebhooksEndpointId(c *gin.Context, endpointId int64) {
	s.systemWebhook.PatchV1SystemWebhooksEndpointId(c, endpointId)
}
func (s *Server) DeleteV1SystemWebhooksEndpointId(c *gin.Context, endpointId int64) {
	s.systemWebhook.DeleteV1SystemWebhooksEndpointId(c, endpointId)
}
func (s *Server) PutV1SystemEngineRoutingDrainConfig(c *gin.Context) {
	s.systemEngineRouting.PutV1SystemEngineRoutingDrainConfig(c)
}
func (s *Server) PutV1SystemMediaConversionConfig(c *gin.Context) {
	s.systemMediaConversion.PutV1SystemMediaConversionConfig(c)
}
func (s *Server) PostV1VmsDvrDvrIdDownloadTimeStart(c *gin.Context, dvrId int64) {
	s.vmsDownload.PostV1VmsDvrDvrIdDownloadTimeStart(c, dvrId)
}
func (s *Server) GetV1VmsCameraGroups(c *gin.Context) {
	s.vmsCameraGroups.GetV1VmsCameraGroups(c)
}
func (s *Server) GetV1VmsCameraGroupsGroupIdPolicyCoverage(c *gin.Context, groupId int64) {
	s.vmsCameraGroups.GetV1VmsCameraGroupsGroupIdPolicyCoverage(c, groupId)
}
func (s *Server) PostV1VmsCameraGroups(c *gin.Context) {
	s.vmsCameraGroups.PostV1VmsCameraGroups(c)
}
func (s *Server) PatchV1VmsCameraGroupsGroupId(c *gin.Context, groupId int64) {
	s.vmsCameraGroups.PatchV1VmsCameraGroupsGroupId(c, groupId)
}
func (s *Server) DeleteV1VmsCameraGroupsGroupId(c *gin.Context, groupId int64) {
	s.vmsCameraGroups.DeleteV1VmsCameraGroupsGroupId(c, groupId)
}
func (s *Server) PostV1VmsCameraGroupsGroupIdCameraBatchUpdate(c *gin.Context, groupId int64) {
	s.vmsCameraGroups.PostV1VmsCameraGroupsGroupIdCameraBatchUpdate(c, groupId)
}
func (s *Server) PostV1VmsCameraGroupsGroupIdCameraBatchUpdateJobs(c *gin.Context, groupId int64) {
	s.vmsCameraGroups.PostV1VmsCameraGroupsGroupIdCameraBatchUpdateJobs(c, groupId)
}
func (s *Server) PostV1VmsCameraGroupsGroupIdRecordingScheduleBatchUpsert(c *gin.Context, groupId int64) {
	s.vmsCameraGroups.PostV1VmsCameraGroupsGroupIdRecordingScheduleBatchUpsert(c, groupId)
}
func (s *Server) PostV1VmsCameraGroupsGroupIdRecordingScheduleBatchUpsertJobs(c *gin.Context, groupId int64) {
	s.vmsCameraGroups.PostV1VmsCameraGroupsGroupIdRecordingScheduleBatchUpsertJobs(c, groupId)
}
func (s *Server) PostV1VmsCameraGroupsGroupIdRecordingProfileApply(c *gin.Context, groupId int64) {
	s.vmsCameraGroups.PostV1VmsCameraGroupsGroupIdRecordingProfileApply(c, groupId)
}
func (s *Server) PostV1VmsCameraGroupsGroupIdRecordingProfileApplyJobs(c *gin.Context, groupId int64) {
	s.vmsCameraGroups.PostV1VmsCameraGroupsGroupIdRecordingProfileApplyJobs(c, groupId)
}
func (s *Server) GetV1VmsRecordingProfiles(c *gin.Context) {
	s.vmsRecordingProfiles.GetV1VmsRecordingProfiles(c)
}
func (s *Server) PostV1VmsRecordingProfiles(c *gin.Context) {
	s.vmsRecordingProfiles.PostV1VmsRecordingProfiles(c)
}
func (s *Server) PatchV1VmsRecordingProfilesProfileId(c *gin.Context, profileId int64) {
	s.vmsRecordingProfiles.PatchV1VmsRecordingProfilesProfileId(c, profileId)
}
func (s *Server) PostV1VmsRecordingProfilesProfileIdApplyCamera(c *gin.Context, profileId int64) {
	s.vmsRecordingProfiles.PostV1VmsRecordingProfilesProfileIdApplyCamera(c, profileId)
}
func (s *Server) DeleteV1VmsRecordingProfilesProfileId(c *gin.Context, profileId int64) {
	s.vmsRecordingProfiles.DeleteV1VmsRecordingProfilesProfileId(c, profileId)
}
func (s *Server) GetV1VmsRecordingPolicy(c *gin.Context) {
	s.vmsRecordingPolicy.GetV1VmsRecordingPolicy(c)
}
func (s *Server) GetV1VmsRecordingRecovery(c *gin.Context, params openapi.GetV1VmsRecordingRecoveryParams) {
	s.vmsRecordingSchedules.GetV1VmsRecordingRecovery(c, params)
}
func (s *Server) PutV1VmsRecordingRecovery(c *gin.Context) {
	s.vmsRecordingSchedules.PutV1VmsRecordingRecovery(c)
}
func (s *Server) GetV1VmsRecordingCoverage(c *gin.Context, params openapi.GetV1VmsRecordingCoverageParams) {
	s.vmsRecordingSchedules.GetV1VmsRecordingCoverage(c, params)
}
func (s *Server) GetV1VmsRecordingSchedules(c *gin.Context, params openapi.GetV1VmsRecordingSchedulesParams) {
	s.vmsRecordingSchedules.GetV1VmsRecordingSchedules(c, params)
}
func (s *Server) PostV1VmsRecordingSchedules(c *gin.Context) {
	s.vmsRecordingSchedules.PostV1VmsRecordingSchedules(c)
}
func (s *Server) PatchV1VmsRecordingSchedulesScheduleId(c *gin.Context, scheduleId int64) {
	s.vmsRecordingSchedules.PatchV1VmsRecordingSchedulesScheduleId(c, scheduleId)
}
func (s *Server) DeleteV1VmsRecordingSchedulesScheduleId(c *gin.Context, scheduleId int64) {
	s.vmsRecordingSchedules.DeleteV1VmsRecordingSchedulesScheduleId(c, scheduleId)
}
func (s *Server) PutV1VmsRecordingPolicy(c *gin.Context) {
	s.vmsRecordingPolicy.PutV1VmsRecordingPolicy(c)
}
func (s *Server) PostV1VmsDvrDvrIdSyncApply(c *gin.Context, dvrId int64) {
	s.vmsDvrSync.PostV1VmsDvrDvrIdSyncApply(c, dvrId)
}
func (s *Server) PostV1VmsDvrsSyncPreviewJobs(c *gin.Context) {
	s.vmsDvrSync.PostV1VmsDvrsSyncPreviewJobs(c)
}
func (s *Server) PostV1VmsDvrsSyncApplyJobs(c *gin.Context) {
	s.vmsDvrSync.PostV1VmsDvrsSyncApplyJobs(c)
}
func (s *Server) PostV1VmsDvrDvrIdSyncPreview(c *gin.Context, dvrId int64) {
	s.vmsDvrSync.PostV1VmsDvrDvrIdSyncPreview(c, dvrId)
}
func (s *Server) GetV1VmsLiveWallLayouts(c *gin.Context) {
	s.vmsLiveWallLayouts.GetV1VmsLiveWallLayouts(c)
}
func (s *Server) PostV1VmsLiveWallLayouts(c *gin.Context) {
	s.vmsLiveWallLayouts.PostV1VmsLiveWallLayouts(c)
}
func (s *Server) PatchV1VmsLiveWallLayoutsLayoutId(c *gin.Context, layoutId int64) {
	s.vmsLiveWallLayouts.PatchV1VmsLiveWallLayoutsLayoutId(c, layoutId)
}
func (s *Server) DeleteV1VmsLiveWallLayoutsLayoutId(c *gin.Context, layoutId int64) {
	s.vmsLiveWallLayouts.DeleteV1VmsLiveWallLayoutsLayoutId(c, layoutId)
}
func (s *Server) PostV1VmsDvrDvrIdPeriodRecordingRequests(c *gin.Context, dvrId int64) {
	s.vmsPeriodRequests.PostV1VmsDvrDvrIdPeriodRecordingRequests(c, dvrId)
}
func (s *Server) PostV1VmsDvrDvrIdTimelineRecoveries(c *gin.Context, dvrId int64) {
	s.vmsPeriodRequests.PostV1VmsDvrDvrIdTimelineRecoveries(c, dvrId)
}
func (s *Server) GetV1VmsPeriodRecordingRequests(c *gin.Context, params openapi.GetV1VmsPeriodRecordingRequestsParams) {
	s.vmsPeriodRequests.GetV1VmsPeriodRecordingRequests(c, params)
}
func (s *Server) GetV1VmsPeriodRecordingRequestsRequestId(c *gin.Context, requestId int64) {
	s.vmsPeriodRequests.GetV1VmsPeriodRecordingRequestsRequestId(c, requestId)
}
func (s *Server) GetV1VmsReplays(c *gin.Context, params openapi.GetV1VmsReplaysParams) {
	s.vmsReplays.GetV1VmsReplays(c, params)
}
func (s *Server) GetV1VmsReplaysReplaySessionId(c *gin.Context, replaySessionId int64) {
	s.vmsReplays.GetV1VmsReplaysReplaySessionId(c, replaySessionId)
}
func (s *Server) PostV1VmsReplaysReplaySessionIdConvert(c *gin.Context, replaySessionId int64) {
	s.vmsReplays.PostV1VmsReplaysReplaySessionIdConvert(c, replaySessionId)
}
func (s *Server) GetV1VmsReplaysReplaySessionIdPlayback(c *gin.Context, replaySessionId int64) {
	s.vmsReplays.GetV1VmsReplaysReplaySessionIdPlayback(c, replaySessionId)
}
func (s *Server) HeadV1VmsReplaysReplaySessionIdPlayback(c *gin.Context, replaySessionId int64) {
	s.vmsReplays.GetV1VmsReplaysReplaySessionIdPlayback(c, replaySessionId)
}
func (s *Server) GetV1VmsReplaysReplaySessionIdClip(c *gin.Context, replaySessionId int64, params openapi.GetV1VmsReplaysReplaySessionIdClipParams) {
	s.vmsReplays.GetV1VmsReplaysReplaySessionIdClip(c, replaySessionId, params)
}
func (s *Server) GetV1VmsReplaysReplaySessionIdExport(c *gin.Context, replaySessionId int64, params openapi.GetV1VmsReplaysReplaySessionIdExportParams) {
	s.vmsReplays.GetV1VmsReplaysReplaySessionIdExport(c, replaySessionId, params)
}
func (s *Server) GetV1VmsReplaysReplaySessionIdSnapshot(c *gin.Context, replaySessionId int64, params openapi.GetV1VmsReplaysReplaySessionIdSnapshotParams) {
	s.vmsReplays.GetV1VmsReplaysReplaySessionIdSnapshot(c, replaySessionId, params)
}
func (s *Server) PostV1VmsReplaysRecover(c *gin.Context) {
	s.vmsReplays.PostV1VmsReplaysRecover(c)
}
func (s *Server) PostV1VmsDvrDvrIdRecordingsStart(c *gin.Context, dvrId int64) {
	s.vmsRecordings.PostV1VmsDvrDvrIdRecordingsStart(c, dvrId)
}
func (s *Server) GetV1VmsRecordings(c *gin.Context, params openapi.GetV1VmsRecordingsParams) {
	s.vmsRecordings.GetV1VmsRecordings(c, params)
}
func (s *Server) GetV1VmsRecordingsRecordingId(c *gin.Context, recordingId int64) {
	s.vmsRecordings.GetV1VmsRecordingsRecordingId(c, recordingId)
}
func (s *Server) PostV1VmsRecordingsRecordingIdConvert(c *gin.Context, recordingId int64) {
	s.vmsRecordings.PostV1VmsRecordingsRecordingIdConvert(c, recordingId)
}
func (s *Server) GetV1VmsRecordingsRecordingIdPlayback(c *gin.Context, recordingId int64) {
	s.vmsRecordings.GetV1VmsRecordingsRecordingIdPlayback(c, recordingId)
}
func (s *Server) HeadV1VmsRecordingsRecordingIdPlayback(c *gin.Context, recordingId int64) {
	s.vmsRecordings.GetV1VmsRecordingsRecordingIdPlayback(c, recordingId)
}
func (s *Server) GetV1VmsRecordingsRecordingIdClip(c *gin.Context, recordingId int64, params openapi.GetV1VmsRecordingsRecordingIdClipParams) {
	s.vmsRecordings.GetV1VmsRecordingsRecordingIdClip(c, recordingId, params)
}
func (s *Server) GetV1VmsRecordingsRecordingIdExport(c *gin.Context, recordingId int64, params openapi.GetV1VmsRecordingsRecordingIdExportParams) {
	s.vmsRecordings.GetV1VmsRecordingsRecordingIdExport(c, recordingId, params)
}
func (s *Server) GetV1VmsRecordingsRecordingIdSnapshot(c *gin.Context, recordingId int64, params openapi.GetV1VmsRecordingsRecordingIdSnapshotParams) {
	s.vmsRecordings.GetV1VmsRecordingsRecordingIdSnapshot(c, recordingId, params)
}
func (s *Server) PostV1VmsRecordingsRecover(c *gin.Context) {
	s.vmsRecordings.PostV1VmsRecordingsRecover(c)
}
func (s *Server) PostV1VmsDvrDvrIdStreamsStart(c *gin.Context, dvrId int64) {
	s.vmsStreams.PostV1VmsDvrDvrIdStreamsStart(c, dvrId)
}
func (s *Server) GetV1VmsStreams(c *gin.Context, params openapi.GetV1VmsStreamsParams) {
	s.vmsStreams.GetV1VmsStreams(c, params)
}
func (s *Server) GetV1VmsStreamsSessionId(c *gin.Context, sessionId int64) {
	s.vmsStreams.GetV1VmsStreamsSessionId(c, sessionId)
}
func (s *Server) GetV1VmsStreamsSessionIdPlayer(c *gin.Context, sessionId int64, params openapi.GetV1VmsStreamsSessionIdPlayerParams) {
	s.vmsStreams.GetV1VmsStreamsSessionIdPlayer(c, sessionId, params)
}
func (s *Server) PostV1VmsStreamsHeartbeat(c *gin.Context) {
	s.vmsStreams.PostV1VmsStreamsHeartbeat(c)
}
func (s *Server) PostV1VmsStreamsHeartbeatBatch(c *gin.Context) {
	s.vmsStreams.PostV1VmsStreamsHeartbeatBatch(c)
}
func (s *Server) PostV1VmsStreamsRecover(c *gin.Context) {
	s.vmsStreams.PostV1VmsStreamsRecover(c)
}
func (s *Server) PostV1VmsStreamsSwitch(c *gin.Context) {
	s.vmsStreams.PostV1VmsStreamsSwitch(c)
}
func (s *Server) PostV1VmsStreamsStop(c *gin.Context) {
	s.vmsStreams.PostV1VmsStreamsStop(c)
}
func (s *Server) PostV1VmsStreamsStopBatch(c *gin.Context) {
	s.vmsStreams.PostV1VmsStreamsStopBatch(c)
}
