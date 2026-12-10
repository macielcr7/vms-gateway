package shared

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
)

type playbackStoreFake struct {
	body       []byte
	headErr    error
	openErr    error
	reader     io.ReadCloser
	headCalls  int
	openCalls  int
	offset     int64
	end        int64
	etag       string
	readBytes  int64
	closeCalls int
}

func (s *playbackStoreFake) Head(context.Context, string) (interfaces.MediaObjectInfo, error) {
	s.headCalls++
	return interfaces.MediaObjectInfo{Size: int64(len(s.body)), ETag: `"v1"`, LastModified: time.Unix(1700000000, 0)}, s.headErr
}

func (*playbackStoreFake) Put(context.Context, string, string, io.ReadSeeker, int64) error {
	return nil
}
func (*playbackStoreFake) Delete(context.Context, string) error { return nil }

func (s *playbackStoreFake) Open(ctx context.Context, _ string, offset, end int64, etag string) (io.ReadCloser, error) {
	s.openCalls++
	s.offset, s.end, s.etag = offset, end, etag
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.openErr != nil {
		return nil, s.openErr
	}
	var body io.ReadCloser
	if s.reader != nil {
		body = s.reader
	} else {
		body = io.NopCloser(bytes.NewReader(s.body[offset : end+1]))
	}
	return &countedReadCloser{ReadCloser: body, readBytes: &s.readBytes, closeCalls: &s.closeCalls}, nil
}

type countedReadCloser struct {
	io.ReadCloser
	readBytes  *int64
	closeCalls *int
}

func (r *countedReadCloser) Read(p []byte) (int, error) {
	n, err := r.ReadCloser.Read(p)
	*r.readBytes += int64(n)
	return n, err
}

func (r *countedReadCloser) Close() error {
	*r.closeCalls++
	return r.ReadCloser.Close()
}

func TestServeS3MP4HTTPBehavior(t *testing.T) {
	for _, tc := range []struct {
		name, method, rangeHeader string
		status, openCalls         int
		body, contentRange        string
		offset                    int64
		end                       int64
	}{
		{name: "full", method: http.MethodGet, status: 200, openCalls: 1, body: "abcdefghij", end: 9},
		{name: "range", method: http.MethodGet, rangeHeader: "bytes=2-5", status: 206, openCalls: 1, body: "cdef", contentRange: "bytes 2-5/10", offset: 2, end: 5},
		{name: "open range", method: http.MethodGet, rangeHeader: "bytes=2-", status: 206, openCalls: 1, body: "cdefghij", contentRange: "bytes 2-9/10", offset: 2, end: 9},
		{name: "suffix", method: http.MethodGet, rangeHeader: "bytes=-3", status: 206, openCalls: 1, body: "hij", contentRange: "bytes 7-9/10", offset: 7, end: 9},
		{name: "head", method: http.MethodHead, status: 200},
		{name: "head range", method: http.MethodHead, rangeHeader: "bytes=2-5", status: 206, contentRange: "bytes 2-5/10"},
		{name: "invalid range", method: http.MethodGet, rangeHeader: "bytes=abc-5", status: 416},
		{name: "unsatisfiable", method: http.MethodGet, rangeHeader: "bytes=30-40", status: 416, contentRange: "bytes */10"},
		{name: "multiple ranges ignored", method: http.MethodGet, rangeHeader: "bytes=0-1,4-5", status: 200, openCalls: 1, body: "abcdefghij", end: 9},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &playbackStoreFake{body: []byte("abcdefghij")}
			req := httptest.NewRequest(tc.method, "/playback", nil)
			if tc.rangeHeader != "" {
				req.Header.Set("Range", tc.rangeHeader)
			}
			rr := httptest.NewRecorder()
			if err := ServeMP4(rr, req, MediaPlaybackConfig{StorageDriver: "s3"}, store, "recordings/test.mp4"); err != nil {
				t.Fatalf("ServeMP4: %v", err)
			}
			if rr.Code != tc.status || store.headCalls != 1 || store.openCalls != tc.openCalls {
				t.Fatalf("status=%d heads=%d opens=%d, want %d HEAD and %d GET", rr.Code, store.headCalls, store.openCalls, 1, tc.openCalls)
			}
			if tc.status != 416 && rr.Body.String() != tc.body {
				t.Fatalf("body=%q want %q", rr.Body.String(), tc.body)
			}
			if got := rr.Header().Get("Content-Range"); got != tc.contentRange {
				t.Fatalf("Content-Range=%q want %q", got, tc.contentRange)
			}
			if tc.openCalls > 0 && (store.offset != tc.offset || store.end != tc.end || store.etag != `"v1"`) {
				t.Fatalf("open offset=%d end=%d etag=%q", store.offset, store.end, store.etag)
			}
			if store.readBytes != int64(len(tc.body)) {
				t.Fatalf("upstream bytes read=%d, want %d", store.readBytes, len(tc.body))
			}
			if tc.status != 416 && (rr.Header().Get("ETag") != `"v1"` || rr.Header().Get("Content-Type") != "video/mp4") {
				t.Fatalf("headers=%v", rr.Header())
			}
		})
	}
}

