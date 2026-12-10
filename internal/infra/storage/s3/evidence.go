package s3

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	smithyhttp "github.com/aws/smithy-go/transport/http"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
)

var _ interfaces.MediaEvidenceStore = (*PlaybackStore)(nil)

// Put atomically publishes a completed evidence artifact under the evidence prefix.
func (s *PlaybackStore) Put(ctx context.Context, relativePath, contentType string, body io.ReadSeeker, size int64) error {
	key, err := s.evidenceKey(relativePath)
	if err != nil {
		return err
	}
	if size <= 0 {
		return fmt.Errorf("invalid evidence object size")
	}
	_, err = s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:        &s.bucket,
		Key:           &key,
		Body:          body,
		ContentLength: aws.Int64(size),
		ContentType:   aws.String(contentType),
		IfNoneMatch:   aws.String("*"),
	})
	var responseErr *smithyhttp.ResponseError
	if errors.As(err, &responseErr) && responseErr.HTTPStatusCode() == http.StatusPreconditionFailed {
		return interfaces.ErrMediaObjectExists
	}
	if err != nil {
		return fmt.Errorf("put s3 evidence object: %w", err)
	}
	return nil
}

// Delete removes an evidence object if publication of its metadata fails.
func (s *PlaybackStore) Delete(ctx context.Context, relativePath string) error {
	key, err := s.evidenceKey(relativePath)
	if err != nil {
		return err
	}
	_, err = s.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: &s.bucket, Key: &key})
	if err != nil {
		err = mapObjectError(err)
		if !errors.Is(err, interfaces.ErrMediaObjectNotFound) {
			return err
		}
	}
	return nil
}

func (s *PlaybackStore) evidenceKey(relativePath string) (string, error) {
	normalized := path.Clean(strings.ReplaceAll(strings.TrimSpace(relativePath), "\\", "/"))
	if !strings.HasPrefix(normalized, "evidence/s3/") {
		return "", interfaces.ErrMediaObjectInvalidPath
	}
	return s.objectKey(normalized)
}
