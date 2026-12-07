package judgeinfra

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/tagokoro/tag-judge/backend/internal/apperror"
)

const testAvatarID = "0123456789abcdef0123456789abcdef"

func TestFileAvatarStorageRoundTrip(t *testing.T) {
	root := t.TempDir()
	storage := NewFileAvatarStorage(root)
	ctx := context.Background()

	if err := storage.PutAvatar(ctx, testAvatarID, []byte("png")); err != nil {
		t.Fatalf("PutAvatar returned error: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "avatars", testAvatarID+".png")); err != nil {
		t.Fatalf("avatar not under avatars/: %v", err)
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
	// Deleting twice is fine: a cleanup may race another.
	if err := storage.DeleteAvatar(ctx, testAvatarID); err != nil {
		t.Fatalf("second DeleteAvatar returned error: %v", err)
	}
}

func TestFileAvatarStorageRejectsOtherKeys(t *testing.T) {
	storage := NewFileAvatarStorage(t.TempDir())
	for _, id := range []string{"", "../secret", "submissions/x"} {
		if err := storage.PutAvatar(context.Background(), id, []byte("png")); err == nil {
			t.Fatalf("PutAvatar(%q) succeeded", id)
		}
	}
}
