package shared

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	evidenceartifact "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/evidence_artifact"
	evidenceartifactrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/evidence_artifact"
	"github.com/macielcr7/vms-gateway/internal/infra/api/middleware"
)

// MediaEvidenceStorageConfig selects where completed evidence is published.
type MediaEvidenceStorageConfig struct {
	StorageDriver string
	BasePath      string
	Store         interfaces.MediaEvidenceStore
}

// MediaEvidenceExportManifest identifies the source and artifacts in an evidence ZIP.
type MediaEvidenceExportManifest struct {
	Version           string   `json:"version"`
	GeneratedAt       string   `json:"generated_at"`
	ExportedByUserID  uint64   `json:"exported_by_user_id,omitempty"`
	AssetKind         string   `json:"asset_kind"`
	AssetID           uint64   `json:"asset_id"`
	DvrID             uint64   `json:"dvr_id"`
	CameraID          uint64   `json:"camera_id"`
	Status            string   `json:"status,omitempty"`
	FilePath          string   `json:"file_path,omitempty"`
	PlaybackPath      string   `json:"playback_path,omitempty"`
	SnapshotAtSeconds *float64 `json:"snapshot_at_seconds,omitempty"`
	ClipStartSeconds  *float64 `json:"clip_start_seconds,omitempty"`
	ClipEndSeconds    *float64 `json:"clip_end_seconds,omitempty"`
	IncludedArtifacts []string `json:"included_artifacts"`
}

type evidenceRegistration func(context.Context, requestcontext.RequestContext, evidenceartifactrepo.CreateParams) (evidenceartifact.EvidenceArtifact, error)

// PublishEvidence creates visible metadata only after the complete artifact is durable.
func (j *MediaGeneration) PublishEvidence(cfg MediaEvidenceStorageConfig, rctx requestcontext.RequestContext, params evidenceartifactrepo.CreateParams, result GeneratedMediaFile, register evidenceRegistration) error {
	if err := j.ctx.Err(); err != nil {
		return err
	}
	subdir, err := evidenceSubdir(params.Kind)
	if err != nil {
		return err
	}
	fileName := sanitizeZipEntryName(result.FileName)
	if fileName == "artifact.bin" || result.Size <= 0 {
		return errors.New("evidence_file_invalid")
	}
	now := time.Now().UTC()
	root := "evidence"
	storageDriver := strings.ToLower(strings.TrimSpace(cfg.StorageDriver))
	if storageDriver == "s3" {
		root = "evidence/s3"
	}
	relativePath := path.Join(root, subdir, now.Format("2006/01/02"), rand.Text()+"-"+fileName)

	switch storageDriver {
	case "", "local":
		if err := j.saveLocalEvidence(cfg.BasePath, relativePath, result); err != nil {
			return err
		}
	case "s3":
		if cfg.Store == nil {
			return interfaces.ErrUnavailable
		}
		file, err := os.Open(result.path)
		if err != nil {
			return err
		}
		err = cfg.Store.Put(j.ctx, relativePath, result.ContentType, file, result.Size)
		_ = file.Close()
		if err != nil {
			if !errors.Is(err, interfaces.ErrMediaObjectExists) {
				j.cleanupEvidence(cfg, relativePath)
			}
			return err
		}
	default:
		return errors.New("evidence_not_supported_for_storage_driver")
	}

	if err := j.ctx.Err(); err != nil {
		j.cleanupEvidence(cfg, relativePath)
		return err
	}
	params.FilePath = relativePath
	params.FileName = result.FileName
	params.ContentType = result.ContentType
	params.FileSize = uint64(result.Size)
	_, err = register(j.ctx, rctx, params)
	if err != nil {
		switch {
		case errors.Is(err, interfaces.ErrInvalidArgument), errors.Is(err, interfaces.ErrAlreadyExists),
			errors.Is(err, interfaces.ErrNotFound), errors.Is(err, interfaces.ErrForbidden), errors.Is(err, interfaces.ErrUnauthorized):
			j.cleanupEvidence(cfg, relativePath)
		default:
			// An RPC may have committed even when its response was lost.
			slog.WarnContext(j.ctx, "evidence metadata registration failed",
				"file_path", relativePath, "asset_id", params.AssetID, "error", err)
		}
	}
	return err
}

func (j *MediaGeneration) saveLocalEvidence(basePath, relativePath string, result GeneratedMediaFile) error {
	if result.Size > j.generator.cfg.MaxTempBytes-j.usedBytes {
		return ErrMediaTempLimit
	}
	basePath = strings.TrimSpace(basePath)
	if filepath.Clean(basePath) == "." {
		return errors.New("evidence_base_path_missing")
	}
	if err := os.MkdirAll(basePath, 0o755); err != nil {
		return err
	}
	root, err := os.OpenRoot(basePath)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := root.MkdirAll(filepath.FromSlash(path.Dir(relativePath)), 0o755); err != nil {
		return err
	}
	name := filepath.FromSlash(relativePath)
	staging := name + ".tmp"
	file, err := root.OpenFile(staging, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer root.Remove(staging)
	if err := j.copyResult(file, result); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := j.ctx.Err(); err != nil {
		return err
	}
	return root.Rename(staging, name)
}

func (j *MediaGeneration) cleanupEvidence(cfg MediaEvidenceStorageConfig, relativePath string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(j.ctx), 3*time.Second)
	defer cancel()
	var err error
	if strings.HasPrefix(relativePath, "evidence/s3/") {
		err = cfg.Store.Delete(ctx, relativePath)
	} else {
		root, openErr := os.OpenRoot(cfg.BasePath)
		if openErr != nil {
			err = openErr
		} else {
			err = root.Remove(filepath.FromSlash(relativePath))
			_ = root.Close()
		}
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		slog.WarnContext(ctx, "failed to remove unpublished evidence", "file_path", relativePath, "error", err)
	}
}

