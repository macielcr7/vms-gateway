package shared

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	evidenceartifact "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/evidence_artifact"
	evidenceartifactrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/evidence_artifact"
)

func TestServeLocalSnapshot(t *testing.T) {
	t.Parallel()

	ffmpegBin, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not installed")
	}

	tempDir := t.TempDir()
	videoPath := filepath.Join(tempDir, "sample.mp4")
	createSampleMP4(t, ffmpegBin, videoPath)

	job := beginMediaJob(t, MediaGenerationConfig{
		StorageDriver: "local", BasePath: tempDir, FFmpegBin: ffmpegBin, SnapshotTimeout: 5 * time.Second,
	}, "sample.mp4")
	file, err := job.Snapshot(0.25, "recording-7")
	if err != nil {
		t.Fatal(err)
	}
	recorder := httptest.NewRecorder()
	if err := job.WriteDownload(recorder, file); err != nil {
		t.Fatal(err)
	}

	response := recorder.Result()
	if response.StatusCode != 200 {
		t.Fatalf("status = %d", response.StatusCode)
	}
	if got := response.Header.Get("Content-Type"); got != "image/png" {
		t.Fatalf("Content-Type = %q", got)
	}
	if got := response.Header.Get("Content-Disposition"); !strings.Contains(got, `filename="recording-7-snapshot-0_250s.png"`) {
		t.Fatalf("Content-Disposition = %q", got)
	}

	body := recorder.Body.Bytes()
	if len(body) < 8 {
		t.Fatalf("body too short: %d", len(body))
	}
	pngHeader := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}
	for index, expected := range pngHeader {
		if body[index] != expected {
			t.Fatalf("body[%d] = %v, want %v", index, body[index], expected)
		}
	}
}

