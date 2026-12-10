package router

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	vmsops "github.com/macielcr7/vms-gateway/internal/application/usecase/vms-ops"
	"github.com/macielcr7/vms-gateway/internal/config"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	evidenceartifact "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/evidence_artifact"
	evidenceartifactrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/evidence_artifact"
	apihandler "github.com/macielcr7/vms-gateway/internal/infra/api/handler"
	apishared "github.com/macielcr7/vms-gateway/internal/infra/api/handler/shared"
	vmsshared "github.com/macielcr7/vms-gateway/internal/infra/api/handler/vms/shared"
	s3storage "github.com/macielcr7/vms-gateway/internal/infra/storage/s3"
)

type evidenceTestBucket struct {
	mu      sync.Mutex
	objects map[string][]byte
	reads   int
}

func (b *evidenceTestBucket) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b.mu.Lock()
	defer b.mu.Unlock()
	switch r.Method {
	case http.MethodPut:
		if !strings.HasPrefix(r.URL.Path, "/media/raw/evidence/s3/") || r.Header.Get("If-None-Match") != "*" {
			http.Error(w, "invalid evidence write", http.StatusBadRequest)
			return
		}
		if _, exists := b.objects[r.URL.Path]; exists {
			w.WriteHeader(http.StatusPreconditionFailed)
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil || len(body) == 0 || int64(len(body)) != r.ContentLength {
			http.Error(w, "incomplete artifact body", http.StatusBadRequest)
			return
		}
		b.objects[r.URL.Path] = body
	case http.MethodGet, http.MethodHead:
		b.reads++
		if r.Method == http.MethodGet && (r.Header.Get("Range") == "" || r.Header.Get("If-Match") != `"fixture"`) {
			http.Error(w, "unbounded or unpinned read", http.StatusBadRequest)
			return
		}
		body, exists := b.objects[r.URL.Path]
		if !exists {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("ETag", `"fixture"`)
		http.ServeContent(w, r, r.URL.Path, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), bytes.NewReader(body))
	case http.MethodDelete:
		delete(b.objects, r.URL.Path)
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (b *evidenceTestBucket) countReads() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.reads
}

type routeEvidenceRepository struct {
	evidenceartifactrepo.Repository
	bucket *evidenceTestBucket
	items  []evidenceartifact.EvidenceArtifact
}

func (repo *routeEvidenceRepository) CreateEvidenceArtifact(_ context.Context, rctx requestcontext.RequestContext, p evidenceartifactrepo.CreateParams) (evidenceartifact.EvidenceArtifact, error) {
	repo.bucket.mu.Lock()
	size := len(repo.bucket.objects["/media/raw/"+p.FilePath])
	repo.bucket.mu.Unlock()
	if size == 0 || uint64(size) != p.FileSize || rctx.UserID != p.UserID || p.Status != "completed" {
		return evidenceartifact.EvidenceArtifact{}, fmt.Errorf("incomplete evidence registration")
	}
	item := evidenceartifact.EvidenceArtifact{
		ID: uint64(len(repo.items) + 1), Kind: p.Kind, AssetKind: p.AssetKind, AssetID: p.AssetID, UserID: p.UserID,
		Status: p.Status, FileName: p.FileName, FilePath: p.FilePath, FileSize: p.FileSize, ContentType: p.ContentType,
		CreatedAt: time.Now(),
	}
	repo.items = append(repo.items, item)
	return item, nil
}

func (repo *routeEvidenceRepository) GetEvidenceArtifact(_ context.Context, rctx requestcontext.RequestContext, kind string, id uint64) (evidenceartifact.EvidenceArtifact, error) {
	if rctx.UserID != 2 || id == 0 || id > uint64(len(repo.items)) || repo.items[id-1].Kind != kind {
		return evidenceartifact.EvidenceArtifact{}, interfaces.ErrNotFound
	}
	return repo.items[id-1], nil
}

type evidenceRouteRBAC struct{ allowEvidence bool }

func (r evidenceRouteRBAC) HasPermission(_ context.Context, _ requestcontext.RequestContext, _ uint64, permission string, _ time.Time) (bool, error) {
	return permission == "recordings.read" || permission == "replays.read" || (r.allowEvidence && permission == "evidence.read"), nil
}

func serveEvidenceTestRequest(handler http.Handler, path, token, byteRange string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if byteRange != "" {
		req.Header.Set("Range", byteRange)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, req)
	return response
}

func TestEvidenceS3GenerationAndDownloadAcrossGatewayInstances(t *testing.T) {
	ffmpegBin, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not installed")
	}
	gin.SetMode(gin.TestMode)
	t.Setenv("AWS_ACCESS_KEY_ID", "test-access")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "test-secret")
	samplePath := filepath.Join(t.TempDir(), "fixture.mp4")
	output, err := exec.CommandContext(t.Context(), ffmpegBin, "-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "color=c=blue:s=160x120:d=1", "-threads", "1",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", samplePath).CombinedOutput()
	require.NoError(t, err, "%s", output)
	source, err := os.ReadFile(samplePath)
	require.NoError(t, err)
	bucket := &evidenceTestBucket{objects: map[string][]byte{
		"/media/raw/recordings/7.mp4": source, "/media/raw/replays/8.mp4": source,
	}}
	s3HTTP := httptest.NewServer(bucket)
	t.Cleanup(s3HTTP.Close)
	openStore := func() *s3storage.PlaybackStore {
		t.Helper()
		store, err := s3storage.NewPlaybackStore(t.Context(), s3storage.Config{
			Bucket: "media", Prefix: "raw", Region: "us-east-1", Endpoint: s3HTTP.URL, ForcePathStyle: true,
		})
		require.NoError(t, err)
		return store
	}
	repo := &routeEvidenceRepository{bucket: bucket}
	cfg := config.Config{MediaStorageDriver: "local", MediaPlaybackStorageDriver: "s3", MediaEvidenceRetention: time.Hour}
	deps := apishared.Dependencies{
		TokenVerifier: playbackTokenVerifier{}, AuthSessions: playbackAuthSessions{}, RBAC: evidenceRouteRBAC{allowEvidence: true},
		VmsUC: vmsops.Usecase{Recordings: playbackRecordings{}, ReplaySessions: playbackReplays{}, EvidenceArtifacts: repo},
	}
	createGateway := func(deps apishared.Dependencies) http.Handler {
		return NewEngine(cfg, deps, apihandler.New(cfg, deps))
	}
	store := openStore()
	tempDir := t.TempDir()
	producerDeps := deps
	producerDeps.MediaPlaybackStore, producerDeps.MediaEvidenceStore = store, store
	producerDeps.MediaGenerator = vmsshared.NewMediaGenerator(vmsshared.MediaGenerationConfig{
		StorageDriver: cfg.PlaybackStorageDriver(), Source: store, FFmpegBin: ffmpegBin, TempDir: tempDir,
	})
	producer := createGateway(producerDeps)

	var generated [][]byte
	for _, target := range []struct{ path, kind string }{
		{"/v1/vms/recordings/7", "recording"},
		{"/v1/vms/replays/8", "replay"},
	} {
		for _, artifact := range []struct{ kind, query, mime string }{
			{"snapshot", "?at_seconds=0.25", "image/png"},
			{"clip", "?start_seconds=0&end_seconds=0.75", "video/mp4"},
			{"export", "?snapshot_at_seconds=0.25&clip_start_seconds=0&clip_end_seconds=0.75", "application/zip"},
		} {
			before := bucket.countReads()
			response := serveEvidenceTestRequest(producer, target.path+"/"+artifact.kind+artifact.query, "token", "")
			require.Equal(t, http.StatusOK, response.Code, "%s %s: %s", target.kind, artifact.kind, response.Body)
			require.Equal(t, artifact.mime, response.Header().Get("Content-Type"))
			require.Equal(t, 2, bucket.countReads()-before, "generation reads the source once, including exports")
			item := repo.items[len(repo.items)-1]
			require.Equal(t, target.kind, item.AssetKind)
			require.Equal(t, artifact.kind, item.Kind)
			require.EqualValues(t, response.Body.Len(), item.FileSize)
			body := response.Body.Bytes()
			generated = append(generated, body)
			if artifact.kind == "export" {
				archive, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
				require.NoError(t, err)
				require.Len(t, archive.File, 3)
				require.Equal(t, "manifest.json", archive.File[0].Name)
			}
		}
	}
	entries, err := os.ReadDir(tempDir)
	require.NoError(t, err)
	require.Empty(t, entries)

	// A new gateway and SDK client read the shared artifacts without the producer's files.
	deps.MediaEvidenceStore = openStore()
	reader := createGateway(deps)
	for index, item := range repo.items {
		download := fmt.Sprintf("/v1/vms/evidence/%s/%d/download", item.Kind, item.ID)
		response := serveEvidenceTestRequest(reader, download, "token", "bytes=2-7")
		require.Equal(t, http.StatusPartialContent, response.Code)
		require.Equal(t, generated[index][2:8], response.Body.Bytes())
		require.Equal(t, item.ContentType, response.Header().Get("Content-Type"))
		require.Contains(t, response.Header().Get("Content-Disposition"), item.FileName)
	}

	before := bucket.countReads()
	path := "/v1/vms/evidence/snapshot/1/download"
	require.Equal(t, http.StatusUnauthorized, serveEvidenceTestRequest(reader, path, "", "").Code)
	deniedDeps := deps
	deniedDeps.RBAC = evidenceRouteRBAC{}
	require.Equal(t, http.StatusForbidden, serveEvidenceTestRequest(createGateway(deniedDeps), path, "token", "").Code)
	repo.items[0].CreatedAt = time.Now().Add(-2 * time.Hour)
	require.Equal(t, http.StatusNotFound, serveEvidenceTestRequest(reader, path, "token", "").Code)
	require.Equal(t, before, bucket.countReads(), "unauthorized and expired downloads must never reach S3")
}
