package shared

import (
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/textproto"
	"strconv"
	"strings"
	"time"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
)

// remoteMediaReader opens a range lazily so ServeContent can implement HEAD,
// preconditions and single ranges without downloading the entire object.
type remoteMediaReader struct {
	ctx          context.Context
	store        interfaces.MediaPlaybackStore
	relativePath string
	size         int64
	end          int64
	etag         string
	position     int64
	body         io.ReadCloser
	err          error
}

func (r *remoteMediaReader) Seek(offset int64, whence int) (int64, error) {
	var base int64
	switch whence {
	case io.SeekStart:
	case io.SeekCurrent:
		base = r.position
	case io.SeekEnd:
		base = r.size
	default:
		return 0, fmt.Errorf("invalid seek mode")
	}
	if (offset > 0 && base > math.MaxInt64-offset) || (offset < 0 && base < math.MinInt64-offset) {
		return 0, fmt.Errorf("invalid seek offset")
	}
	next := base + offset
	if next < 0 {
		return 0, fmt.Errorf("invalid seek offset")
	}
	if next != r.position && r.body != nil {
		_ = r.body.Close()
		r.body = nil
	}
	r.position = next
	return next, nil
}

func (r *remoteMediaReader) Read(p []byte) (int, error) {
	if r.position >= r.size {
		return 0, io.EOF
	}
	if r.body == nil {
		body, err := r.store.Open(r.ctx, r.relativePath, r.position, r.end, r.etag)
		if err != nil {
			r.err = err
			return 0, err
		}
		r.body = body
	}
	n, err := r.body.Read(p)
	r.position += int64(n)
	if err != nil && (err != io.EOF || r.position <= r.end) {
		r.err = err
	}
	return n, err
}

// remoteRangeEnd bounds the S3 response to the bytes ServeContent will send.
// An If-Range mismatch makes ServeContent ignore Range, so that request needs
// the whole object. Matching ETags are strong compared and dates use the same
// second precision as net/http's If-Range handling.
func remoteRangeEnd(method, rangeHeader, ifRange, etag string, lastModified time.Time, size int64) int64 {
	end := size - 1
	if size <= 0 || !strings.HasPrefix(rangeHeader, "bytes=") || strings.Contains(rangeHeader, ",") {
		return end
	}
	if ifRange != "" && (method == http.MethodGet || method == http.MethodHead) && !ifRangeMatches(ifRange, etag, lastModified) {
		return end
	}
	start, finish, ok := strings.Cut(textproto.TrimString(strings.TrimPrefix(rangeHeader, "bytes=")), "-")
	start, finish = textproto.TrimString(start), textproto.TrimString(finish)
	if !ok || start == "" || finish == "" {
		return end
	}
	parsedStart, startErr := strconv.ParseInt(start, 10, 64)
	parsedEnd, endErr := strconv.ParseInt(finish, 10, 64)
	if startErr != nil || endErr != nil || parsedStart < 0 || parsedEnd < parsedStart || parsedEnd < 0 {
		return end
	}
	if parsedEnd < end {
		return parsedEnd
	}
	return end
}

// ifRangeMatches mirrors net/http's If-Range validator rules so the storage
// read stays bounded only when ServeContent will honor the requested range.
func ifRangeMatches(value, etag string, lastModified time.Time) bool {
	tag := textproto.TrimString(value)
	start := 0
	if strings.HasPrefix(tag, "W/") {
		start = 2
	}
	if len(tag[start:]) >= 2 && tag[start] == '"' {
		for i := start + 1; i < len(tag); i++ {
			c := tag[i]
			switch {
			case c == 0x21 || c >= 0x23 && c <= 0x7e || c >= 0x80:
			case c == '"':
				candidate := tag[:i+1]
				return candidate == etag && candidate[0] == '"'
			default:
				return false
			}
		}
		return false
	}
	if lastModified.IsZero() {
		return false
	}
	modifiedSince, err := http.ParseTime(value)
	return err == nil && modifiedSince.Unix() == lastModified.Unix()
}

func (r *remoteMediaReader) Close() {
	if r.body != nil {
		_ = r.body.Close()
	}
}

// pendingPlaybackWriter delays HTTP headers until the first byte is available,
// allowing an initial S3 failure to be mapped by the authenticated handler.
type pendingPlaybackWriter struct {
	destination http.ResponseWriter
	header      http.Header
	status      int
	committed   bool
	writeErr    error
}

func newPendingPlaybackWriter(destination http.ResponseWriter) *pendingPlaybackWriter {
	return &pendingPlaybackWriter{destination: destination, header: destination.Header().Clone()}
}

func (w *pendingPlaybackWriter) Header() http.Header { return w.header }
func (w *pendingPlaybackWriter) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
}
func (w *pendingPlaybackWriter) Write(p []byte) (int, error) {
	w.commit()
	n, err := w.destination.Write(p)
	if err == nil && n != len(p) {
		err = io.ErrShortWrite
	}
	if err != nil && w.writeErr == nil {
		w.writeErr = err
	}
	return n, err
}
func (w *pendingPlaybackWriter) commit() {
	if w.committed {
		return
	}
	for key := range w.destination.Header() {
		w.destination.Header().Del(key)
	}
	for key, values := range w.header {
		w.destination.Header()[key] = append([]string(nil), values...)
	}
	if w.status == 0 {
		w.status = http.StatusOK
	}
	w.destination.WriteHeader(w.status)
	w.committed = true
}
