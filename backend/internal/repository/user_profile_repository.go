package repository

import (
	"context"
	"io"

	"github.com/tagokoro/tag-judge/backend/internal/domain"
)

type CreateUserProfileParams struct {
	UserID string
	Handle string
}

type UserProfileRepository interface {
	Create(ctx context.Context, params CreateUserProfileParams) (*domain.UserProfile, error)
	FindByUserID(ctx context.Context, userID string) (*domain.UserProfile, error)
	FindByHandle(ctx context.Context, handle string) (*domain.UserProfile, error)
	// SetAvatar replaces the user's avatar id; nil removes it.
	SetAvatar(ctx context.Context, userID string, avatarID *string) (*domain.UserProfile, error)
}

// AvatarStorage keeps the normalized avatar PNGs, one object per avatar id.
type AvatarStorage interface {
	PutAvatar(ctx context.Context, avatarID string, png []byte) error
	// GetAvatar returns apperror.ErrNotFound when no such avatar exists.
	GetAvatar(ctx context.Context, avatarID string) (io.ReadCloser, error)
	DeleteAvatar(ctx context.Context, avatarID string) error
}
