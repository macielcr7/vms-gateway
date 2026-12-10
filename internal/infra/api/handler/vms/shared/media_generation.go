package shared

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
)

var (
	ErrMediaGenerationBusy    = errors.New("media_generation_busy")
	ErrMediaGenerationTimeout = errors.New("media_generation_timeout")
	ErrMediaInputLimit        = errors.New("media_input_limit_exceeded")
	ErrMediaOutputLimit       = errors.New("media_output_limit_exceeded")
	ErrMediaTempLimit         = errors.New("media_temp_limit_exceeded")
)

// MediaGenerationConfig configures limits shared by all media generation endpoints.
type MediaGenerationConfig struct {
	StorageDriver    string
	BasePath         string
	Source           interfaces.MediaPlaybackStore
	FFmpegBin        string
	SnapshotTimeout  time.Duration
	ClipTimeout      time.Duration
	MaxClipDuration  time.Duration
	MaxConcurrent    int
	MaxQueued        int
	QueueTimeout     time.Duration
	OperationTimeout time.Duration
	MaxInputBytes    int64
	MaxOutputBytes   int64
	MaxTempBytes     int64
	TempDir          string
}

// MediaGenerator bounds concurrent jobs, including their preprocessing and output lifetime.
type MediaGenerator struct {
	cfg     MediaGenerationConfig
	slots   chan struct{}
	waiting chan struct{}
}

// NewMediaGenerator creates the shared media generator for one gateway process.
func NewMediaGenerator(cfg MediaGenerationConfig) *MediaGenerator {
	if cfg.MaxConcurrent <= 0 {
		cfg.MaxConcurrent = 2
	}
	if cfg.MaxQueued < 0 {
		cfg.MaxQueued = 0
	}
	if cfg.QueueTimeout <= 0 {
		cfg.QueueTimeout = 2 * time.Second
	}
	if cfg.OperationTimeout <= 0 {
		cfg.OperationTimeout = 2 * time.Minute
	}
	if cfg.SnapshotTimeout <= 0 {
		cfg.SnapshotTimeout = 10 * time.Second
	}
	if cfg.ClipTimeout <= 0 {
		cfg.ClipTimeout = 30 * time.Second
	}
	if cfg.MaxClipDuration <= 0 {
		cfg.MaxClipDuration = 5 * time.Minute
	}
	if cfg.MaxInputBytes <= 0 {
		cfg.MaxInputBytes = 512 << 20
	}
	if cfg.MaxOutputBytes <= 0 {
		cfg.MaxOutputBytes = 128 << 20
	}
	if cfg.MaxTempBytes <= 0 {
		cfg.MaxTempBytes = 768 << 20
	}
	if cfg.FFmpegBin = strings.TrimSpace(cfg.FFmpegBin); cfg.FFmpegBin == "" {
		cfg.FFmpegBin = "ffmpeg"
	}
	cfg.StorageDriver = strings.ToLower(strings.TrimSpace(cfg.StorageDriver))
	cfg.TempDir = strings.TrimSpace(cfg.TempDir)
	return &MediaGenerator{
		cfg:     cfg,
		slots:   make(chan struct{}, cfg.MaxConcurrent),
		waiting: make(chan struct{}, cfg.MaxQueued),
	}
}

// MediaGeneration owns the temporary files and admission slot for one asset request.
type MediaGeneration struct {
	generator  *MediaGenerator
	ctx        context.Context
	cancel     context.CancelFunc
	closeOnce  sync.Once
	path       string
	dir        string
	input      string
	inputBytes int64
	usedBytes  int64
}

// GeneratedMediaFile is a complete result backed by a temporary file owned by a job.
type GeneratedMediaFile struct {
	FileName    string
	ContentType string
	Size        int64
	path        string
}

// Begin admits media work before any temporary file, storage request or FFmpeg process.
func (g *MediaGenerator) Begin(ctx context.Context, relativePath string) (*MediaGeneration, error) {
	if g == nil {
		return nil, interfaces.ErrUnavailable
	}
	if err := g.acquire(ctx); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, g.cfg.OperationTimeout)
	job := &MediaGeneration{generator: g, ctx: ctx, cancel: cancel, path: relativePath}
	if err := ctx.Err(); err != nil {
		job.Close()
		return nil, err
	}
	dir, err := os.MkdirTemp(g.cfg.TempDir, "vms-media-")
	if err != nil {
		job.Close()
		return nil, err
	}
	job.dir = dir
	return job, nil
}

