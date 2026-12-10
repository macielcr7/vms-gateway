package live_stream_session

import (
	"testing"
	"time"
)

func TestLiveStreamSession_CarriesIdentityFields(t *testing.T) {
	expiresAt := time.Date(2026, 3, 14, 12, 0, 0, 0, time.UTC)
	session := LiveStreamSession{
		ID:        55,
		DvrID:     1,
		CameraID:  10,
		UserID:    77,
		StreamID:  "camera-1-10",
		ExpiresAt: expiresAt,
	}

	if session.ID != 55 || session.DvrID != 1 || session.CameraID != 10 || session.UserID != 77 {
		t.Fatalf("session=%+v", session)
	}
	if session.StreamID != "camera-1-10" || !session.ExpiresAt.Equal(expiresAt) {
		t.Fatalf("session=%+v", session)
	}
}

func TestDeleteResult_CarriesDeletedSession(t *testing.T) {
	result := DeleteResult{
		Deleted: true,
		Session: LiveStreamSession{ID: 91, CameraID: 11},
	}

	if !result.Deleted || result.Session.ID != 91 || result.Session.CameraID != 11 {
		t.Fatalf("result=%+v", result)
	}
}