func TestServeS3MP4ConditionalAndErrors(t *testing.T) {
	store := &playbackStoreFake{body: []byte("abcdef")}
	req := httptest.NewRequest(http.MethodGet, "/playback", nil)
	req.Header.Set("If-None-Match", `"v1"`)
	rr := httptest.NewRecorder()
	if err := ServeMP4(rr, req, MediaPlaybackConfig{StorageDriver: "s3"}, store, "test.mp4"); err != nil || rr.Code != 304 || store.headCalls != 1 || store.openCalls != 0 {
		t.Fatalf("conditional status=%d heads=%d opens=%d err=%v", rr.Code, store.headCalls, store.openCalls, err)
	}
	for _, tc := range []struct {
		name     string
		ifRange  string
		status   int
		body     string
		offset   int64
		end      int64
		readByte int64
	}{
		{name: "no validator", status: 206, body: "bcd", offset: 1, end: 3, readByte: 3},
		{name: "matching strong etag", ifRange: `"v1"`, status: 206, body: "bcd", offset: 1, end: 3, readByte: 3},
		{name: "matching etag surrounded by whitespace", ifRange: ` "v1" `, status: 206, body: "bcd", offset: 1, end: 3, readByte: 3},
		{name: "weak etag does not match", ifRange: `W/"v1"`, status: 200, body: "abcdef", offset: 0, end: 5, readByte: 6},
		{name: "mismatching etag", ifRange: `"older"`, status: 200, body: "abcdef", offset: 0, end: 5, readByte: 6},
		{name: "matching date", ifRange: time.Unix(1700000000, 0).UTC().Format(http.TimeFormat), status: 206, body: "bcd", offset: 1, end: 3, readByte: 3},
		{name: "date with trailing whitespace is invalid", ifRange: time.Unix(1700000000, 0).UTC().Format(http.TimeFormat) + " ", status: 200, body: "abcdef", offset: 0, end: 5, readByte: 6},
		{name: "mismatching date", ifRange: time.Unix(1700000001, 0).UTC().Format(http.TimeFormat), status: 200, body: "abcdef", offset: 0, end: 5, readByte: 6},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &playbackStoreFake{body: []byte("abcdef")}
			req := httptest.NewRequest(http.MethodGet, "/playback", nil)
			req.Header.Set("Range", "bytes=1-3")
			if tc.ifRange != "" {
				req.Header.Set("If-Range", tc.ifRange)
			}
			rr := httptest.NewRecorder()
			err := ServeMP4(rr, req, MediaPlaybackConfig{StorageDriver: "s3"}, store, "test.mp4")
			if err != nil || rr.Code != tc.status || rr.Body.String() != tc.body || store.offset != tc.offset || store.end != tc.end || store.readBytes != tc.readByte {
				t.Errorf("If-Range=%q status=%d body=%q opened=%d-%d bytes=%d err=%v", tc.ifRange, rr.Code, rr.Body.String(), store.offset, store.end, store.readBytes, err)
			}
		})
	}

	for _, tc := range []struct {
		name    string
		headErr error
		openErr error
		want    string
	}{
		{"missing on head", interfaces.ErrMediaObjectNotFound, nil, "playback_file_not_found"},
		{"invalid path", interfaces.ErrMediaObjectInvalidPath, nil, "playback_file_invalid"},
		{"missing on open", nil, interfaces.ErrMediaObjectNotFound, "playback_file_not_found"},
		{"backend error", nil, errors.New("backend unavailable"), "backend unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &playbackStoreFake{body: []byte("abcdef"), headErr: tc.headErr, openErr: tc.openErr}
			rr := httptest.NewRecorder()
			err := ServeMP4(rr, httptest.NewRequest(http.MethodGet, "/playback", nil), MediaPlaybackConfig{StorageDriver: "s3"}, store, "test.mp4")
			if err == nil || err.Error() != tc.want || rr.Body.Len() != 0 || rr.Header().Get("Content-Type") != "" {
				t.Fatalf("err=%v body=%q headers=%v", err, rr.Body.String(), rr.Header())
			}
		})
	}
}

