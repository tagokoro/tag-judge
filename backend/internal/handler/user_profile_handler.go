package handler

import (
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/tagokoro/tag-judge/backend/internal/apperror"
	"github.com/tagokoro/tag-judge/backend/internal/auth"
	"github.com/tagokoro/tag-judge/backend/internal/domain"
	"github.com/tagokoro/tag-judge/backend/internal/usecase"
)

type UserProfileHandler struct {
	profiles *usecase.UserProfileUsecase
}

func NewUserProfileHandler(profiles *usecase.UserProfileUsecase) *UserProfileHandler {
	return &UserProfileHandler{profiles: profiles}
}

// CreateMine creates the caller's handle (POST /me/profile).
func (h *UserProfileHandler) CreateMine(w http.ResponseWriter, r *http.Request) {
	actor, _ := auth.ActorFromContext(r.Context())
	var request struct {
		Handle string `json:"handle"`
	}
	if err := decodeJSON(r, &request); err != nil {
		WriteError(w, r, apperror.InvalidInput("INVALID_REQUEST_BODY", "request body must be valid JSON"))
		return
	}

	profile, err := h.profiles.CreateMine(r.Context(), actor, request.Handle)
	if err != nil {
		WriteError(w, r, err)
		return
	}

	writeJSON(w, http.StatusCreated, newUserProfileResponse(*profile))
}

func (h *UserProfileHandler) GetByHandle(w http.ResponseWriter, r *http.Request) {
	profile, err := h.profiles.GetByHandle(r.Context(), chi.URLParam(r, "handle"))
	if err != nil {
		WriteError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, newUserProfileResponse(*profile))
}

// PutMyAvatar replaces the caller's picture (PUT /me/avatar). The body is the
// image file itself; its format is read from the bytes, not Content-Type.
func (h *UserProfileHandler) PutMyAvatar(w http.ResponseWriter, r *http.Request) {
	actor, _ := auth.ActorFromContext(r.Context())
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, domain.AvatarMaxBytes))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			WriteError(w, r, apperror.InvalidInput("AVATAR_TOO_LARGE", "avatar must be at most 1 MB and 4096x4096 pixels"))
			return
		}
		WriteError(w, r, apperror.InvalidInput("INVALID_REQUEST_BODY", "request body could not be read"))
		return
	}

	profile, err := h.profiles.SetMyAvatar(r.Context(), actor, data)
	if err != nil {
		WriteError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, newUserProfileResponse(*profile))
}

// DeleteMyAvatar goes back to the handle's first letter (DELETE /me/avatar).
func (h *UserProfileHandler) DeleteMyAvatar(w http.ResponseWriter, r *http.Request) {
	actor, _ := auth.ActorFromContext(r.Context())
	if err := h.profiles.DeleteMyAvatar(r.Context(), actor); err != nil {
		WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// GetAvatar serves a stored picture. A new upload gets a new id, so the
// response never changes and may be cached for good.
func (h *UserProfileHandler) GetAvatar(w http.ResponseWriter, r *http.Request) {
	body, err := h.profiles.OpenAvatar(r.Context(), chi.URLParam(r, "avatar_id"))
	if err != nil {
		WriteError(w, r, err)
		return
	}
	defer body.Close()

	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.WriteHeader(http.StatusOK)
	if _, err := io.Copy(w, body); err != nil {
		slog.WarnContext(r.Context(), "write avatar", "error", err)
	}
}

// userProfileResponse is the public profile: never the user id, email, or
// Google name.
type userProfileResponse struct {
	Handle    string  `json:"handle"`
	AvatarURL *string `json:"avatar_url"`
}

func newUserProfileResponse(profile domain.UserProfile) userProfileResponse {
	return userProfileResponse{Handle: profile.Handle, AvatarURL: avatarURL(profile.AvatarID)}
}

// avatarURL is the path the browser loads a picture from, through the
// frontend's /api rewrite; nil while the user has none.
func avatarURL(avatarID *string) *string {
	if avatarID == nil {
		return nil
	}
	url := "/api/v1/avatars/" + *avatarID
	return &url
}
