package shared

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/macielcr7/vms-gateway/internal/application/port/interfaces"
	requestcontext "github.com/macielcr7/vms-gateway/internal/domain/entity/common/request_context"
	evidenceartifact "github.com/macielcr7/vms-gateway/internal/domain/entity/vms/evidence_artifact"
	evidenceartifactrepo "github.com/macielcr7/vms-gateway/internal/domain/repository/vms/evidence_artifact"
)

type recordingEvidenceStore struct {
	interfaces.MediaPlaybackStore
	puts, deletes int
	bytes         []byte
	afterPut      func()
	putErr        error
}

func (s *recordingEvidenceStore) Put(_ context.Context, _, _ string, body io.ReadSeeker, size int64) error {
	s.puts++
	var err error
	s.bytes, err = io.ReadAll(io.LimitReader(body, size))
	if s.afterPut != nil {
		s.afterPut()
	}
	return errors.Join(err, s.putErr)
}

func (s *recordingEvidenceStore) Delete(ctx context.Context, _ string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.deletes++
	s.bytes = nil
	return nil
}

func TestMediaEvidenceCleansUpUnpublishedObjects(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name           string
		putError       error
		persistError   error
		cancelAfterPut bool
		wantDeleted    bool
	}{
		{name: "storage failure", putError: io.ErrUnexpectedEOF, wantDeleted: true},
		{name: "conflicting key", putError: interfaces.ErrMediaObjectExists},
		{name: "metadata rejected", persistError: interfaces.ErrInvalidArgument, wantDeleted: true},
		{name: "metadata outcome unknown", persistError: interfaces.ErrUnavailable},
		{name: "request cancelled before metadata", cancelAfterPut: true, wantDeleted: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			generator := NewMediaGenerator(MediaGenerationConfig{TempDir: t.TempDir()})
			job, err := generator.Begin(ctx, "")
			require.NoError(t, err)
			defer job.Close()
			result := stageMediaTestFile(t, job, "clip.mp4", "video/mp4", "content")
			store := &recordingEvidenceStore{putErr: tc.putError}
			if tc.cancelAfterPut {
				store.afterPut = cancel
			}
			registrations := 0
			err = job.PublishEvidence(MediaEvidenceStorageConfig{StorageDriver: "s3", Store: store}, requestcontext.RequestContext{},
				evidenceartifactrepo.CreateParams{Kind: "clip"}, result,
				func(_ context.Context, _ requestcontext.RequestContext, params evidenceartifactrepo.CreateParams) (evidenceartifact.EvidenceArtifact, error) {
					registrations++
					require.Equal(t, 1, store.puts)
					require.Equal(t, "content", string(store.bytes))
					require.Contains(t, params.FilePath, "evidence/s3/clips/")
					return evidenceartifact.EvidenceArtifact{}, tc.persistError
				})
			require.Error(t, err)
			require.Equal(t, 1, store.puts)
			if tc.cancelAfterPut || tc.putError != nil {
				require.Zero(t, registrations)
			} else {
				require.Equal(t, 1, registrations)
			}
			if tc.wantDeleted {
				require.Equal(t, 1, store.deletes)
				require.Empty(t, store.bytes)
			} else {
				require.Zero(t, store.deletes)
			}
		})
	}
}
