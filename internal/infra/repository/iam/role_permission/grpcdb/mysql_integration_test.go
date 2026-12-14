//go:build integration

package grpcdb

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	iamusecase "github.com/macielcr7/vms-gateway/internal/application/usecase/iam"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	"github.com/macielcr7/vms-gateway/internal/domain/entity/iam/permission"
	iamstatus "github.com/macielcr7/vms-gateway/internal/domain/entity/iam/status"
	permissiongrpcdb "github.com/macielcr7/vms-gateway/internal/infra/repository/iam/permission/grpcdb"
	grpcdbshared "github.com/macielcr7/vms-gateway/internal/infra/repository/shared/grpcdb"
	"github.com/macielcr7/vms-gateway/internal/infra/service/shared/rbac"
	iampb "github.com/macielcr7/vms-proto-go/gen/database/iam"
)

const refreshFixtureActivePermissions = 250

func TestMySQLRolePermissionRefresh(t *testing.T) {
	var traffic refreshTraffic
	client := newRolePermissionSmokeClient(t, grpc.WithUnaryInterceptor(traffic.count))
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	rctx := requestcontext.RequestContext{RequestID: "rbac-refresh-smoke"}
	fixture := seedRolePermissions(t, ctx, client.IAM, refreshFixtureActivePermissions)
	repo := New(client)

	_, err := client.IAM.ListActiveRolePermissionKeys(ctx, &iampb.ListActiveRolePermissionKeysRequest{})
	require.Equal(t, codes.InvalidArgument, status.Code(err))

	metricsURL := os.Getenv("VMS_DATABASE_SMOKE_METRICS_URL")
	measure := func(name string, load func(context.Context, requestcontext.RequestContext, uint64) (map[string]struct{}, error)) refreshTraffic {
		t.Helper()
		traffic = refreshTraffic{}
		before := rolePermissionSelectCount(t, ctx, metricsURL)
		keys, err := load(ctx, rctx, fixture.roleID)
		require.NoError(t, err)
		require.Equal(t, fixture.activeKeys, keys)
		if metricsURL != "" {
			queries := rolePermissionSelectCount(t, ctx, metricsURL) - before
			want := traffic.calls
			if name == "legacy" {
				want *= 2
			}
			require.Equal(t, want, queries)
			t.Logf("%s: %d gRPC calls, %d MySQL SELECTs, %d protobuf bytes", name, traffic.calls, queries, traffic.protobufBytes)
		} else {
			t.Logf("%s: %d gRPC calls, %d protobuf bytes", name, traffic.calls, traffic.protobufBytes)
		}
		return traffic
	}
	legacy := measure("legacy", repo.listPermissionsForRoleLegacy)
	projection := measure("projection", repo.ListPermissionsForRole)
	require.GreaterOrEqual(t, legacy.calls, 6)
	require.Equal(t, 1, projection.calls)
	require.Less(t, projection.protobufBytes, legacy.protobufBytes)

	t.Run("cache invalidation", func(t *testing.T) {
		checker := rbac.NewChecker(repo, time.Hour)
		usecase := iamusecase.Usecase{RBACCache: checker, Permissions: permissiongrpcdb.New(client), RolePermissions: repo}
		now := time.Now()
		check := func(roleID uint64, key string, want bool) {
			t.Helper()
			allowed, err := checker.HasPermission(ctx, rctx, roleID, key, now)
			require.NoError(t, err)
			require.Equal(t, want, allowed)
		}
		traffic = refreshTraffic{}
		check(fixture.roleID, fixture.firstKey, true)
		check(fixture.roleID, fixture.otherKey, false)
		check(fixture.otherRoleID, fixture.otherKey, true)
		require.Equal(t, 2, traffic.calls)

		inactive := iamstatus.EntityStatusInactive
		_, err := usecase.UpdatePermission(ctx, rctx, fixture.firstPermissionID, permission.PermissionPatch{Status: &inactive})
		require.NoError(t, err)
		traffic = refreshTraffic{}
		check(fixture.roleID, fixture.firstKey, false)
		check(fixture.otherRoleID, fixture.otherKey, true)
		require.Equal(t, 1, traffic.calls)
	})
}

func BenchmarkMySQLRolePermissionRefresh(b *testing.B) {
	client := newRolePermissionSmokeClient(b)
	fixture := seedRolePermissions(b, b.Context(), client.IAM, refreshFixtureActivePermissions)
	repo := New(client)
	rctx := requestcontext.RequestContext{RequestID: "rbac-refresh-smoke"}
	for _, path := range []struct {
		name string
		load func(context.Context, requestcontext.RequestContext, uint64) (map[string]struct{}, error)
	}{
		{"legacy", repo.listPermissionsForRoleLegacy},
		{"projection", repo.ListPermissionsForRole},
	} {
		b.Run(path.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				keys, err := path.load(b.Context(), rctx, fixture.roleID)
				if err != nil || len(keys) != refreshFixtureActivePermissions {
					b.Fatalf("refresh returned %d keys: %v", len(keys), err)
				}
			}
		})
	}
}