func TestServeS3MP4PreconditionsAvoidObjectReads(t *testing.T) {
	for _, tc := range []struct {
		name   string
		header string
		value  string
		status int
	}{
		{name: "if match", header: "If-Match", value: `"older"`, status: http.StatusPreconditionFailed},
		{name: "if unmodified since", header: "If-Unmodified-Since", value: time.Unix(1699999999, 0).UTC().Format(http.TimeFormat), status: http.StatusPreconditionFailed},
		{name: "if none match", header: "If-None-Match", value: `"v1"`, status: http.StatusNotModified},
		{name: "if modified since", header: "If-Modified-Since", value: time.Unix(1700000000, 0).UTC().Format(http.TimeFormat), status: http.StatusNotModified},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &playbackStoreFake{body: []byte("abcdef")}
			req := httptest.NewRequest(http.MethodGet, "/playback", nil)
			req.Header.Set(tc.header, tc.value)
			rr := httptest.NewRecorder()
			if err := ServeMP4(rr, req, MediaPlaybackConfig{StorageDriver: "s3"}, store, "test.mp4"); err != nil {
				t.Fatal(err)
			}
			if rr.Code != tc.status || store.headCalls != 1 || store.openCalls != 0 || store.readBytes != 0 {
				t.Fatalf("status=%d heads=%d opens=%d bytes=%d", rr.Code, store.headCalls, store.openCalls, store.readBytes)
			}
		})
	}
}

func TestServeStoredS3EvidenceUsesBoundedRemoteRange(t *testing.T) {
	store := &playbackStoreFake{body: []byte("abcdefghij")}
	req := httptest.NewRequest(http.MethodGet, "/evidence", nil)
	req.Header.Set("Range", "bytes=2-4")
	req.Header.Set("If-Range", `"v1"`)
	rr := httptest.NewRecorder()
	err := ServeStoredDownload(rr, req, MediaEvidenceStorageConfig{StorageDriver: "s3", Store: store}, "evidence/s3/clips/test.mp4", "video/mp4", "test.mp4")
	if err != nil || rr.Code != http.StatusPartialContent || rr.Body.String() != "cde" {
		t.Fatalf("status=%d body=%q err=%v", rr.Code, rr.Body.String(), err)
	}
	if store.headCalls != 1 || store.openCalls != 1 || store.offset != 2 || store.end != 4 || store.readBytes != 3 {
		t.Fatalf("heads=%d opens=%d range=%d-%d bytes=%d", store.headCalls, store.openCalls, store.offset, store.end, store.readBytes)
	}
	if got := rr.Header().Get("Content-Disposition"); got != `attachment; filename="test.mp4"` {
		t.Fatalf("Content-Disposition=%q", got)
	}
}

type partialFailureReader struct{ sent bool }

func (r *partialFailureReader) Read(p []byte) (int, error) {
	if r.sent {
		return 0, errors.New("connection lost")
	}
	r.sent = true
	return copy(p, "abc"), nil
}
func (*partialFailureReader) Close() error { return nil }

