package shared

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
)

type MediaPlaybackConfig struct {
	StorageDriver string
	BasePath      string
}

func ResolvePlayableMediaPath(mp4FilePath, filePath string) string {
	playbackPath := strings.TrimSpace(mp4FilePath)
	if playbackPath == "" && strings.HasSuffix(strings.ToLower(strings.TrimSpace(filePath)), ".mp4") {
		playbackPath = strings.TrimSpace(filePath)
	}
	return playbackPath
}

func ServeLocalMP4(w http.ResponseWriter, r *http.Request, cfg MediaPlaybackConfig, relativePath string) error {
	absolutePath, err := resolveLocalMediaPath(cfg.StorageDriver, cfg.BasePath, relativePath)
	if err != nil {
		return err
	}

	file, info, err := openLocalMediaFile(absolutePath)
	if err != nil {
		return err
	}
	defer file.Close()

	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", filepath.Base(absolutePath)))
	http.ServeContent(w, r, filepath.Base(absolutePath), info.ModTime(), file)
	return nil
}

// ServeMP4 preserves local playback and streams S3 objects without buffering the file.
func ServeMP4(w http.ResponseWriter, r *http.Request, cfg MediaPlaybackConfig, store interfaces.MediaPlaybackStore, relativePath string) error {
	if strings.TrimSpace(cfg.StorageDriver) == "" || strings.EqualFold(strings.TrimSpace(cfg.StorageDriver), "local") {
		return ServeLocalMP4(w, r, cfg, relativePath)
	}
	if !strings.EqualFold(strings.TrimSpace(cfg.StorageDriver), "s3") || store == nil {
		return fmt.Errorf("playback_not_supported_for_storage_driver")
	}
	return ServeRemoteMedia(w, r, store, relativePath, "video/mp4", fmt.Sprintf("inline; filename=%q", pathBase(relativePath)))
}

// ServeRemoteMedia defers headers until an initial object read succeeds.
// A transfer that fails after commit returns http.ErrAbortHandler.
func ServeRemoteMedia(w http.ResponseWriter, r *http.Request, store interfaces.MediaPlaybackStore, relativePath, contentType, disposition string) error {
	info, err := store.Head(r.Context(), relativePath)
	if err != nil {
		return playbackObjectError(err)
	}
	if info.Size < 0 {
		return fmt.Errorf("invalid playback object size")
	}
	// One Range per request bounds the number of remote reads. HTTP permits
	// ignoring a multi-range request and responding with the full object.
	if strings.Contains(r.Header.Get("Range"), ",") {
		r = r.Clone(r.Context())
		r.Header.Del("Range")
	}
	reader := &remoteMediaReader{
		ctx: r.Context(), store: store, relativePath: relativePath, size: info.Size, etag: info.ETag,
		end: remoteRangeEnd(r.Method, r.Header.Get("Range"), r.Header.Get("If-Range"), info.ETag, info.LastModified, info.Size),
	}
	defer reader.Close()
	buffered := newPendingPlaybackWriter(w)
	buffered.Header().Set("Content-Type", contentType)
	buffered.Header().Set("Content-Disposition", disposition)
	if info.ETag != "" {
		buffered.Header().Set("ETag", info.ETag)
	}
	http.ServeContent(buffered, r, pathBase(relativePath), info.LastModified, reader)
	if buffered.writeErr != nil || (reader.err != nil && buffered.committed) {
		return http.ErrAbortHandler
	}
	if reader.err != nil {
		return playbackObjectError(reader.err)
	}
	buffered.commit()
	return nil
}

func playbackObjectError(err error) error {
	switch {
	case errors.Is(err, interfaces.ErrMediaObjectNotFound):
		return fmt.Errorf("playback_file_not_found")
	case errors.Is(err, interfaces.ErrMediaObjectInvalidPath):
		return fmt.Errorf("playback_file_invalid")
	default:
		return err
	}
}

func pathBase(value string) string {
	return filepath.Base(strings.ReplaceAll(value, "\\", "/"))
}

func resolveLocalMediaPath(storageDriver, basePath, relativePath string) (string, error) {
	if strings.TrimSpace(storageDriver) != "" && !strings.EqualFold(strings.TrimSpace(storageDriver), "local") {
		return "", fmt.Errorf("playback_not_supported_for_storage_driver")
	}

	relativePath = strings.TrimSpace(relativePath)
	if relativePath == "" {
		return "", fmt.Errorf("playback_file_missing")
	}

	basePath = filepath.Clean(strings.TrimSpace(basePath))
	if basePath == "." || basePath == "" {
		return "", fmt.Errorf("playback_base_path_missing")
	}

	cleanRelative := filepath.Clean(relativePath)
	if cleanRelative == "." || cleanRelative == string(filepath.Separator) || strings.HasPrefix(cleanRelative, "..") {
		return "", fmt.Errorf("playback_file_invalid")
	}

	absolutePath := filepath.Join(basePath, cleanRelative)
	rel, err := filepath.Rel(basePath, absolutePath)
	if err != nil || strings.HasPrefix(rel, "..") {
		return "", fmt.Errorf("playback_file_invalid")
	}

	return absolutePath, nil
}

func openLocalMediaFile(absolutePath string) (*os.File, os.FileInfo, error) {
	file, err := os.Open(absolutePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil, fmt.Errorf("playback_file_not_found")
		}
		return nil, nil, err
	}

	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, nil, err
	}
	if info.IsDir() {
		_ = file.Close()
		return nil, nil, fmt.Errorf("playback_file_invalid")
	}

	return file, info, nil
}

func sanitizeSnapshotBase(value string) string {
	var builder strings.Builder
	builder.Grow(len(value))

	for _, char := range value {
		switch {
		case char >= 'a' && char <= 'z':
			builder.WriteRune(char)
		case char >= 'A' && char <= 'Z':
			builder.WriteRune(char)
		case char >= '0' && char <= '9':
			builder.WriteRune(char)
		case char == '-', char == '_':
			builder.WriteRune(char)
		default:
			builder.WriteRune('-')
		}
	}

	return strings.Trim(builder.String(), "-")
}
