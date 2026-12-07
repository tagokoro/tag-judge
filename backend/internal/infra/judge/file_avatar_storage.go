package judgeinfra

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/tagokoro/tag-judge/backend/internal/apperror"
	"github.com/tagokoro/tag-judge/backend/internal/domain"
)

// FileAvatarStorage keeps avatars on local disk when AWS is not configured,
// under the same root and key layout as the S3 bucket.
type FileAvatarStorage struct {
	files *FileSourceCodeStorage
}

func NewFileAvatarStorage(root string) *FileAvatarStorage {
	return &FileAvatarStorage{files: NewFileSourceCodeStorage(root)}
}

func (s *FileAvatarStorage) PutAvatar(_ context.Context, avatarID string, png []byte) error {
	path, err := s.path(avatarID)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, png, 0o600)
}

func (s *FileAvatarStorage) GetAvatar(_ context.Context, avatarID string) (io.ReadCloser, error) {
	path, err := s.path(avatarID)
	if err != nil {
		return nil, err
	}
	file, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, apperror.NotFound("AVATAR_NOT_FOUND", "avatar not found")
	}
	return file, err
}

func (s *FileAvatarStorage) DeleteAvatar(_ context.Context, avatarID string) error {
	path, err := s.path(avatarID)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func (s *FileAvatarStorage) path(avatarID string) (string, error) {
	key, err := avatarKey(avatarID)
	if err != nil {
		return "", err
	}
	return s.files.objectPath(key)
}

// avatarKey is where an avatar lives in the bucket. The id check keeps a
// caller from naming any other object.
func avatarKey(avatarID string) (string, error) {
	if !domain.ValidAvatarID(avatarID) {
		return "", fmt.Errorf("invalid avatar id %q", avatarID)
	}
	return "avatars/" + avatarID + ".png", nil
}
