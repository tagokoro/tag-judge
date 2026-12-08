package router

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/tagokoro/tag-judge/backend/internal/handler"
	appmiddleware "github.com/tagokoro/tag-judge/backend/internal/middleware"
)

type Handlers struct {
	Problems        *handler.ProblemHandler
	TestCases       *handler.TestCaseHandler
	CodeRuns        *handler.CodeRunHandler
	Groups          *handler.GroupHandler
	Submissions     *handler.SubmissionHandler
	Me              *handler.MeHandler
	AuthHTTP        *handler.AuthHandler
	Auth            *appmiddleware.AuthMiddleware
	Profiles        *handler.UserProfileHandler
	Categories      *handler.CategoryHandler
	Libraries       *handler.LibraryHandler
	LibraryVersions *handler.LibraryVersionHandler
	// OAuth and MCP serve the Model Context Protocol endpoint and the
	// authorization server for it; a nil MCP leaves both unmounted.
	OAuth *handler.OAuthHandler
	MCP   http.Handler
}

func New(handlers Handlers) http.Handler {
	r := chi.NewRouter()
	r.Use(chimiddleware.RequestID)
	r.Use(chimiddleware.RealIP)
	r.Use(chimiddleware.Logger)
	r.Use(chimiddleware.Recoverer)
	r.Use(handlers.Auth.InjectActor)

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	r.Get("/api/v1/problems", handlers.Problems.List)
	r.With(handlers.Auth.RequireAuth).Post("/api/v1/problems", handlers.Problems.Create)
	r.Get("/api/v1/problems/{problem_id}", handlers.Problems.Get)
	r.With(handlers.Auth.RequireAuth).Patch("/api/v1/problems/{problem_id}", handlers.Problems.Update)
	r.With(handlers.Auth.RequireAuth).Delete("/api/v1/problems/{problem_id}", handlers.Problems.Delete)
	r.With(handlers.Auth.RequireAuth).Get("/api/v1/problems/{problem_id}/test-cases", handlers.TestCases.List)
	r.With(handlers.Auth.RequireAuth).Post("/api/v1/problems/{problem_id}/test-cases", handlers.TestCases.Create)
	r.With(handlers.Auth.RequireAuth).Patch("/api/v1/problems/{problem_id}/test-cases/{test_case_id}", handlers.TestCases.Update)
	r.With(handlers.Auth.RequireAuth).Delete("/api/v1/problems/{problem_id}/test-cases/{test_case_id}", handlers.TestCases.Delete)
	r.With(handlers.Auth.RequireAuth).Post("/api/v1/code-runs", handlers.CodeRuns.Create)
	r.With(handlers.Auth.RequireAuth).Get("/api/v1/code-runs", handlers.CodeRuns.List)
	r.With(handlers.Auth.RequireAuth).Get("/api/v1/code-runs/{code_run_id}", handlers.CodeRuns.Get)
	r.With(handlers.Auth.RequireAuth).Post("/api/v1/problems/{problem_id}/submissions", handlers.Submissions.Create)
	// Anyone may read a public submission; the usecase hides the rest.
	r.Get("/api/v1/submissions/{submission_id}", handlers.Submissions.Get)
	r.With(handlers.Auth.RequireAuth).Get("/api/v1/submissions", handlers.Submissions.List)
	r.Get("/api/v1/submissions/recent", handlers.Submissions.ListRecent)
	r.With(handlers.Auth.RequireAuth).Get("/api/v1/me", handlers.Me.Get)
	r.With(handlers.Auth.RequireAuth).Post("/api/v1/groups", handlers.Groups.Create)
	r.With(handlers.Auth.RequireAuth).Get("/api/v1/groups", handlers.Groups.List)
	r.With(handlers.Auth.RequireAuth).Get("/api/v1/groups/{group_id}", handlers.Groups.Get)
	r.With(handlers.Auth.RequireAuth).Post("/api/v1/groups/{group_id}/members", handlers.Groups.AddMember)
	r.Get("/api/v1/auth/google/login", handlers.AuthHTTP.GoogleLogin)
	r.Get("/api/v1/auth/google/callback", handlers.AuthHTTP.GoogleCallback)
	r.Post("/api/v1/auth/logout", handlers.AuthHTTP.Logout)
	r.With(handlers.Auth.RequireAuth).Post("/api/v1/me/profile", handlers.Profiles.CreateMine)
	r.With(handlers.Auth.RequireAuth).Patch("/api/v1/me/profile", handlers.Profiles.UpdateMine)
	r.With(handlers.Auth.RequireAuth).Put("/api/v1/me/avatar", handlers.Profiles.PutMyAvatar)
	r.With(handlers.Auth.RequireAuth).Delete("/api/v1/me/avatar", handlers.Profiles.DeleteMyAvatar)
	r.Get("/api/v1/avatars/{avatar_id}", handlers.Profiles.GetAvatar)
	r.With(handlers.Auth.RequireAuth).Get("/api/v1/me/categories", handlers.Categories.ListMine)
	r.With(handlers.Auth.RequireAuth).Post("/api/v1/me/libraries", handlers.Libraries.Create)
	r.With(handlers.Auth.RequireAuth).Get("/api/v1/me/problems", handlers.Problems.ListMine)
	r.Get("/api/v1/users/{handle}", handlers.Profiles.GetByHandle)
	r.Get("/api/v1/users/{handle}/categories", handlers.Categories.ListByHandle)
	r.Get("/api/v1/users/{handle}/libraries", handlers.Profiles.ListLibraries)
	r.Get("/api/v1/users/{handle}/problems", handlers.Profiles.ListProblems)
	r.Get("/api/v1/users/{handle}/activity", handlers.Profiles.Activity)
	r.Get("/api/v1/categories/{category_id}", handlers.Categories.Get)
	r.With(handlers.Auth.RequireAuth).Patch("/api/v1/categories/{category_id}", handlers.Categories.Update)
	r.Get("/api/v1/categories/{category_id}/libraries", handlers.Libraries.List)
	r.Get("/api/v1/libraries", handlers.Libraries.ListAllPublic)
	r.Get("/api/v1/libraries/{library_id}", handlers.Libraries.Get)
	r.With(handlers.Auth.RequireAuth).Patch("/api/v1/libraries/{library_id}", handlers.Libraries.Update)
	r.With(handlers.Auth.RequireAuth).Post("/api/v1/libraries/{library_id}/versions", handlers.LibraryVersions.Create)
	r.Get("/api/v1/libraries/{library_id}/versions", handlers.LibraryVersions.List)
	r.Get("/api/v1/libraries/{library_id}/versions/{version_number}", handlers.LibraryVersions.Get)
	// Only the library owner may set or clear a version's self-declared
	// submission URL; reads come with the version above.
	r.With(handlers.Auth.RequireAuth).Put("/api/v1/libraries/{library_id}/versions/{version_number}/submission-url", handlers.LibraryVersions.SetSubmissionURL)
	r.With(handlers.Auth.RequireAuth).Delete("/api/v1/libraries/{library_id}/versions/{version_number}/submission-url", handlers.LibraryVersions.ClearSubmissionURL)

	if handlers.MCP != nil {
		r.With(handlers.Auth.RequireToken).Handle("/mcp", handlers.MCP)
		// Clients look for the resource metadata both at the root and with
		// the resource path appended (RFC 9728 section 3.1).
		r.Get("/.well-known/oauth-protected-resource", handlers.OAuth.ProtectedResourceMetadata)
		r.Get("/.well-known/oauth-protected-resource/mcp", handlers.OAuth.ProtectedResourceMetadata)
		r.Get("/.well-known/oauth-authorization-server", handlers.OAuth.AuthorizationServerMetadata)
		r.Post("/oauth/register", handlers.OAuth.Register)
		r.Get("/oauth/authorize", handlers.OAuth.Authorize)
		r.Post("/oauth/authorize", handlers.OAuth.Decide)
		r.Post("/oauth/token", handlers.OAuth.Token)
	}

	return r
}
