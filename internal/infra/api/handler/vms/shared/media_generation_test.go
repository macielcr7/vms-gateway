package shared

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
)

func TestMain(m *testing.M) {
	// Re-execute this test binary as a controllable FFmpeg substitute on every OS.
	mode := os.Getenv("VMS_TEST_MEDIA_FFMPEG")
	if mode != "" && len(os.Args) > 1 && os.Args[1] == "-nostdin" {
		switch mode {
		case "wait":
			if err := os.WriteFile(os.Getenv("VMS_TEST_MEDIA_FFMPEG_STARTED"), nil, 0o600); err != nil {
				os.Exit(1)
			}
			time.Sleep(time.Minute)
		case "fail":
			writeTestMediaBytes(os.Stderr, 8<<20)
			os.Exit(1)
		}
		size, err := strconv.Atoi(mode)
		if err != nil {
			os.Exit(1)
		}
		writeTestMediaBytes(os.Stderr, 2<<20)
		writeTestMediaBytes(os.Stdout, size)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func writeTestMediaBytes(dst io.Writer, size int) {
	var block [32 << 10]byte
	for size > 0 {
		n, err := dst.Write(block[:min(size, len(block))])
		if err != nil {
			os.Exit(1)
		}
		size -= n
	}
}

func TestMediaGeneratorBoundsAdmissionAndWait(t *testing.T) {
	t.Parallel()
	tempDir := t.TempDir()
	generator := NewMediaGenerator(MediaGenerationConfig{
		MaxConcurrent: 1, MaxQueued: 1, QueueTimeout: 500 * time.Millisecond, TempDir: tempDir,
	})
	active, err := generator.Begin(t.Context(), "recordings/1.mp4")
	require.NoError(t, err)
	t.Cleanup(active.Close)

	queued := make(chan error, 1)
	qctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	go func() {
		job, err := generator.Begin(qctx, "replays/2.mp4")
		if job != nil {
			job.Close()
		}
		queued <- err
	}()
	require.Eventually(t, func() bool { return len(generator.waiting) == 1 }, time.Second, 5*time.Millisecond)
	_, err = generator.Begin(t.Context(), "recordings/3.mp4")
	require.ErrorIs(t, err, ErrMediaGenerationBusy)
	cancel()
	require.ErrorIs(t, <-queued, context.Canceled)

	_, err = generator.Begin(t.Context(), "recordings/4.mp4")
	require.ErrorIs(t, err, ErrMediaGenerationBusy, "request must time out with the process slot occupied")
	entries, err := os.ReadDir(tempDir)
	require.NoError(t, err)
	require.Len(t, entries, 1, "only the admitted job may use temporary storage")

	active.Close()
	next, err := generator.Begin(t.Context(), "replays/5.mp4")
	require.NoError(t, err)
	next.Close()
	entries, err = os.ReadDir(tempDir)
	require.NoError(t, err)
	require.Empty(t, entries)
}

type oversizedMediaSource struct {
	heads, opens int
}

func (s *oversizedMediaSource) Head(context.Context, string) (interfaces.MediaObjectInfo, error) {
	s.heads++
	return interfaces.MediaObjectInfo{Size: 512 << 20}, nil
}

func (s *oversizedMediaSource) Open(context.Context, string, int64, int64, string) (io.ReadCloser, error) {
	s.opens++
	return nil, errors.New("unexpected oversized download")
}

func TestMediaGeneratorRejectsLargeSourceBeforeDownload(t *testing.T) {
	t.Parallel()
	source := &oversizedMediaSource{}
	job := beginMediaJob(t, MediaGenerationConfig{StorageDriver: "s3", Source: source, MaxInputBytes: 32 << 20}, "recordings/1.mp4")
	_, err := job.Clip(0, 1, "recording-1")
	require.ErrorIs(t, err, ErrMediaInputLimit)
	require.Equal(t, 1, source.heads)
	require.Zero(t, source.opens)
	entries, err := os.ReadDir(job.dir)
	require.NoError(t, err)
	require.Empty(t, entries)
}

func TestMediaGeneratorBoundsOutputAndTemporaryFiles(t *testing.T) {
	for _, tc := range []struct {
		name      string
		maxOutput int64
		maxTemp   int64
		want      error
	}{
		{name: "output", maxOutput: 8 << 10, maxTemp: 256 << 10, want: ErrMediaOutputLimit},
		{name: "temporary", maxOutput: 256 << 10, maxTemp: 8 << 10, want: ErrMediaTempLimit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("VMS_TEST_MEDIA_FFMPEG", strconv.Itoa(64<<10))
			cfg := testMediaGeneratorConfig(t)
			cfg.MaxOutputBytes = tc.maxOutput
			cfg.MaxTempBytes = tc.maxTemp
			job := beginMediaJob(t, cfg, "source.mp4")
			_, err := job.Clip(0, 1, "clip")
			require.ErrorIs(t, err, tc.want)
			entries, err := os.ReadDir(job.dir)
			require.NoError(t, err)
			require.Empty(t, entries, "partial input and output must be removed on failure")
		})
	}
}

type countingMediaResponse struct {
	bytes   int64
	headers http.Header
}

func (r *countingMediaResponse) Header() http.Header { return r.headers }
func (*countingMediaResponse) WriteHeader(int)       {}
func (r *countingMediaResponse) Write(b []byte) (int, error) {
	r.bytes += int64(len(b))
	return len(b), nil
}

func TestMediaGeneratorStreamsLargeResult(t *testing.T) {
	const outputSize = 16 << 20
	t.Setenv("VMS_TEST_MEDIA_FFMPEG", strconv.Itoa(outputSize))
	cfg := testMediaGeneratorConfig(t)
	cfg.MaxOutputBytes = outputSize
	cfg.MaxTempBytes = 32 << 20
	job := beginMediaJob(t, cfg, "source.mp4")
	result, err := job.Clip(0, 1, "clip")
	require.NoError(t, err)
	require.EqualValues(t, outputSize, result.Size)
	destination := &countingMediaResponse{headers: make(http.Header)}
	require.NoError(t, job.WriteDownload(destination, result))
	require.EqualValues(t, outputSize, destination.bytes)
	require.Equal(t, strconv.Itoa(outputSize), destination.headers.Get("Content-Length"))
	dir := job.dir
	job.Close()
	_, err = os.Stat(dir)
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestMediaGeneratorCancelsRunningFFmpeg(t *testing.T) {
	started := filepath.Join(t.TempDir(), "ffmpeg-started")
	t.Setenv("VMS_TEST_MEDIA_FFMPEG", "wait")
	t.Setenv("VMS_TEST_MEDIA_FFMPEG_STARTED", started)
	cfg := testMediaGeneratorConfig(t)
	ctx, cancel := context.WithCancel(t.Context())
	job, err := NewMediaGenerator(cfg).Begin(ctx, "source.mp4")
	require.NoError(t, err)
	done := make(chan struct{})
	defer func() {
		cancel()
		<-done
		job.Close()
	}()
	var generationErr error
	go func() {
		defer close(done)
		_, generationErr = job.Snapshot(0, "snapshot")
	}()
	require.Eventually(t, func() bool {
		_, err := os.Stat(started)
		return err == nil
	}, 3*time.Second, 10*time.Millisecond)
	cancel()
	select {
	case <-done:
		require.ErrorIs(t, generationErr, context.Canceled)
	case <-time.After(3 * time.Second):
		t.Fatal("FFmpeg remained active after cancellation")
	}
	entries, err := os.ReadDir(job.dir)
	require.NoError(t, err)
	require.Empty(t, entries)
}

func TestMediaGeneratorFFmpegFailureAndTimeout(t *testing.T) {
	t.Run("stderr on failure", func(t *testing.T) {
		t.Setenv("VMS_TEST_MEDIA_FFMPEG", "fail")
		job := beginMediaJob(t, testMediaGeneratorConfig(t), "source.mp4")
		_, err := job.Snapshot(0, "snapshot")
		require.EqualError(t, err, "snapshot_generation_failed")
		entries, err := os.ReadDir(job.dir)
		require.NoError(t, err)
		require.Empty(t, entries)
	})
	t.Run("process timeout", func(t *testing.T) {
		t.Setenv("VMS_TEST_MEDIA_FFMPEG", "wait")
		t.Setenv("VMS_TEST_MEDIA_FFMPEG_STARTED", filepath.Join(t.TempDir(), "ffmpeg-started"))
		cfg := testMediaGeneratorConfig(t)
		cfg.SnapshotTimeout = 200 * time.Millisecond
		job := beginMediaJob(t, cfg, "source.mp4")
		_, err := job.Snapshot(0, "snapshot")
		require.EqualError(t, err, "snapshot_timeout")
	})
}

func testMediaGeneratorConfig(t *testing.T) MediaGenerationConfig {
	t.Helper()
	bin, err := os.Executable()
	require.NoError(t, err)
	basePath := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(basePath, "source.mp4"), []byte("source"), 0o600))
	return MediaGenerationConfig{BasePath: basePath, FFmpegBin: bin, TempDir: t.TempDir()}
}