// ServeStoredDownload streams authenticated evidence, including legacy local paths.
func ServeStoredDownload(w http.ResponseWriter, r *http.Request, cfg MediaEvidenceStorageConfig, relativePath, contentType, fileName string) error {
	relativePath = path.Clean(strings.ReplaceAll(strings.TrimSpace(relativePath), "\\", "/"))
	if !strings.HasPrefix(relativePath, "evidence/") {
		return errors.New("playback_file_invalid")
	}
	downloadName := sanitizeZipEntryName(fileName)
	if downloadName == "artifact.bin" {
		downloadName = path.Base(relativePath)
	}
	if strings.TrimSpace(contentType) == "" {
		contentType = "application/octet-stream"
	}
	disposition := fmt.Sprintf("attachment; filename=%q", downloadName)
	if strings.HasPrefix(relativePath, "evidence/s3/") {
		if cfg.Store == nil {
			return errors.New("playback_not_supported_for_storage_driver")
		}
		return ServeRemoteMedia(w, r, cfg.Store, relativePath, contentType, disposition)
	}
	file, info, err := openRootMediaFile(cfg.BasePath, relativePath)
	if err != nil {
		return err
	}
	defer file.Close()
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", disposition)
	http.ServeContent(w, r, downloadName, info.ModTime(), file)
	return nil
}

// WriteMediaGenerationError maps download generation failures before body streaming begins.
func WriteMediaGenerationError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, context.Canceled):
		return
	case errors.Is(err, ErrMediaGenerationBusy):
		w.Header().Set("Retry-After", "1")
		middleware.WriteError(w, http.StatusServiceUnavailable, "unavailable", err.Error(), nil)
		return
	case errors.Is(err, interfaces.ErrUnavailable):
		middleware.WriteError(w, http.StatusServiceUnavailable, "unavailable", err.Error(), nil)
		return
	case errors.Is(err, ErrMediaInputLimit), errors.Is(err, ErrMediaOutputLimit), errors.Is(err, ErrMediaTempLimit):
		middleware.WriteError(w, http.StatusConflict, "conflict", err.Error(), nil)
		return
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, ErrMediaGenerationTimeout):
		middleware.WriteError(w, http.StatusGatewayTimeout, "timeout", ErrMediaGenerationTimeout.Error(), nil)
		return
	}
	switch err.Error() {
	case "clip_time_invalid", "clip_duration_exceeded", "snapshot_time_invalid":
		middleware.WriteError(w, http.StatusBadRequest, "bad_request", err.Error(), nil)
	case "playback_not_supported_for_storage_driver", "playback_file_missing", "playback_base_path_missing", "playback_file_invalid", "snapshot_ffmpeg_missing", "snapshot_generation_failed", "clip_ffmpeg_missing", "clip_generation_failed", "media_output_empty":
		middleware.WriteError(w, http.StatusConflict, "conflict", err.Error(), nil)
	case "playback_file_not_found":
		middleware.WriteError(w, http.StatusNotFound, "not_found", err.Error(), nil)
	case "snapshot_timeout", "clip_timeout":
		middleware.WriteError(w, http.StatusGatewayTimeout, "timeout", err.Error(), nil)
	default:
		middleware.WriteError(w, http.StatusInternalServerError, "internal_error", "internal error", nil)
	}
}

func evidenceSubdir(kind string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "snapshot":
		return "snapshots", nil
	case "clip":
		return "clips", nil
	case "export":
		return "exports", nil
	default:
		return "", errors.New("evidence_kind_invalid")
	}
}

func sanitizeZipEntryName(value string) string {
	base := path.Base(strings.ReplaceAll(strings.TrimSpace(value), "\\", "/"))
	if base == "." || base == "/" || base == "" {
		return "artifact.bin"
	}
	return strings.ReplaceAll(base, "..", "-")
}

func openRootMediaFile(basePath, relativePath string) (*os.File, os.FileInfo, error) {
	basePath = strings.TrimSpace(basePath)
	if filepath.Clean(basePath) == "." {
		return nil, nil, errors.New("playback_base_path_missing")
	}
	if strings.TrimSpace(relativePath) == "" {
		return nil, nil, errors.New("playback_file_missing")
	}
	relativePath = filepath.Clean(filepath.FromSlash(relativePath))
	if !filepath.IsLocal(relativePath) || relativePath == "." {
		return nil, nil, errors.New("playback_file_invalid")
	}
	root, err := os.OpenRoot(basePath)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, errors.New("playback_file_not_found")
	}
	if err != nil {
		return nil, nil, err
	}
	defer root.Close()
	info, err := root.Stat(relativePath)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, errors.New("playback_file_not_found")
	}
	if err != nil || !info.Mode().IsRegular() {
		return nil, nil, errors.New("playback_file_invalid")
	}
	file, err := root.Open(relativePath)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, errors.New("playback_file_not_found")
	}
	if err != nil {
		return nil, nil, err
	}
	info, err = file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		_ = file.Close()
		return nil, nil, errors.New("playback_file_invalid")
	}
	return file, info, nil
}
