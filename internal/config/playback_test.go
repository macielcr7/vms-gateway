package config

import "testing"

func TestPlaybackStorageDriverFallsBackAndCanOverride(t *testing.T) {
	for _, tc := range []struct {
		media, playback, want string
	}{
		{"local", "", "local"},
		{"s3", "", "s3"},
		{"local", "s3", "s3"},
		{"s3", "local", "local"},
	} {
		cfg := Config{MediaStorageDriver: tc.media, MediaPlaybackStorageDriver: tc.playback}
		if got := cfg.PlaybackStorageDriver(); got != tc.want {
			t.Errorf("PlaybackStorageDriver(%q, %q) = %q, want %q", tc.media, tc.playback, got, tc.want)
		}
	}
}

func TestLoadPlaybackS3Config(t *testing.T) {
	setRequiredSecrets(t)
	t.Setenv("MEDIA_STORAGE_DRIVER", "local")
	t.Setenv("MEDIA_PLAYBACK_STORAGE_DRIVER", "s3")
	t.Setenv("MEDIA_BUCKET", "media")
	t.Setenv("MEDIA_PREFIX", "raw")
	t.Setenv("AWS_REGION", "us-east-1")
	t.Setenv("AWS_S3_ENDPOINT", "http://localhost:9000")
	t.Setenv("AWS_S3_FORCE_PATH_STYLE", "true")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PlaybackStorageDriver() != "s3" || cfg.MediaStorageDriver != "local" || cfg.MediaBucket != "media" ||
		cfg.MediaPrefix != "raw" || cfg.AWSRegion != "us-east-1" || cfg.AWSS3Endpoint != "http://localhost:9000" || !cfg.AWSS3ForcePathStyle {
		t.Fatal("playback storage override or S3 settings were not loaded")
	}
}