func (g *MediaGenerator) acquire(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case g.slots <- struct{}{}:
		return nil
	default:
	}
	select {
	case g.waiting <- struct{}{}:
		defer func() { <-g.waiting }()
	default:
		return ErrMediaGenerationBusy
	}

	wait, cancel := context.WithTimeout(ctx, g.cfg.QueueTimeout)
	defer cancel()
	select {
	case g.slots <- struct{}{}:
		if err := wait.Err(); err != nil {
			<-g.slots
		} else {
			return nil
		}
	case <-wait.Done():
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return ErrMediaGenerationBusy
}

// Close removes temporary files and releases admission after the response or failure.
func (j *MediaGeneration) Close() {
	j.closeOnce.Do(func() {
		j.cancel()
		if j.dir != "" {
			_ = os.RemoveAll(j.dir)
		}
		<-j.generator.slots
	})
}

// Snapshot generates one PNG from the admitted asset.
func (j *MediaGeneration) Snapshot(at float64, downloadName string) (GeneratedMediaFile, error) {
	file, err := j.snapshot(at, downloadName)
	j.removeInput()
	return file, err
}

func (j *MediaGeneration) snapshot(at float64, downloadName string) (GeneratedMediaFile, error) {
	if math.IsNaN(at) || math.IsInf(at, 0) || at < 0 {
		return GeneratedMediaFile{}, errors.New("snapshot_time_invalid")
	}
	base := mediaName(downloadName, j.path, "snapshot")
	offset := strings.ReplaceAll(formatMediaSeconds(at), ".", "_")
	fileName := fmt.Sprintf("%s-snapshot-%ss.png", base, offset)
	return j.generate("snapshot", j.generator.cfg.SnapshotTimeout, fileName, "image/png", []string{
		"-ss", formatMediaSeconds(at),
	}, []string{"-map", "0:v:0", "-frames:v", "1", "-threads", "1", "-f", "image2pipe", "-c:v", "png"})
}

// Clip generates a size-limited MP4 from the admitted asset.
func (j *MediaGeneration) Clip(start, end float64, downloadName string) (GeneratedMediaFile, error) {
	file, err := j.clip(start, end, downloadName)
	j.removeInput()
	return file, err
}

func (j *MediaGeneration) clip(start, end float64, downloadName string) (GeneratedMediaFile, error) {
	if err := j.validateClipRange(start, end); err != nil {
		return GeneratedMediaFile{}, err
	}
	base := mediaName(downloadName, j.path, "clip")
	startLabel := strings.ReplaceAll(formatMediaSeconds(start), ".", "_")
	endLabel := strings.ReplaceAll(formatMediaSeconds(end), ".", "_")
	fileName := fmt.Sprintf("%s-clip-%ss-%ss.mp4", base, startLabel, endLabel)
	return j.generate("clip", j.generator.cfg.ClipTimeout, fileName, "video/mp4", []string{
		"-ss", formatMediaSeconds(start),
	}, []string{
		"-t", formatMediaSeconds(end - start), "-map", "0:v:0?", "-map", "0:a:0?",
		"-threads", "1", "-c:v", "libx264", "-preset", "veryfast", "-c:a", "aac",
		"-f", "mp4", "-movflags", "+frag_keyframe+empty_moov+default_base_moof", "-frag_duration", "1000000",
	})
}

func (j *MediaGeneration) validateClipRange(start, end float64) error {
	if math.IsNaN(start) || math.IsNaN(end) || math.IsInf(start, 0) || math.IsInf(end, 0) || start < 0 || end <= start {
		return errors.New("clip_time_invalid")
	}
	if end-start > j.generator.cfg.MaxClipDuration.Seconds() {
		return errors.New("clip_duration_exceeded")
	}
	return nil
}

// Export writes an archive with the manifest, snapshot and clip for the same asset.
func (j *MediaGeneration) Export(downloadName, mediaName string, manifest MediaEvidenceExportManifest) (GeneratedMediaFile, error) {
	if manifest.SnapshotAtSeconds == nil || manifest.ClipStartSeconds == nil || manifest.ClipEndSeconds == nil {
		return GeneratedMediaFile{}, errors.New("export_times_required")
	}
	if err := j.validateClipRange(*manifest.ClipStartSeconds, *manifest.ClipEndSeconds); err != nil {
		return GeneratedMediaFile{}, err
	}
	defer j.removeInput()
	snapshot, err := j.snapshot(*manifest.SnapshotAtSeconds, mediaName)
	if err != nil {
		return GeneratedMediaFile{}, err
	}
	defer j.removeFile(snapshot.path, snapshot.Size)
	clip, err := j.clip(*manifest.ClipStartSeconds, *manifest.ClipEndSeconds, mediaName)
	if err != nil {
		return GeneratedMediaFile{}, err
	}
	defer j.removeFile(clip.path, clip.Size)
	j.removeInput()
	return j.archive(downloadName, manifest, snapshot, clip)
}

