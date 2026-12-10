package s3

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	s3types "github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
	smithyhttp "github.com/aws/smithy-go/transport/http"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
)

// Config identifies the shared object storage namespace used by the converter.
type Config struct {
	Bucket         string
	Prefix         string
	Region         string
	Endpoint       string
	ForcePathStyle bool
}

type objectClient interface {
	HeadObject(context.Context, *s3.HeadObjectInput, ...func(*s3.Options)) (*s3.HeadObjectOutput, error)
	GetObject(context.Context, *s3.GetObjectInput, ...func(*s3.Options)) (*s3.GetObjectOutput, error)
	PutObject(context.Context, *s3.PutObjectInput, ...func(*s3.Options)) (*s3.PutObjectOutput, error)
	DeleteObject(context.Context, *s3.DeleteObjectInput, ...func(*s3.Options)) (*s3.DeleteObjectOutput, error)
}

// PlaybackStore streams media from S3 using the same key layout as vms-convert.
type PlaybackStore struct {
	client objectClient
	bucket string
	prefix string
}

// NewPlaybackStore constructs a reusable S3 client using the AWS credential chain.
func NewPlaybackStore(ctx context.Context, cfg Config) (*PlaybackStore, error) {
	bucket := strings.TrimSpace(cfg.Bucket)
	if bucket == "" {
		return nil, fmt.Errorf("MEDIA_BUCKET is required for s3 playback")
	}
	var options []func(*awsconfig.LoadOptions) error
	if region := strings.TrimSpace(cfg.Region); region != "" {
		options = append(options, awsconfig.WithRegion(region))
	}
	awsCfg, err := awsconfig.LoadDefaultConfig(ctx, options...)
	if err != nil {
		return nil, fmt.Errorf("load aws config: %w", err)
	}
	client := s3.NewFromConfig(awsCfg, func(options *s3.Options) {
		options.UsePathStyle = cfg.ForcePathStyle
		if endpoint := strings.TrimSpace(cfg.Endpoint); endpoint != "" {
			options.BaseEndpoint = aws.String(endpoint)
		}
	})
	return &PlaybackStore{client: client, bucket: bucket, prefix: strings.Trim(strings.TrimSpace(cfg.Prefix), "/")}, nil
}

// Head returns object metadata needed for HTTP preconditions and range handling.
func (s *PlaybackStore) Head(ctx context.Context, relativePath string) (interfaces.MediaObjectInfo, error) {
	key, err := s.objectKey(relativePath)
	if err != nil {
		return interfaces.MediaObjectInfo{}, err
	}
	result, err := s.client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: &s.bucket, Key: &key})
	if err != nil {
		return interfaces.MediaObjectInfo{}, mapObjectError(err)
	}
	if result.ContentLength == nil || *result.ContentLength < 0 {
		return interfaces.MediaObjectInfo{}, fmt.Errorf("s3 playback object has no valid size")
	}
	info := interfaces.MediaObjectInfo{Size: *result.ContentLength, ETag: aws.ToString(result.ETag)}
	if result.LastModified != nil {
		info.LastModified = *result.LastModified
	}
	return info, nil
}

// Open streams a bounded byte interval, pinned by ETag when available.
func (s *PlaybackStore) Open(ctx context.Context, relativePath string, start, end int64, etag string) (io.ReadCloser, error) {
	key, err := s.objectKey(relativePath)
	if err != nil {
		return nil, err
	}
	if start < 0 || end < start {
		return nil, fmt.Errorf("invalid object range")
	}
	input := &s3.GetObjectInput{Bucket: &s.bucket, Key: &key, Range: aws.String(fmt.Sprintf("bytes=%d-%d", start, end))}
	if etag != "" {
		input.IfMatch = aws.String(etag)
	}
	result, err := s.client.GetObject(ctx, input)
	if err != nil {
		return nil, mapObjectError(err)
	}
	if result.Body == nil {
		return nil, fmt.Errorf("s3 playback object has no body")
	}
	if !strings.HasPrefix(aws.ToString(result.ContentRange), fmt.Sprintf("bytes %d-%d/", start, end)) ||
		(result.ContentLength != nil && *result.ContentLength != end-start+1) {
		_ = result.Body.Close()
		return nil, fmt.Errorf("s3 playback response has an invalid content range")
	}
	return result.Body, nil
}

func (s *PlaybackStore) objectKey(relativePath string) (string, error) {
	trimmed := strings.TrimSpace(relativePath)
	if trimmed == "" {
		return "", interfaces.ErrMediaObjectInvalidPath
	}
	normalized := path.Clean(strings.ReplaceAll(trimmed, "\\", "/"))
	if normalized == "." || normalized == "/" || normalized == ".." ||
		strings.HasPrefix(normalized, "../") || path.IsAbs(normalized) {
		return "", interfaces.ErrMediaObjectInvalidPath
	}
	if s.prefix == "" {
		return normalized, nil
	}
	return s.prefix + "/" + normalized, nil
}

func mapObjectError(err error) error {
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.ErrorCode() {
		case "NotFound", "NoSuchKey", "404":
			return interfaces.ErrMediaObjectNotFound
		}
	}
	var responseErr *smithyhttp.ResponseError
	if errors.As(err, &responseErr) && responseErr.HTTPStatusCode() == 404 {
		return interfaces.ErrMediaObjectNotFound
	}
	var noSuchKey *s3types.NoSuchKey
	if errors.As(err, &noSuchKey) {
		return interfaces.ErrMediaObjectNotFound
	}
	return fmt.Errorf("s3 playback request: %w", err)
}
