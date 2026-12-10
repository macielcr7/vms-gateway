package s3

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
)

func TestPlaybackStoreUsesConverterKeyAndStreamsRange(t *testing.T) {
	var mu sync.Mutex
	var methods []string
	var remoteAddrs []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		methods = append(methods, r.Method+" "+r.URL.Path)
		remoteAddrs = append(remoteAddrs, r.RemoteAddr)
		mu.Unlock()
		if r.URL.Path != "/media/raw/recordings/test.mp4" {
			t.Errorf("object path = %q", r.URL.Path)
			http.Error(w, "unexpected key", http.StatusNotFound)
			return
		}
		w.Header().Set("ETag", `"v1"`)
		w.Header().Set("Last-Modified", "Tue, 14 Nov 2023 22:13:20 GMT")
		if r.Method == http.MethodHead {
			w.Header().Set("Content-Length", "10")
			return
		}
		if r.Header.Get("Range") != "bytes=3-9" || r.Header.Get("If-Match") != `"v1"` {
			t.Errorf("range=%q If-Match=%q", r.Header.Get("Range"), r.Header.Get("If-Match"))
		}
		w.Header().Set("Content-Length", "7")
		w.Header().Set("Content-Range", "bytes 3-9/10")
		w.WriteHeader(http.StatusPartialContent)
		_, _ = io.WriteString(w, "defghij")
	}))
	defer server.Close()
	client := awss3.New(awss3.Options{
		Region:       "us-east-1",
		BaseEndpoint: aws.String(server.URL),
		UsePathStyle: true,
		Credentials:  aws.NewCredentialsCache(credentials.NewStaticCredentialsProvider("test", "test", "")),
		HTTPClient:   server.Client(),
	})
	store := &PlaybackStore{client: client, bucket: "media", prefix: "raw"}
	info, err := store.Head(context.Background(), "recordings/test.mp4")
	if err != nil || info.Size != 10 || info.ETag != `"v1"` || info.LastModified.IsZero() {
		t.Fatalf("Head() = %+v, %v", info, err)
	}
	body, err := store.Open(context.Background(), "recordings/test.mp4", 3, 9, info.ETag)
	if err != nil {
		t.Fatal(err)
	}
	defer body.Close()
	data, err := io.ReadAll(body)
	if err != nil || string(data) != "defghij" {
		t.Fatalf("body=%q err=%v", data, err)
	}
	mu.Lock()
	defer mu.Unlock()
	if strings.Join(methods, ",") != "HEAD /media/raw/recordings/test.mp4,GET /media/raw/recordings/test.mp4" {
		t.Fatalf("requests=%v", methods)
	}
	if len(remoteAddrs) != 2 || remoteAddrs[0] != remoteAddrs[1] {
		t.Fatalf("HEAD and GET did not reuse one connection: remote addresses %v", remoteAddrs)
	}
}

func TestPlaybackStoreRejectsInvalidKeysAndMapsNotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()
	store := &PlaybackStore{
		client: awss3.New(awss3.Options{
			Region: "us-east-1", BaseEndpoint: aws.String(server.URL), UsePathStyle: true,
			Credentials: aws.NewCredentialsCache(credentials.NewStaticCredentialsProvider("test", "test", "")), HTTPClient: server.Client(),
		}),
		bucket: "media", prefix: "raw",
	}
	for _, name := range []string{"", "..", "../outside.mp4", "/absolute.mp4", `..\outside.mp4`} {
		if _, err := store.Head(context.Background(), name); !errors.Is(err, interfaces.ErrMediaObjectInvalidPath) {
			t.Errorf("Head(%q) err=%v", name, err)
		}
	}
	if _, err := store.Head(context.Background(), "missing.mp4"); !errors.Is(err, interfaces.ErrMediaObjectNotFound) {
		t.Fatalf("missing object err=%v", err)
	}
	if _, err := NewPlaybackStore(context.Background(), Config{}); err == nil {
		t.Fatal("missing bucket should fail startup configuration")
	}
}

func TestPlaybackStoreRejectsEndpointThatIgnoresRange(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "10")
		_, _ = io.WriteString(w, "abcdefghij")
	}))
	defer server.Close()
	store := &PlaybackStore{
		client: awss3.New(awss3.Options{
			Region: "us-east-1", BaseEndpoint: aws.String(server.URL), UsePathStyle: true,
			Credentials: aws.NewCredentialsCache(credentials.NewStaticCredentialsProvider("test", "test", "")), HTTPClient: server.Client(),
		}),
		bucket: "media",
	}
	if _, err := store.Open(context.Background(), "recordings/test.mp4", 3, 5, ""); err == nil {
		t.Fatal("expected an error when the S3 endpoint ignores the requested range")
	}
}
