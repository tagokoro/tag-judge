package handler

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/tagokoro/tag-judge/backend/internal/apperror"
	"github.com/tagokoro/tag-judge/backend/internal/auth"
	"github.com/tagokoro/tag-judge/backend/internal/domain"
	"github.com/tagokoro/tag-judge/backend/internal/usecase"
)

type UserProfileHandler struct {
	profiles *usecase.UserProfileUsecase
	content  *usecase.UserContentUsecase
}

func NewUserProfileHandler(profiles *usecase.UserProfileUsecase, content *usecase.UserContentUsecase) *UserProfileHandler {
	return &UserProfileHandler{profiles: profiles, content: content}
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

// GetByHandle returns the public profile with the profile page's tab counts,
// counted as the caller sees them.
func (h *UserProfileHandler) GetByHandle(w http.ResponseWriter, r *http.Request) {
	actor, _ := auth.ActorFromContext(r.Context())
	profile, err := h.profiles.GetByHandle(r.Context(), chi.URLParam(r, "handle"))
	if err != nil {
		WriteError(w, r, err)
		return
	}
	counts, err := h.content.Counts(r.Context(), actor, *profile)
	if err != nil {
		WriteError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, userPageResponse{
		userProfileResponse: newUserProfileResponse(*profile),
		LibraryCount:        counts.Libraries,
		ProblemCount:        counts.Problems,
	})
}

// ListLibraries lists the user's libraries across their categories
// (GET /users/{handle}/libraries), optionally in one category.
func (h *UserProfileHandler) ListLibraries(w http.ResponseWriter, r *http.Request) {
	limit, limitProvided, offset, ok := parseListPaging(w, r)
	if !ok {
		return
	}
	actor, _ := auth.ActorFromContext(r.Context())

	libraries, err := h.content.ListLibraries(r.Context(), actor, chi.URLParam(r, "handle"), r.URL.Query().Get("category"), limit, limitProvided, offset)
	if err != nil {
		WriteError(w, r, err)
		return
	}

	response := make([]libraryResponse, 0, len(libraries))
	for _, library := range libraries {
		response = append(response, newLibraryResponse(library))
	}
	writeJSON(w, http.StatusOK, response)
}

// ListProblems lists the problems the user created (GET /users/{handle}/problems).
func (h *UserProfileHandler) ListProblems(w http.ResponseWriter, r *http.Request) {
	limit, limitProvided, offset, ok := parseListPaging(w, r)
	if !ok {
		return
	}
	actor, _ := auth.ActorFromContext(r.Context())

	problems, err := h.content.ListProblems(r.Context(), actor, chi.URLParam(r, "handle"), limit, limitProvided, offset)
	if err != nil {
		WriteError(w, r, err)
		return
	}

	response := make([]problemResponse, 0, len(problems))
	for _, problem := range problems {
		response = append(response, newProblemResponse(problem))
	}
	writeJSON(w, http.StatusOK, response)
}

// Activity is the user's heatmap for the past year
// (GET /users/{handle}/activity). Only days with activity are listed.
func (h *UserProfileHandler) Activity(w http.ResponseWriter, r *http.Request) {
	actor, _ := auth.ActorFromContext(r.Context())
	activity, err := h.content.Activity(r.Context(), actor, chi.URLParam(r, "handle"))
	if err != nil {
		WriteError(w, r, err)
		return
	}

	days := make([]activityDayResponse, 0, len(activity.Days))
	for _, day := range activity.Days {
		days = append(days, activityDayResponse{
			Date:      day.Date.Format(time.DateOnly),
			Libraries: day.Libraries,
			Problems:  day.Problems,
			ACs:       day.ACs,
		})
	}
	writeJSON(w, http.StatusOK, activityResponse{
		From: activity.From.Format(time.DateOnly),
		To:   activity.To.Format(time.DateOnly),
		Days: days,
	})
}

// activityResponse carries dates as YYYY-MM-DD in Japan time.
type activityResponse struct {
	From string                `json:"from"`
	To   string                `json:"to"`
	Days []activityDayResponse `json:"days"`
}

type activityDayResponse struct {
	Date      string `json:"date"`
	Libraries int    `json:"libraries"`
	Problems  int    `json:"problems"`
	ACs       int    `json:"acs"`
}

func parseListPaging(w http.ResponseWriter, r *http.Request) (limit int, limitProvided bool, offset int, ok bool) {
	limit, limitProvided, err := parseOptionalInt(r, "limit")
	if err != nil {
		WriteError(w, r, apperror.InvalidInput("INVALID_LIMIT", "limit must be an integer"))
		return 0, false, 0, false
	}
	offset, _, err = parseOptionalInt(r, "offset")
	if err != nil {
		WriteError(w, r, apperror.InvalidInput("INVALID_OFFSET", "offset must be an integer"))
		return 0, false, 0, false
	}
	return limit, limitProvided, offset, true
}

// UpdateMine changes the caller's links (PATCH /me/profile). A link left out
// of the body keeps its value; null or "" removes it.
func (h *UserProfileHandler) UpdateMine(w http.ResponseWriter, r *http.Request) {
	actor, _ := auth.ActorFromContext(r.Context())
	var request struct {
		AtCoder jsonLinkField `json:"atcoder"`
		X       jsonLinkField `json:"x"`
		GitHub  jsonLinkField `json:"github"`
	}
	if err := decodeJSON(r, &request); err != nil {
		WriteError(w, r, apperror.InvalidInput("INVALID_REQUEST_BODY", "request body must be valid JSON with atcoder, x, or github as strings or null"))
		return
	}

	profile, err := h.profiles.UpdateMyLinks(r.Context(), actor, usecase.UpdateLinksInput{
		AtCoder: request.AtCoder.input(),
		X:       request.X.input(),
		GitHub:  request.GitHub.input(),
	})
	if err != nil {
		WriteError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, newUserProfileResponse(*profile))
}

// jsonLinkField tells a JSON field that was left out (Set false) from one
// that is null or a string (Set true; null reads as "").
type jsonLinkField struct {
	Set   bool
	Value string
}

func (o *jsonLinkField) UnmarshalJSON(data []byte) error {
	o.Set = true
	if string(data) == "null" {
		return nil
	}
	return json.Unmarshal(data, &o.Value)
}

func (o jsonLinkField) input() usecase.LinkInput {
	return usecase.LinkInput{Set: o.Set, Raw: o.Value}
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
	Handle        string                 `json:"handle"`
	AvatarURL     *string                `json:"avatar_url"`
	ExternalLinks []externalLinkResponse `json:"external_links"`
}

// externalLinkResponse is a link the user set. The URL is built here from
// the validated username, never taken from input.
type externalLinkResponse struct {
	Service  string `json:"service"`
	Username string `json:"username"`
	URL      string `json:"url"`
}

// userPageResponse is GET /users/{handle}: the profile and its tab counts.
type userPageResponse struct {
	userProfileResponse
	LibraryCount int `json:"library_count"`
	ProblemCount int `json:"problem_count"`
}

func newUserProfileResponse(profile domain.UserProfile) userProfileResponse {
	links := make([]externalLinkResponse, 0, len(domain.ExternalServices))
	for _, service := range domain.ExternalServices {
		if username := profile.Links.Username(service); username != nil {
			links = append(links, externalLinkResponse{
				Service:  string(service),
				Username: *username,
				URL:      domain.ExternalLinkURL(service, *username),
			})
		}
	}
	return userProfileResponse{Handle: profile.Handle, AvatarURL: avatarURL(profile.AvatarID), ExternalLinks: links}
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