func TestServeLocalSnapshotReturnsMissingFFmpeg(t *testing.T) {
	t.Parallel()

	tempDir := t.TempDir()
	videoPath := filepath.Join(tempDir, "sample.mp4")
	if err := os.WriteFile(videoPath, []byte("not used"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	job := beginMediaJob(t, MediaGenerationConfig{
		StorageDriver: "local", BasePath: tempDir, FFmpegBin: filepath.Join(tempDir, "missing-ffmpeg"),
		SnapshotTimeout: time.Second,
	}, "sample.mp4")
	_, err := job.Snapshot(0, "recording-7")
	if err == nil || err.Error() != "snapshot_ffmpeg_missing" {
		t.Fatalf("Snapshot() error = %v, want snapshot_ffmpeg_missing", err)
	}
}

func TestServeLocalClip(t *testing.T) {
	t.Parallel()

	ffmpegBin, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not installed")
	}

	tempDir := t.TempDir()
	videoPath := filepath.Join(tempDir, "sample.mp4")
	createSampleMP4(t, ffmpegBin, videoPath)

	job := beginMediaJob(t, MediaGenerationConfig{
		StorageDriver: "local", BasePath: tempDir, FFmpegBin: ffmpegBin,
		ClipTimeout: 10 * time.Second, MaxClipDuration: 5 * time.Second,
	}, "sample.mp4")
	file, err := job.Clip(0.1, 0.7, "recording-7")
	if err != nil {
		t.Fatal(err)
	}
	recorder := httptest.NewRecorder()
	if err := job.WriteDownload(recorder, file); err != nil {
		t.Fatal(err)
	}

	response := recorder.Result()
	if response.StatusCode != 200 {
		t.Fatalf("status = %d", response.StatusCode)
	}
	if got := response.Header.Get("Content-Type"); got != "video/mp4" {
		t.Fatalf("Content-Type = %q", got)
	}
	if got := response.Header.Get("Content-Disposition"); !strings.Contains(got, `filename="recording-7-clip-0_100s-0_700s.mp4"`) {
		t.Fatalf("Content-Disposition = %q", got)
	}

	body := recorder.Body.Bytes()
	if len(body) < 32 {
		t.Fatalf("body too short: %d", len(body))
	}
	if !bytes.Contains(body[:32], []byte("ftyp")) {
		t.Fatalf("body does not look like mp4 header")
	}
}

func TestServeLocalClipRejectsInvalidRange(t *testing.T) {
	t.Parallel()

	job := beginMediaJob(t, MediaGenerationConfig{StorageDriver: "local", BasePath: t.TempDir()}, "sample.mp4")
	_, err := job.Clip(1, 1, "recording-7")
	if err == nil || err.Error() != "clip_time_invalid" {
		t.Fatalf("Clip() error = %v, want clip_time_invalid", err)
	}
}

func TestServeLocalClipRejectsDurationOverLimit(t *testing.T) {
	t.Parallel()

	job := beginMediaJob(t, MediaGenerationConfig{StorageDriver: "local", BasePath: t.TempDir()}, "sample.mp4")
	_, err := job.Clip(0, 301, "recording-7")
	if err == nil || err.Error() != "clip_duration_exceeded" {
		t.Fatalf("Clip() error = %v, want default clip_duration_exceeded", err)
	}
}

func TestBuildEvidenceExportFile(t *testing.T) {
	t.Parallel()

	snapshotAt := 12.5
	clipStart := 8.0
	clipEnd := 22.0
	job := beginMediaJob(t, MediaGenerationConfig{}, "")
	snapshot := stageMediaTestFile(t, job, "snapshot.png", "image/png", "png")
	clip := stageMediaTestFile(t, job, "clip.mp4", "video/mp4", "mp4")
	exportFile, err := job.archive("recording-91-evidence", MediaEvidenceExportManifest{
		Version:           "v1",
		GeneratedAt:       "2026-03-31T12:00:00Z",
		ExportedByUserID:  44,
		AssetKind:         "recording",
		AssetID:           91,
		DvrID:             3,
		CameraID:          301,
		Status:            "completed",
		FilePath:          "recordings/91.mp4",
		PlaybackPath:      "recordings/91.mp4",
		SnapshotAtSeconds: &snapshotAt,
		ClipStartSeconds:  &clipStart,
		ClipEndSeconds:    &clipEnd,
	}, snapshot, clip)
	if err != nil {
		t.Fatal(err)
	}

	if exportFile.FileName != "recording-91-evidence.zip" {
		t.Fatalf("FileName = %q", exportFile.FileName)
	}
	if exportFile.ContentType != "application/zip" {
		t.Fatalf("ContentType = %q", exportFile.ContentType)
	}

	reader, err := zip.OpenReader(exportFile.path)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()

	if len(reader.File) != 3 {
		t.Fatalf("zip entries = %d", len(reader.File))
	}

	entries := map[string][]byte{}
	for _, file := range reader.File {
		handle, err := file.Open()
		if err != nil {
			t.Fatalf("file.Open() error = %v", err)
		}
		body, err := io.ReadAll(handle)
		_ = handle.Close()
		if err != nil {
			t.Fatalf("ReadAll() error = %v", err)
		}
		entries[file.Name] = body
	}

	var manifest MediaEvidenceExportManifest
	if err := json.Unmarshal(entries["manifest.json"], &manifest); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	if manifest.AssetID != 91 || manifest.AssetKind != "recording" {
		t.Fatalf("manifest = %+v", manifest)
	}
	if string(entries["snapshot.png"]) != "png" {
		t.Fatalf("snapshot entry = %q", string(entries["snapshot.png"]))
	}
	if string(entries["clip.mp4"]) != "mp4" {
		t.Fatalf("clip entry = %q", string(entries["clip.mp4"]))
	}
}

func TestPersistGeneratedLocalEvidenceFile(t *testing.T) {
	t.Parallel()

	basePath := t.TempDir()
	job := beginMediaJob(t, MediaGenerationConfig{}, "")
	file := stageMediaTestFile(t, job, "recording-9-snapshot-0_500s.png", "image/png", "png-body")
	var stored evidenceartifactrepo.CreateParams
	cfg := MediaEvidenceStorageConfig{StorageDriver: "local", BasePath: basePath}
	err := job.PublishEvidence(cfg, requestcontext.RequestContext{}, evidenceartifactrepo.CreateParams{Kind: "snapshot"}, file,
		func(_ context.Context, _ requestcontext.RequestContext, params evidenceartifactrepo.CreateParams) (evidenceartifact.EvidenceArtifact, error) {
			stored = params
			body, err := os.ReadFile(filepath.Join(basePath, filepath.FromSlash(params.FilePath)))
			if err != nil || string(body) != "png-body" {
				t.Fatalf("registered before file was published: %q, %v", body, err)
			}
			return evidenceartifact.EvidenceArtifact{}, nil
		})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(stored.FilePath, "evidence/snapshots/") || stored.FileSize != uint64(file.Size) {
		t.Fatalf("metadata = %+v", stored)
	}
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest("GET", "/download", nil)
	request.Header.Set("Range", "bytes=4-7")
	// Evidence written before the S3 switch remains readable from the local base path.
	cfg.StorageDriver = "s3"
	if err := ServeStoredDownload(recorder, request, cfg, stored.FilePath, stored.ContentType, stored.FileName); err != nil {
		t.Fatal(err)
	}
	if recorder.Code != 206 || recorder.Body.String() != "body" || recorder.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("download status %d, body=%q, headers=%v", recorder.Code, recorder.Body, recorder.Header())
	}
}

func beginMediaJob(t *testing.T, cfg MediaGenerationConfig, source string) *MediaGeneration {
	t.Helper()
	if cfg.TempDir == "" {
		cfg.TempDir = t.TempDir()
	}
	job, err := NewMediaGenerator(cfg).Begin(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(job.Close)
	return job
}

func stageMediaTestFile(t *testing.T, job *MediaGeneration, name, contentType, body string) GeneratedMediaFile {
	t.Helper()
	file, err := job.writeFile(job.ctx, name, contentType, func(dst io.Writer) error {
		_, err := io.WriteString(dst, body)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return file
}

func createSampleMP4(t *testing.T, ffmpegBin, outputPath string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	command := exec.CommandContext(
		ctx,
		ffmpegBin,
		"-hide_banner",
		"-loglevel",
		"error",
		"-f",
		"lavfi",
		"-i",
		"color=c=blue:s=320x240:d=1",
		"-pix_fmt",
		"yuv420p",
		"-movflags",
		"+faststart",
		outputPath,
	)

	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg createSampleMP4() error = %v, output = %s", err, strings.TrimSpace(string(output)))
	}
}