func (j *MediaGeneration) archive(downloadName string, manifest MediaEvidenceExportManifest, files ...GeneratedMediaFile) (GeneratedMediaFile, error) {
	if strings.TrimSpace(manifest.Version) == "" {
		manifest.Version = "v1"
	}
	manifest.IncludedArtifacts = make([]string, 1, 1+len(files))
	manifest.IncludedArtifacts[0] = "manifest.json"
	for _, file := range files {
		manifest.IncludedArtifacts = append(manifest.IncludedArtifacts, sanitizeZipEntryName(file.FileName))
	}
	base := sanitizeSnapshotBase(strings.TrimSpace(downloadName))
	if base == "" {
		base = "evidence-export"
	}
	return j.writeFile(j.ctx, base+".zip", "application/zip", func(dst io.Writer) error {
		archive := zip.NewWriter(dst)
		entry, err := archive.Create("manifest.json")
		if err != nil {
			return err
		}
		encoder := json.NewEncoder(entry)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(manifest); err != nil {
			return err
		}
		for _, file := range files {
			// PNG and MP4 already use compression.
			entry, err := archive.CreateHeader(&zip.FileHeader{Name: sanitizeZipEntryName(file.FileName), Method: zip.Store})
			if err != nil {
				return err
			}
			if err := j.copyResult(entry, file); err != nil {
				return err
			}
		}
		return archive.Close()
	})
}

func (j *MediaGeneration) generate(kind string, timeout time.Duration, fileName, contentType string, inputArgs, outputArgs []string) (GeneratedMediaFile, error) {
	ctx, cancel := context.WithTimeout(j.ctx, timeout)
	defer cancel()
	input, err := j.stageInput(ctx)
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return GeneratedMediaFile{}, fmt.Errorf("%s_timeout", kind)
		}
		return GeneratedMediaFile{}, err
	}
	args := []string{"-nostdin", "-hide_banner", "-loglevel", "error", "-abort_on", "empty_output",
		"-filter_threads", "1", "-filter_complex_threads", "1", "-threads", "1", "-protocol_whitelist", "file"}
	args = append(args, inputArgs...)
	args = append(args, "-f", "mov", "-i", input)
	args = append(args, outputArgs...)
	args = append(args, "pipe:1")
	return j.writeFile(ctx, fileName, contentType, func(dst io.Writer) error {
		cmd := exec.CommandContext(ctx, j.generator.cfg.FFmpegBin, args...)
		cmd.Stdout = dst
		// A nil Stderr goes to the null device, avoiding buffers and temporary logs.
		cmd.WaitDelay = time.Second
		err := cmd.Run()
		switch {
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			return fmt.Errorf("%s_timeout", kind)
		case ctx.Err() != nil:
			return ctx.Err()
		case errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist):
			return fmt.Errorf("%s_ffmpeg_missing", kind)
		case err != nil:
			return fmt.Errorf("%s_generation_failed", kind)
		default:
			return nil
		}
	})
}

func (j *MediaGeneration) stageInput(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if j.input != "" {
		return j.input, nil
	}
	body, size, err := j.openSource(ctx)
	if err != nil {
		return "", err
	}
	defer body.Close()
	file, err := os.CreateTemp(j.dir, "input-*.mp4")
	if err != nil {
		return "", err
	}
	_, copyErr := io.CopyN(&mediaWriter{ctx: ctx, dest: file, limit: size}, body, size)
	closeErr := file.Close()
	if err := errors.Join(copyErr, closeErr); err != nil {
		_ = os.Remove(file.Name())
		return "", err
	}
	j.input = file.Name()
	j.inputBytes = size
	j.usedBytes += size
	return j.input, nil
}

func (j *MediaGeneration) openSource(ctx context.Context) (io.ReadCloser, int64, error) {
	cfg := j.generator.cfg
	switch cfg.StorageDriver {
	case "", "local":
		file, info, err := openRootMediaFile(cfg.BasePath, j.path)
		if err != nil {
			return nil, 0, err
		}
		if err := j.checkSourceSize(info.Size()); err != nil {
			_ = file.Close()
			return nil, 0, err
		}
		return file, info.Size(), nil
	case "s3":
		if cfg.Source == nil {
			break
		}
		info, err := cfg.Source.Head(ctx, j.path)
		if err != nil {
			return nil, 0, playbackObjectError(err)
		}
		if err := j.checkSourceSize(info.Size); err != nil {
			return nil, 0, err
		}
		body, err := cfg.Source.Open(ctx, j.path, 0, info.Size-1, info.ETag)
		return body, info.Size, playbackObjectError(err)
	}
	return nil, 0, errors.New("playback_not_supported_for_storage_driver")
}

