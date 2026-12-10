package judgeinfra

import (
	"context"
	"errors"
	"io"
	"os"
	"testing"

	"github.com/tagokoro/tag-judge/backend/internal/apperror"
)

func TestS3AvatarStorageRoundTripOnAWSEmulator(t *testing.T) {
	if os.Getenv("AWS_EMULATOR_S3_INTEGRATION") != "1" {
		t.Skip("set AWS_EMULATOR_S3_INTEGRATION=1 to run against AWS Emulator")
	}

	endpoint := os.Getenv("AWS_ENDPOINT_URL")
	if endpoint == "" {
		endpoint = "https://127.0.0.1:9297"
	}
	bucket := os.Getenv("JUDGE_STORAGE_BUCKET")
	if bucket == "" {
		bucket = "judge-storage"
	}
	region := os.Getenv("AWS_DEFAULT_REGION")
	if region == "" {
		region = "ap-northeast-1"
	}

	ctx := context.Background()
	cfg, err := LoadAWSConfig(ctx, region)
	if err != nil {
		t.Fatalf("LoadAWSConfig returned error: %v", err)
	}
	storage := NewS3AvatarStorage(cfg, bucket, endpoint)

	if err := storage.PutAvatar(ctx, testAvatarID, []byte("png")); err != nil {
		t.Fatalf("PutAvatar returned error: %v", err)
	}
	body, err := storage.GetAvatar(ctx, testAvatarID)
	if err != nil {
		t.Fatalf("GetAvatar returned error: %v", err)
	}
	got, _ := io.ReadAll(body)
	body.Close()
	if string(got) != "png" {
		t.Fatalf("avatar = %q", got)
	}
	if err := storage.DeleteAvatar(ctx, testAvatarID); err != nil {
		t.Fatalf("DeleteAvatar returned error: %v", err)
	}
	if _, err := storage.GetAvatar(ctx, testAvatarID); !errors.Is(err, apperror.ErrNotFound) {
		t.Fatalf("GetAvatar after delete err = %v, want not found", err)
	}
}