func TestServeS3MP4DoesNotAppendAnErrorAfterStreaming(t *testing.T) {
	store := &playbackStoreFake{body: []byte("abcdefghij"), reader: &partialFailureReader{}}
	rr := httptest.NewRecorder()
	err := ServeMP4(rr, httptest.NewRequest(http.MethodGet, "/playback", nil), MediaPlaybackConfig{StorageDriver: "s3"}, store, "test.mp4")
	if err != http.ErrAbortHandler || rr.Code != 200 || rr.Body.String() != "abc" {
		t.Fatalf("status=%d body=%q err=%v", rr.Code, rr.Body.String(), err)
	}
	if store.readBytes != 3 || store.closeCalls != 1 {
		t.Fatalf("upstream bytes read=%d closes=%d, want 3 bytes and a close", store.readBytes, store.closeCalls)
	}
}

type truncatedReader struct{ sent bool }

func (r *truncatedReader) Read(p []byte) (int, error) {
	if r.sent {
		return 0, io.EOF
	}
	r.sent = true
	return copy(p, "abc"), nil
}
func (*truncatedReader) Close() error { return nil }

func TestServeS3MP4AbortsTruncatedObjectBody(t *testing.T) {
	store := &playbackStoreFake{body: []byte("abcdefghij"), reader: &truncatedReader{}}
	rr := httptest.NewRecorder()
	err := ServeMP4(rr, httptest.NewRequest(http.MethodGet, "/playback", nil), MediaPlaybackConfig{StorageDriver: "s3"}, store, "test.mp4")
	if err != http.ErrAbortHandler || rr.Code != http.StatusOK || rr.Body.String() != "abc" {
		t.Fatalf("status=%d body=%q err=%v", rr.Code, rr.Body.String(), err)
	}
	if store.readBytes != 3 || store.closeCalls != 1 {
		t.Fatalf("upstream bytes read=%d closes=%d, want 3 bytes and a close", store.readBytes, store.closeCalls)
	}
}

type cancelAfterChunkReader struct {
	cancel context.CancelFunc
	sent   bool
}

func (r *cancelAfterChunkReader) Read(p []byte) (int, error) {
	if r.sent {
		return 0, context.Canceled
	}
	r.sent = true
	n := copy(p, "abc")
	r.cancel()
	return n, nil
}
func (*cancelAfterChunkReader) Close() error { return nil }

func TestServeS3MP4AbortsCanceledDownstreamTransfer(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	store := &playbackStoreFake{body: []byte("abcdefghij"), reader: &cancelAfterChunkReader{cancel: cancel}}
	req := httptest.NewRequest(http.MethodGet, "/playback", nil).WithContext(ctx)
	rr := httptest.NewRecorder()
	err := ServeMP4(rr, req, MediaPlaybackConfig{StorageDriver: "s3"}, store, "test.mp4")
	if err != http.ErrAbortHandler || rr.Code != http.StatusOK || rr.Body.String() != "abc" {
		t.Fatalf("status=%d body=%q err=%v", rr.Code, rr.Body.String(), err)
	}
	if store.readBytes != 3 || store.closeCalls != 1 {
		t.Fatalf("upstream bytes read=%d closes=%d, want 3 bytes and a close", store.readBytes, store.closeCalls)
	}
}

func TestServeMP4KeepsLocalRangePlayback(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "test.mp4"), []byte("abcdefghij"), 0o600); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/playback", nil)
	req.Header.Set("Range", "bytes=2-4")
	rr := httptest.NewRecorder()
	if err := ServeMP4(rr, req, MediaPlaybackConfig{StorageDriver: "local", BasePath: dir}, nil, "test.mp4"); err != nil {
		t.Fatal(err)
	}
	if rr.Code != 206 || rr.Body.String() != "cde" || !strings.HasPrefix(rr.Header().Get("Content-Range"), "bytes 2-4/") {
		t.Fatalf("status=%d body=%q headers=%v", rr.Code, rr.Body.String(), rr.Header())
	}
}