func (j *MediaGeneration) checkSourceSize(size int64) error {
	switch {
	case size <= 0:
		return errors.New("playback_file_invalid")
	case size > j.generator.cfg.MaxInputBytes:
		return ErrMediaInputLimit
	case size > j.generator.cfg.MaxTempBytes-j.usedBytes:
		return ErrMediaTempLimit
	default:
		return nil
	}
}

func (j *MediaGeneration) writeFile(ctx context.Context, name, contentType string, write func(io.Writer) error) (GeneratedMediaFile, error) {
	limit := j.generator.cfg.MaxOutputBytes
	limitErr := ErrMediaOutputLimit
	if remaining := j.generator.cfg.MaxTempBytes - j.usedBytes; remaining < limit {
		limit = remaining
		limitErr = ErrMediaTempLimit
	}
	if limit <= 0 {
		return GeneratedMediaFile{}, limitErr
	}
	file, err := os.CreateTemp(j.dir, "output-*")
	if err != nil {
		return GeneratedMediaFile{}, err
	}
	output := &mediaWriter{ctx: ctx, dest: file, limit: limit, limitErr: limitErr}
	writeErr := write(output)
	closeErr := file.Close()
	if output.exceeded {
		writeErr = limitErr
	} else if writeErr == nil {
		writeErr = ctx.Err()
	}
	if writeErr != nil || closeErr != nil || output.written == 0 {
		_ = os.Remove(file.Name())
		switch {
		case writeErr != nil:
			return GeneratedMediaFile{}, writeErr
		case closeErr != nil:
			return GeneratedMediaFile{}, closeErr
		default:
			return GeneratedMediaFile{}, errors.New("media_output_empty")
		}
	}
	j.usedBytes += output.written
	return GeneratedMediaFile{FileName: name, ContentType: contentType, Size: output.written, path: file.Name()}, nil
}

func (j *MediaGeneration) removeInput() {
	if j.input != "" {
		j.removeFile(j.input, j.inputBytes)
		j.input = ""
	}
}

func (j *MediaGeneration) removeFile(path string, size int64) {
	if err := os.Remove(path); err == nil || errors.Is(err, os.ErrNotExist) {
		j.usedBytes -= size
	}
}

func (j *MediaGeneration) copyResult(dest io.Writer, result GeneratedMediaFile) error {
	file, err := os.Open(result.path)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = io.CopyN(&mediaWriter{ctx: j.ctx, dest: dest, limit: result.Size}, file, result.Size)
	return err
}

// WriteDownload streams the completed result under the job's write deadline.
func (j *MediaGeneration) WriteDownload(w http.ResponseWriter, result GeneratedMediaFile) error {
	if err := j.ctx.Err(); err != nil {
		return err
	}
	file, err := os.Open(result.path)
	if err != nil {
		return err
	}
	defer file.Close()
	deadline, _ := j.ctx.Deadline()
	controller := http.NewResponseController(w)
	if controller.SetWriteDeadline(deadline) == nil {
		defer controller.SetWriteDeadline(time.Time{})
	}
	w.Header().Set("Content-Type", result.ContentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", result.FileName))
	w.Header().Set("Content-Length", strconv.FormatInt(result.Size, 10))
	if _, err := io.CopyN(&mediaWriter{ctx: j.ctx, dest: w, limit: result.Size}, file, result.Size); err != nil {
		return http.ErrAbortHandler
	}
	return nil
}

type mediaWriter struct {
	ctx      context.Context
	dest     io.Writer
	limit    int64
	limitErr error
	written  int64
	exceeded bool
}

func (w *mediaWriter) Write(p []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	if int64(len(p)) > w.limit-w.written {
		w.exceeded = true
		if w.limitErr == nil {
			return 0, ErrMediaOutputLimit
		}
		return 0, w.limitErr
	}
	n, err := w.dest.Write(p)
	w.written += int64(n)
	return n, err
}

func formatMediaSeconds(value float64) string {
	return strconv.FormatFloat(value, 'f', 3, 64)
}

func mediaName(downloadName, path, fallback string) string {
	base := strings.TrimSpace(downloadName)
	if base == "" {
		base = strings.TrimSuffix(pathBase(path), filepath.Ext(path))
	}
	base = sanitizeSnapshotBase(base)
	if base == "" {
		return fallback
	}
	return base
}
