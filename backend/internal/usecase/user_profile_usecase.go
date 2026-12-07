package usecase

import (
	"context"
	"errors"
	"io"
	"log/slog"

	"github.com/tagokoro/tag-judge/backend/internal/apperror"
	"github.com/tagokoro/tag-judge/backend/internal/auth"
	"github.com/tagokoro/tag-judge/backend/internal/domain"
	"github.com/tagokoro/tag-judge/backend/internal/repository"
)

type UserProfileUsecase struct {
	profiles repository.UserProfileRepository
	avatars  repository.AvatarStorage
}

func NewUserProfileUsecase(profiles repository.UserProfileRepository, avatars repository.AvatarStorage) *UserProfileUsecase {
	return &UserProfileUsecase{profiles: profiles, avatars: avatars}
}

// CreateMine gives the actor their handle, once. The handle is their only name
// and never changes afterwards.
func (u *UserProfileUsecase) CreateMine(ctx context.Context, actor auth.Actor, handle string) (*domain.UserProfile, error) {
	if err := validateActor(actor); err != nil {
		return nil, err
	}
	if !domain.ValidHandle(handle) {
		return nil, apperror.InvalidInput("INVALID_HANDLE", "handle must be 2-16 lowercase letters, digits, or single hyphens")
	}
	return u.profiles.Create(ctx, repository.CreateUserProfileParams{
		UserID: actor.UserID,
		Handle: handle,
	})
}

// FindMine returns the actor's profile, or nil while they have no handle.
func (u *UserProfileUsecase) FindMine(ctx context.Context, actor auth.Actor) (*domain.UserProfile, error) {
	if err := validateActor(actor); err != nil {
		return nil, err
	}
	profile, err := u.profiles.FindByUserID(ctx, actor.UserID)
	if errors.Is(err, apperror.ErrNotFound) {
		return nil, nil
	}
	return profile, err
}

func (u *UserProfileUsecase) GetByHandle(ctx context.Context, handle string) (*domain.UserProfile, error) {
	return u.profiles.FindByHandle(ctx, handle)
}

// LinkInput is one link of an update as the user typed it. Set is false when
// the request left the link out, which keeps it as it is.
type LinkInput struct {
	Set bool
	Raw string
}

type UpdateLinksInput struct {
	AtCoder LinkInput
	X       LinkInput
	GitHub  LinkInput
}

// UpdateMyLinks changes the links the input sets. Each is cleaned up and
// checked against its service's username rules; an empty one is removed.
func (u *UserProfileUsecase) UpdateMyLinks(ctx context.Context, actor auth.Actor, input UpdateLinksInput) (*domain.UserProfile, error) {
	if _, err := u.requireMine(ctx, actor); err != nil {
		return nil, err
	}
	params := repository.UpdateUserProfileLinksParams{UserID: actor.UserID}
	for _, link := range []struct {
		service domain.ExternalService
		input   LinkInput
		change  *repository.LinkChange
		code    string
		message string
	}{
		{domain.ExternalServiceAtCoder, input.AtCoder, &params.AtCoder, "INVALID_ATCODER_USERNAME", "atcoder must be 3-16 letters, digits, or underscores"},
		{domain.ExternalServiceX, input.X, &params.X, "INVALID_X_USERNAME", "x must be 1-15 letters, digits, or underscores"},
		{domain.ExternalServiceGitHub, input.GitHub, &params.GitHub, "INVALID_GITHUB_USERNAME", "github must be 1-39 letters, digits, or single hyphens, not starting or ending with a hyphen"},
	} {
		if !link.input.Set {
			continue
		}
		username, err := domain.NormalizeExternalUsername(link.service, link.input.Raw)
		if err != nil {
			return nil, apperror.InvalidInput(link.code, link.message)
		}
		*link.change = repository.LinkChange{Set: true, Value: username}
	}
	return u.profiles.UpdateLinks(ctx, params)
}

// SetMyAvatar replaces the actor's picture with data, normalized to a square
// PNG. The new picture is stored under a new id before the profile points at
// it, so the profile never names a missing object.
func (u *UserProfileUsecase) SetMyAvatar(ctx context.Context, actor auth.Actor, data []byte) (*domain.UserProfile, error) {
	profile, err := u.requireMine(ctx, actor)
	if err != nil {
		return nil, err
	}
	png, err := domain.NormalizeAvatar(data)
	switch {
	case errors.Is(err, domain.ErrAvatarTooLarge):
		return nil, apperror.InvalidInput("AVATAR_TOO_LARGE", "avatar must be at most 1 MB and 4096x4096 pixels")
	case errors.Is(err, domain.ErrUnsupportedAvatar):
		return nil, apperror.InvalidInput("INVALID_AVATAR_IMAGE", "avatar must be a PNG, JPEG, or WebP image")
	case err != nil:
		return nil, err
	}

	avatarID, err := randomHex(16)
	if err != nil {
		return nil, err
	}
	if err := u.avatars.PutAvatar(ctx, avatarID, png); err != nil {
		return nil, err
	}
	updated, err := u.profiles.SetAvatar(ctx, actor.UserID, &avatarID)
	if err != nil {
		u.deleteAvatar(ctx, &avatarID)
		return nil, err
	}
	u.deleteAvatar(ctx, profile.AvatarID)
	return updated, nil
}

// DeleteMyAvatar goes back to the handle's first letter. Having no picture
// already is not an error.
func (u *UserProfileUsecase) DeleteMyAvatar(ctx context.Context, actor auth.Actor) error {
	profile, err := u.requireMine(ctx, actor)
	if err != nil {
		return err
	}
	if profile.AvatarID == nil {
		return nil
	}
	if _, err := u.profiles.SetAvatar(ctx, actor.UserID, nil); err != nil {
		return err
	}
	u.deleteAvatar(ctx, profile.AvatarID)
	return nil
}

// OpenAvatar reads a stored picture. Anyone may, since the id is unguessable
// and only reachable through a public profile.
func (u *UserProfileUsecase) OpenAvatar(ctx context.Context, avatarID string) (io.ReadCloser, error) {
	if !domain.ValidAvatarID(avatarID) {
		return nil, apperror.NotFound("AVATAR_NOT_FOUND", "avatar not found")
	}
	return u.avatars.GetAvatar(ctx, avatarID)
}

func (u *UserProfileUsecase) requireMine(ctx context.Context, actor auth.Actor) (*domain.UserProfile, error) {
	profile, err := u.FindMine(ctx, actor)
	if err != nil {
		return nil, err
	}
	if profile == nil {
		return nil, apperror.Conflict("HANDLE_REQUIRED", "create a handle before changing your profile")
	}
	return profile, nil
}

// deleteAvatar removes a picture nothing points at any more. A leftover
// object is harmless, so a failure is only logged.
func (u *UserProfileUsecase) deleteAvatar(ctx context.Context, avatarID *string) {
	if avatarID == nil {
		return
	}
	if err := u.avatars.DeleteAvatar(ctx, *avatarID); err != nil {
		slog.WarnContext(ctx, "delete unused avatar", "avatar_id", *avatarID, "error", err)
	}
}