type refreshTraffic struct {
	calls         int
	protobufBytes int
}

func (m *refreshTraffic) count(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoke grpc.UnaryInvoker, opts ...grpc.CallOption) error {
	err := invoke(ctx, method, req, reply, cc, opts...)
	if err == nil {
		switch method {
		case iampb.VmsDatabaseIamService_ListRolePermissions_FullMethodName,
			iampb.VmsDatabaseIamService_ListPermissions_FullMethodName,
			iampb.VmsDatabaseIamService_ListActiveRolePermissionKeys_FullMethodName:
			m.calls++
			m.protobufBytes += proto.Size(req.(proto.Message)) + proto.Size(reply.(proto.Message))
		}
	}
	return err
}

func newRolePermissionSmokeClient(t testing.TB, opts ...grpc.DialOption) *grpcdbshared.Client {
	t.Helper()
	addr := os.Getenv("VMS_DATABASE_SMOKE_GRPC_ADDR")
	if addr == "" {
		t.Skip("requires a Database gRPC server backed by a migrated MySQL fixture")
	}
	opts = append(opts, grpc.WithTransportCredentials(insecure.NewCredentials()))
	conn, err := grpc.NewClient(addr, opts...)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, conn.Close()) })
	return &grpcdbshared.Client{IAM: iampb.NewVmsDatabaseIamServiceClient(conn)}
}

type rolePermissionsFixture struct {
	roleID            uint64
	otherRoleID       uint64
	firstPermissionID uint64
	firstKey          string
	otherKey          string
	activeKeys        map[string]struct{}
}

func seedRolePermissions(t testing.TB, ctx context.Context, iam iampb.VmsDatabaseIamServiceClient, activeCount int) rolePermissionsFixture {
	t.Helper()
	fixture := rolePermissionsFixture{activeKeys: make(map[string]struct{}, activeCount)}
	permissionIDs := make([]uint64, 0, activeCount+2)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		for _, id := range []uint64{fixture.roleID, fixture.otherRoleID} {
			if id != 0 {
				_, err := iam.DeleteRole(ctx, &iampb.DeleteRoleRequest{RoleId: id})
				require.NoError(t, err)
			}
		}
		for _, id := range permissionIDs {
			_, err := iam.DeletePermission(ctx, &iampb.DeletePermissionRequest{PermissionId: id})
			require.NoError(t, err)
		}
	})

	prefix := fmt.Sprintf("rbac_fixture_%d", time.Now().UnixNano())
	// Existing effective-permission policy filters a grant by permission status.
	role, err := iam.CreateRole(ctx, &iampb.CreateRoleRequest{Name: prefix, Status: iampb.EntityStatus_ENTITY_STATUS_INACTIVE})
	require.NoError(t, err)
	fixture.roleID = role.GetRole().GetId()
	other, err := iam.CreateRole(ctx, &iampb.CreateRoleRequest{Name: prefix + "_other", Status: iampb.EntityStatus_ENTITY_STATUS_ACTIVE})
	require.NoError(t, err)
	fixture.otherRoleID = other.GetRole().GetId()

	for i := range activeCount + 2 {
		roleID := fixture.roleID
		st := iampb.EntityStatus_ENTITY_STATUS_ACTIVE
		key := fmt.Sprintf("%s.view.%04d", prefix, i)
		switch i {
		case activeCount:
			st = iampb.EntityStatus_ENTITY_STATUS_INACTIVE
		case activeCount + 1:
			roleID = fixture.otherRoleID
			fixture.otherKey = key
		default:
			fixture.activeKeys[key] = struct{}{}
		}
		created, err := iam.CreatePermission(ctx, &iampb.CreatePermissionRequest{
			Permission: key, Status: st, Description: "Synthetic permission for the RBAC refresh fixture",
		})
		require.NoError(t, err)
		id := created.GetPermission().GetId()
		permissionIDs = append(permissionIDs, id)
		if i == 0 {
			fixture.firstKey, fixture.firstPermissionID = key, id
		}
		_, err = iam.CreateRolePermission(ctx, &iampb.CreateRolePermissionRequest{RoleId: roleID, PermissionId: id})
		require.NoError(t, err)
	}
	return fixture
}

func rolePermissionSelectCount(t *testing.T, ctx context.Context, metricsURL string) int {
	t.Helper()
	if metricsURL == "" {
		return 0
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, metricsURL, nil)
	require.NoError(t, err)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var count int
	lines := bufio.NewScanner(resp.Body)
	for lines.Scan() {
		line := lines.Text()
		if strings.HasPrefix(line, "vms_database_repository_query_seconds_count{") &&
			(strings.Contains(line, `statement="select_role_permissions"`) || strings.Contains(line, `statement="select_permissions"`)) &&
			(strings.Contains(line, `repository="iam_role_permission"`) || strings.Contains(line, `repository="iam_permission"`)) {
			value, err := strconv.ParseFloat(strings.Fields(line)[1], 64)
			require.NoError(t, err)
			count += int(value)
		}
	}
	require.NoError(t, lines.Err())
	return count
}
