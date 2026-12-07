package usecase_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"io"
	"testing"

	"github.com/tagokoro/tag-judge/backend/internal/apperror"
	"github.com/tagokoro/tag-judge/backend/internal/domain"
	"github.com/tagokoro/tag-judge/backend/internal/usecase"
)

type fakeAvatarStorage struct {
	objects   map[string][]byte
	deleteErr error
}

func newFakeAvatarStorage() *fakeAvatarStorage {
	return &fakeAvatarStorage{objects: map[string][]byte{}}
}

func (s *fakeAvatarStorage) PutAvatar(_ context.Context, avatarID string, png []byte) error {
	s.objects[avatarID] = png
	return nil
}

func (s *fakeAvatarStorage) GetAvatar(_ context.Context, avatarID string) (io.ReadCloser, error) {
	png, ok := s.objects[avatarID]
	if !ok {
		return nil, apperror.NotFound("AVATAR_NOT_FOUND", "avatar not found")
	}
	return io.NopCloser(bytes.NewReader(png)), nil
}

func (s *fakeAvatarStorage) DeleteAvatar(_ context.Context, avatarID string) error {
	if s.deleteErr != nil {
		return s.deleteErr
	}
	delete(s.objects, avatarID)
	return nil
}

func testPNG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestSetMyAvatarReplacesThePicture(t *testing.T) {
	profiles := authorProfiles()
	avatars := newFakeAvatarStorage()
	use := usecase.NewUserProfileUsecase(profiles, avatars)

	first, err := use.SetMyAvatar(context.Background(), authorActor(), testPNG(t))
	if err != nil {
		t.Fatalf("SetMyAvatar returned error: %v", err)
	}
	if first.AvatarID == nil || !domain.ValidAvatarID(*first.AvatarID) {
		t.Fatalf("avatar id = %v", first.AvatarID)
	}
	second, err := use.SetMyAvatar(context.Background(), authorActor(), testPNG(t))
	if err != nil {
		t.Fatalf("second SetMyAvatar returned error: %v", err)
	}
	if *second.AvatarID == *first.AvatarID {
		t.Fatal("a new picture kept the old id")
	}
	if _, ok := avatars.objects[*first.AvatarID]; ok || len(avatars.objects) != 1 {
		t.Fatalf("objects = %d, old kept = %v", len(avatars.objects), ok)
	}
}

func TestSetMyAvatarKeepsGoingWhenTheOldPictureStays(t *testing.T) {
	profiles := authorProfiles()
	old := "0123456789abcdef0123456789abcdef"
	profiles.profile.AvatarID = &old
	avatars := newFakeAvatarStorage()
	avatars.deleteErr = errors.New("s3 unavailable")
	use := usecase.NewUserProfileUsecase(profiles, avatars)

	profile, err := use.SetMyAvatar(context.Background(), authorActor(), testPNG(t))
	if err != nil {
		t.Fatalf("SetMyAvatar returned error: %v", err)
	}
	if *profile.AvatarID == old {
		t.Fatal("profile still points at the old picture")
	}
}

func TestSetMyAvatarRemovesTheUploadWhenTheProfileFails(t *testing.T) {
	profiles := authorProfiles()
	profiles.setAvatarErr = errors.New("database unavailable")
	avatars := newFakeAvatarStorage()
	use := usecase.NewUserProfileUsecase(profiles, avatars)

	if _, err := use.SetMyAvatar(context.Background(), authorActor(), testPNG(t)); err == nil {
		t.Fatal("SetMyAvatar succeeded")
	}
	if len(avatars.objects) != 0 {
		t.Fatalf("left %d objects behind", len(avatars.objects))
	}
}

func TestSetMyAvatarErrors(t *testing.T) {
	use := usecase.NewUserProfileUsecase(authorProfiles(), newFakeAvatarStorage())
	_, err := use.SetMyAvatar(context.Background(), authorActor(), []byte("not an image"))
	assertAppError(t, err, apperror.ErrInvalidInput, "INVALID_AVATAR_IMAGE", "avatar must be a PNG, JPEG, or WebP image")

	use = usecase.NewUserProfileUsecase(&fakeUserProfileRepository{}, newFakeAvatarStorage())
	_, err = use.SetMyAvatar(context.Background(), authorActor(), testPNG(t))
	assertAppError(t, err, apperror.ErrConflict, "HANDLE_REQUIRED", "create a handle before changing your profile")
}

func TestDeleteMyAvatar(t *testing.T) {
	profiles := authorProfiles()
	avatars := newFakeAvatarStorage()
	use := usecase.NewUserProfileUsecase(profiles, avatars)
	// Without a picture there is nothing to do.
	if err := use.DeleteMyAvatar(context.Background(), authorActor()); err != nil {
		t.Fatalf("DeleteMyAvatar without a picture returned error: %v", err)
	}

	if _, err := use.SetMyAvatar(context.Background(), authorActor(), testPNG(t)); err != nil {
		t.Fatal(err)
	}
	if err := use.DeleteMyAvatar(context.Background(), authorActor()); err != nil {
		t.Fatalf("DeleteMyAvatar returned error: %v", err)
	}
	if profiles.profile.AvatarID != nil || len(avatars.objects) != 0 {
		t.Fatalf("avatar = %v, objects = %d", profiles.profile.AvatarID, len(avatars.objects))
	}
}

func TestOpenAvatarRejectsMalformedIDs(t *testing.T) {
	use := usecase.NewUserProfileUsecase(authorProfiles(), newFakeAvatarStorage())
	if _, err := use.OpenAvatar(context.Background(), "../submissions/x"); !errors.Is(err, apperror.ErrNotFound) {
		t.Fatalf("err = %v, want not found", err)
	}
}
