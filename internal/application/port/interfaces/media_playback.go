package interfaces

import (
	"context"
	"errors"
	"io"
	"time"
)

var (
	// ErrMediaObjectNotFound indicates that the requested playback object is absent.
	ErrMediaObjectNotFound = errors.New("media object not found")
	// ErrMediaObjectInvalidPath indicates that an object key escapes the media namespace.
	ErrMediaObjectInvalidPath = errors.New("invalid media object path")
	// ErrMediaObjectExists indicates that another object already occupies the key.
	ErrMediaObjectExists = errors.New("media object already exists")
)

// MediaObjectInfo describes a playback object without loading its contents.
type MediaObjectInfo struct {
	Size         int64
	LastModified time.Time
	ETag         string
}

// MediaPlaybackStore reads an object starting at an offset without buffering it entirely.
type MediaPlaybackStore interface {
	Head(ctx context.Context, relativePath string) (MediaObjectInfo, error)
	Open(ctx context.Context, relativePath string, start, end int64, etag string) (io.ReadCloser, error)
}

// MediaEvidenceStore publishes completed artifacts and streams subsequent downloads.
type MediaEvidenceStore interface {
	MediaPlaybackStore
	Put(ctx context.Context, relativePath, contentType string, body io.ReadSeeker, size int64) error
	Delete(ctx context.Context, relativePath string) error
}
