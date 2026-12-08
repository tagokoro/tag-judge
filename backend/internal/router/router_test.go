package router

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/tagokoro/tag-judge/backend/internal/apperror"
	"github.com/tagokoro/tag-judge/backend/internal/auth"
	"github.com/tagokoro/tag-judge/backend/internal/domain"
	"github.com/tagokoro/tag-judge/backend/internal/handler"
	"github.com/tagokoro/tag-judge/backend/internal/mcpserver"
	appmiddleware "github.com/tagokoro/tag-judge/backend/internal/middleware"
	"github.com/tagokoro/tag-judge/backend/internal/repository"
	"github.com/tagokoro/tag-judge/backend/internal/usecase"
)

func TestProblemsRoute(t *testing.T) {
	router := newTestRouter()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/problems", nil)
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusOK)
	}
}

func TestProblemsRouteEmptyLimit(t *testing.T) {
	router := newTestRouter()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/problems?limit=", nil)
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusOK)
	}
}

func TestProblemsRouteZeroLimit(t *testing.T) {
	router := newTestRouter()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/problems?limit=0", nil)
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusBadRequest)
	}

	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Error.Code != "INVALID_LIMIT" {
		t.Fatalf("error code = %q, want INVALID_LIMIT", body.Error.Code)
	}
}

func TestCreateProblemRoute(t *testing.T) {
	router := newTestRouter()
	req := newCreateProblemRequest(domain.UserRoleAuthor, validProblemJSON())
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d: %s", res.Code, http.StatusCreated, res.Body.String())
	}
	var body struct {
		Data struct {
			ID            int64  `json:"id"`
			TimeLimitMS   int    `json:"time_limit_ms"`
			MemoryLimitKB int    `json:"memory_limit_kb"`
			CreatedBy     string `json:"created_by"`
		} `json:"data"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Data.ID != 42 || body.Data.TimeLimitMS != 1000 || body.Data.MemoryLimitKB != 262144 {
		t.Fatalf("unexpected response: %+v", body.Data)
	}
	if body.Data.CreatedBy != "seed-author" {
		t.Fatalf("created_by = %q, want the creator's handle", body.Data.CreatedBy)
	}
}

func TestCreateProblemUnauthorized(t *testing.T) {
	router := newTestRouter()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/problems", bytes.NewBufferString(validProblemJSON()))
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusUnauthorized)
	}
}

func TestCreateProblemForbidden(t *testing.T) {
	router := newTestRouter()
	req := newCreateProblemRequest(domain.UserRoleUser, validProblemJSON())
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusForbidden)
	}
}

func TestCreateProblemInvalid(t *testing.T) {
	router := newTestRouter()
	req := newCreateProblemRequest(domain.UserRoleAuthor, `{
		"title":"",
		"statement":"Compute $A+B$.",
		"time_limit_ms":1000,
		"memory_limit_kb":262144,
		"visibility":"private"
	}`)
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusBadRequest)
	}
	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Error.Code != "INVALID_TITLE" {
		t.Fatalf("error code = %q, want INVALID_TITLE", body.Error.Code)
	}
}

func TestCreateProblemInvalidCase(t *testing.T) {
	router := newTestRouter()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/problems/42/test-cases", bytes.NewBufferString(`{"input":"","expected_output":""}`))
	setAuth(req, "author")
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusBadRequest)
	}
}

func newCreateProblemRequest(role domain.UserRole, body string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/problems", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-User-ID", "00000000-0000-4000-8000-000000000001")
	req.Header.Set("X-User-Role", string(role))
	return req
}

func validProblemJSON() string {
	return `{
		"title":"A + B",
		"statement":"Compute $A+B$.",
		"time_limit_ms":1000,
		"memory_limit_kb":262144,
		"visibility":"private"
	}`
}

func TestTestCaseRoutes(t *testing.T) {
	router := newTestRouter()

	create := httptest.NewRequest(http.MethodPost, "/api/v1/problems/42/test-cases", bytes.NewBufferString(`{"input":"1 2\n","expected_output":"3\n","is_sample":true}`))
	setAuth(create, "author")
	createRes := httptest.NewRecorder()
	router.ServeHTTP(createRes, create)
	if createRes.Code != http.StatusCreated {
		t.Fatalf("create status = %d: %s", createRes.Code, createRes.Body.String())
	}

	update := httptest.NewRequest(http.MethodPatch, "/api/v1/problems/42/test-cases/7", bytes.NewBufferString(`{"is_sample":false}`))
	setAuth(update, "author")
	updateRes := httptest.NewRecorder()
	router.ServeHTTP(updateRes, update)
	if updateRes.Code != http.StatusOK {
		t.Fatalf("update status = %d: %s", updateRes.Code, updateRes.Body.String())
	}

	deleteRequest := httptest.NewRequest(http.MethodDelete, "/api/v1/problems/42/test-cases/7", nil)
	setAuth(deleteRequest, "author")
	deleteRes := httptest.NewRecorder()
	router.ServeHTTP(deleteRes, deleteRequest)
	if deleteRes.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d: %s", deleteRes.Code, deleteRes.Body.String())
	}
}

func TestProblemManageRoutes(t *testing.T) {
	router := newTestRouter()

	update := httptest.NewRequest(http.MethodPatch, "/api/v1/problems/42", bytes.NewBufferString(`{"title":"Updated"}`))
	setAuth(update, "author")
	updateRes := httptest.NewRecorder()
	router.ServeHTTP(updateRes, update)
	if updateRes.Code != http.StatusOK {
		t.Fatalf("update status = %d: %s", updateRes.Code, updateRes.Body.String())
	}

	deleteRequest := httptest.NewRequest(http.MethodDelete, "/api/v1/problems/42", nil)
	setAuth(deleteRequest, "author")
	deleteRes := httptest.NewRecorder()
	router.ServeHTTP(deleteRes, deleteRequest)
	if deleteRes.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d: %s", deleteRes.Code, deleteRes.Body.String())
	}
}

func TestMeRoute(t *testing.T) {
	router := newTestRouter()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	req.Header.Set("X-User-ID", "00000000-0000-4000-8000-000000000001")
	req.Header.Set("X-User-Role", "author")
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusOK)
	}

	var body struct {
		Data struct {
			UserID string  `json:"user_id"`
			Role   string  `json:"role"`
			Handle *string `json:"handle"`
		} `json:"data"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Data.UserID != "00000000-0000-4000-8000-000000000001" {
		t.Fatalf("user_id = %q", body.Data.UserID)
	}
	if body.Data.Role != "author" {
		t.Fatalf("role = %q, want author", body.Data.Role)
	}
	if body.Data.Handle == nil || *body.Data.Handle != "seed-author" {
		t.Fatalf("handle = %v", body.Data.Handle)
	}
}

func TestMeRouteWithoutHandle(t *testing.T) {
	options := newTestRouterOptions(newRouterGroupRepository(), &fakeSubmissionRepository{})
	options.profiles.profile = nil
	router := newTestRouterWithHandlers(options)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	setAuth(req, "author")
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"handle":null`) {
		t.Fatalf("GET /me = %d %s", res.Code, res.Body.String())
	}
}

func TestMeRouteSessionCookie(t *testing.T) {
	router := newTestRouter()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	req.AddCookie(&http.Cookie{Name: "tag_judge_session", Value: "valid-session"})
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusOK)
	}
}

func TestMeRouteUnauthorized(t *testing.T) {
	router := newTestRouter()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusUnauthorized)
	}

	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Error.Code != "UNAUTHORIZED" {
		t.Fatalf("error code = %q, want UNAUTHORIZED", body.Error.Code)
	}
}

func TestMeRouteInvalidAuthHeader(t *testing.T) {
	router := newTestRouter()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	req.Header.Set("X-User-ID", "00000000-0000-4000-8000-000000000001")
	req.Header.Set("X-User-Role", "invalid")
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusUnauthorized)
	}
}

func TestCreateSubmissionRoute(t *testing.T) {
	router := newTestRouter()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/problems/1/submissions", strings.NewReader(`{"language":"python","source_code":"print(1)"}`))
	setAuth(req, "user")
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body=%s", res.Code, http.StatusCreated, res.Body.String())
	}
	var body struct {
		Data struct {
			SourceCodeKey string `json:"source_code_key"`
			Status        string `json:"status"`
			Score         int    `json:"score"`
		} `json:"data"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Data.SourceCodeKey == "" || body.Data.Status != "pending" || body.Data.Score != 0 {
		t.Fatalf("submission = %+v", body.Data)
	}
}

func TestCreateSubmissionUnauthorized(t *testing.T) {
	router := newTestRouter()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/problems/1/submissions", nil)
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusUnauthorized)
	}
}

func TestCreateSubmissionLanguage(t *testing.T) {
	router := newTestRouter()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/problems/1/submissions", strings.NewReader(`{"language":"go","source_code":"package main"}`))
	setAuth(req, "user")
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusBadRequest)
	}
	assertErrorCode(t, res, "INVALID_LANGUAGE")
}

func TestGetSubmissionID(t *testing.T) {
	router := newTestRouter()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/submissions/not-an-id", nil)
	setAuth(req, "user")
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusBadRequest)
	}
	assertErrorCode(t, res, "INVALID_SUBMISSION_ID")
}

func TestListSubmissionsUnauthorized(t *testing.T) {
	router := newTestRouter()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/submissions", nil)
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusUnauthorized)
	}
}

func TestListSubmissionsLimit(t *testing.T) {
	router := newTestRouter()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/submissions?limit=0", nil)
	setAuth(req, "user")
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusBadRequest)
	}
	assertErrorCode(t, res, "INVALID_LIMIT")
}

func TestCodeRunsAuth(t *testing.T) {
	router := newTestRouter()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/code-runs", nil)
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusUnauthorized)
	}
}

func TestCodeRunsCreate(t *testing.T) {
	router := newTestRouter()
	body := bytes.NewBufferString(`{"language":"python","source_code":"print('ok')"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/code-runs", body)
	setAuth(req, "user")
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d: %s", res.Code, http.StatusCreated, res.Body.String())
	}

	var response struct {
		Data struct {
			UserID string `json:"user_id"`
			Stdin  string `json:"stdin"`
			Status string `json:"status"`
		} `json:"data"`
	}
	if err := json.NewDecoder(res.Body).Decode(&response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.Data.UserID != routerUserID || response.Data.Stdin != "" || response.Data.Status != "pending" {
		t.Fatalf("data = %+v", response.Data)
	}
}

func TestCodeRunsLanguage(t *testing.T) {
	router := newTestRouter()
	body := bytes.NewBufferString(`{"language":"go","source_code":"package main"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/code-runs", body)
	setAuth(req, "user")
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusBadRequest)
	}
}

func TestCodeRunsJSON(t *testing.T) {
	router := newTestRouter()
	body := bytes.NewBufferString(`{"language":"python","source_code":"print(1)","extra":true}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/code-runs", body)
	setAuth(req, "user")
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusBadRequest)
	}
}

func TestCodeRunsOfOthersNotFound(t *testing.T) {
	router := newTestRouter()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/code-runs/1", nil)
	setAuth(req, "user")
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusNotFound)
	}
	assertErrorCode(t, res, "CODE_RUN_NOT_FOUND")
}

// The problem page reads a problem with its samples, signed in or not; a
// private problem is shown to its creator and is a 404 to everyone else.
func TestGetProblemRoute(t *testing.T) {
	for _, tc := range []struct {
		name       string
		userID     string
		wantStatus int
	}{
		{"creator", routerUserID, http.StatusOK},
		{"other user", "00000000-0000-4000-8000-000000000009", http.StatusNotFound},
		{"anonymous", "", http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			router := newTestRouter()
			req := httptest.NewRequest(http.MethodGet, "/api/v1/problems/42", nil)
			if tc.userID != "" {
				setAuthAsUser(req, tc.userID, "user")
			}
			res := httptest.NewRecorder()
			router.ServeHTTP(res, req)
			if res.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body = %s", res.Code, tc.wantStatus, res.Body)
			}
			if tc.wantStatus == http.StatusNotFound {
				assertErrorCode(t, res, "PROBLEM_NOT_FOUND")
				return
			}
			if !strings.Contains(res.Body.String(), `"samples":[{"input":"1 2\n","output":"3\n"}]`) {
				t.Fatalf("problem body = %s, want its samples", res.Body)
			}
		})
	}
}

// Lists and writes return the plain problem without samples.
func TestProblemListHasNoSamples(t *testing.T) {
	router := newTestRouter()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/me/problems", nil)
	setAuth(req, "author")
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)
	if res.Code != http.StatusOK || strings.Contains(res.Body.String(), "samples") {
		t.Fatalf("status = %d, body = %s", res.Code, res.Body)
	}
}

// An oversized body is refused before it is decoded, with the same 400 as
// malformed JSON; a body at the decoded limits is left to the usecase.
func TestExecutionBodiesAreBounded(t *testing.T) {
	huge := `{"language":"python","source_code":"` + strings.Repeat("a", 2*1024*1024) + `"}`
	for _, path := range []string{"/api/v1/problems/42/submissions", "/api/v1/code-runs"} {
		router := newTestRouter()
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(huge))
		setAuth(req, "author")
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != http.StatusBadRequest {
			t.Fatalf("%s status = %d, want 400", path, res.Code)
		}
		assertErrorCode(t, res, "INVALID_REQUEST_BODY")
	}

	escaped := `{"language":"python","source_code":"` + strings.Repeat(`\u0061`, domain.MaxExecutionSourceBytes+1) + `"}`
	router := newTestRouter()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/code-runs", strings.NewReader(escaped))
	setAuth(req, "user")
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)
	if res.Code != http.StatusBadRequest {
		t.Fatalf("escaped status = %d, want 400", res.Code)
	}
	assertErrorCode(t, res, "SOURCE_CODE_TOO_LARGE")
}

func TestCodeRunsLimit(t *testing.T) {
	router := newTestRouter()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/code-runs?limit=0", nil)
	setAuth(req, "user")
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusBadRequest)
	}
}

func TestCodeRunsAdmin(t *testing.T) {
	router := newTestRouter()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/code-runs/1", nil)
	setAuth(req, "admin")
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusOK)
	}
}

func TestGroupsRequireAuth(t *testing.T) {
	routes := []struct {
		method string
		path   string
		body   string
	}{
		{method: http.MethodPost, path: "/api/v1/groups", body: `{"name":"Team"}`},
		{method: http.MethodGet, path: "/api/v1/groups"},
		{method: http.MethodGet, path: "/api/v1/groups/1"},
		{method: http.MethodPost, path: "/api/v1/groups/1/members", body: `{"user_id":"00000000-0000-4000-8000-000000000002","role":"member"}`},
	}

	for _, route := range routes {
		req := httptest.NewRequest(route.method, route.path, bytes.NewBufferString(route.body))
		res := httptest.NewRecorder()
		newTestRouter().ServeHTTP(res, req)
		if res.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s status = %d, want %d", route.method, route.path, res.Code, http.StatusUnauthorized)
		}
	}
}

func TestCreateGroupRoute(t *testing.T) {
	repo := newRouterGroupRepository()
	router := newTestRouterWithGroups(repo)
	req := groupRequest(http.MethodPost, "/api/v1/groups", `{"name":"Team","description":"Practice"}`, "author")
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body=%s", res.Code, http.StatusCreated, res.Body.String())
	}
	if repo.createParams.Name != "Team" || repo.createParams.CreatedBy == "" {
		t.Fatalf("params = %+v", repo.createParams)
	}
}

func TestCreateGroupForbidden(t *testing.T) {
	router := newTestRouter()
	req := groupRequest(http.MethodPost, "/api/v1/groups", `{"name":"Team"}`, "user")
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusForbidden)
	}
}

func TestCreateGroupValidation(t *testing.T) {
	router := newTestRouter()
	for _, body := range []string{`{"name":""}`, `{"name":"Team","unknown":true}`, `{`, `{"name":"Team"} {}`} {
		req := groupRequest(http.MethodPost, "/api/v1/groups", body, "author")
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != http.StatusBadRequest {
			t.Fatalf("body = %q, status = %d, want %d", body, res.Code, http.StatusBadRequest)
		}
	}
}

func TestGetGroupRoute(t *testing.T) {
	router := newTestRouter()
	req := groupRequest(http.MethodGet, "/api/v1/groups/1", "", "user")
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", res.Code, http.StatusOK, res.Body.String())
	}
}

func TestGetGroupForbidden(t *testing.T) {
	repo := newRouterGroupRepository()
	repo.member = nil
	router := newTestRouterWithGroups(repo)
	req := groupRequest(http.MethodGet, "/api/v1/groups/1", "", "user")
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusForbidden)
	}
}

func TestGroupIDValidation(t *testing.T) {
	router := newTestRouter()
	for _, path := range []string{"/api/v1/groups/not-a-number", "/api/v1/groups/0"} {
		req := groupRequest(http.MethodGet, path, "", "admin")
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != http.StatusBadRequest {
			t.Fatalf("path = %q, status = %d, want %d", path, res.Code, http.StatusBadRequest)
		}
	}
}

func TestListGroupsRoute(t *testing.T) {
	router := newTestRouter()
	req := groupRequest(http.MethodGet, "/api/v1/groups", "", "user")
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", res.Code, http.StatusOK, res.Body.String())
	}
}

func TestAddMemberRoute(t *testing.T) {
	repo := newRouterGroupRepository()
	router := newTestRouterWithGroups(repo)
	req := groupRequest(http.MethodPost, "/api/v1/groups/1/members", `{"user_id":"00000000-0000-4000-8000-000000000002","role":"member"}`, "author")
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body=%s", res.Code, http.StatusCreated, res.Body.String())
	}
	if repo.addParams.UserID != "00000000-0000-4000-8000-000000000002" {
		t.Fatalf("params = %+v", repo.addParams)
	}
}

func TestAddMemberForbidden(t *testing.T) {
	repo := newRouterGroupRepository()
	repo.member.Role = domain.GroupRoleMember
	router := newTestRouterWithGroups(repo)
	req := groupRequest(http.MethodPost, "/api/v1/groups/1/members", `{"user_id":"00000000-0000-4000-8000-000000000002","role":"member"}`, "author")
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusForbidden)
	}
}

func TestAddMemberValidation(t *testing.T) {
	router := newTestRouter()
	req := groupRequest(http.MethodPost, "/api/v1/groups/1/members", `{"user_id":"invalid","role":"manager"}`, "admin")
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusBadRequest)
	}
}

const routerUserID = "00000000-0000-4000-8000-000000000001"
const adminUserID = "00000000-0000-4000-8000-000000000002"

func setAuth(req *http.Request, role string) {
	setAuthAsUser(req, routerUserID, role)
}

func setAuthAsUser(req *http.Request, userID string, role string) {
	req.Header.Set("X-User-ID", userID)
	req.Header.Set("X-User-Role", role)
}

func assertErrorCode(t *testing.T, res *httptest.ResponseRecorder, want string) {
	t.Helper()
	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Error.Code != want {
		t.Fatalf("error code = %q, want %q", body.Error.Code, want)
	}
}

func newTestRouter() http.Handler {
	return newTestRouterWithGroups(newRouterGroupRepository())
}

func newTestRouterWithGroups(groups repository.GroupRepository) http.Handler {
	return newTestRouterWithRepositories(groups, &fakeSubmissionRepository{})
}

func newTestRouterWithRepositories(groups repository.GroupRepository, submissions repository.SubmissionRepository) http.Handler {
	return newTestRouterWithHandlers(newTestRouterOptions(groups, submissions))
}

type testRouterOptions struct {
	groups      repository.GroupRepository
	submissions repository.SubmissionRepository
	oauth       *fakeOAuthRepository
	// mcpSubmitWait bounds submit_code's wait; zero returns at once.
	mcpSubmitWait time.Duration
	categories    repository.CategoryRepository
	profiles      *routerUserProfileRepository
	avatars       *fakeAvatarStorage
	activity      *fakeActivityRepository
	libraries     *fakeLibraryRouterRepository
	versions      *fakeLibraryVersionRouterRepository
}

func newTestRouterOptions(groups repository.GroupRepository, submissions repository.SubmissionRepository) *testRouterOptions {
	libraries := newFakeLibraryRouterRepository(domain.LibraryVisibilityPublic)
	return &testRouterOptions{
		groups:      groups,
		submissions: submissions,
		oauth:       newFakeOAuthRepository(),
		categories:  newRouterCategoryRepository(),
		profiles:    newRouterUserProfileRepository(),
		avatars:     newFakeAvatarStorage(),
		activity:    &fakeActivityRepository{},
		libraries:   libraries,
		versions:    newFakeLibraryVersionRouterRepository(),
	}
}

func newTestRouterWithHandlers(options *testRouterOptions) http.Handler {
	authRepo := &fakeAuthRepository{}
	authUsecase := usecase.NewAuthUsecase(authRepo, nil, 0)
	problemRepo := &fakeProblemRepository{}
	testCaseRepo := &fakeRouterTestCaseRepository{}
	admission := &fakeRouterAdmissionControl{}
	submissionUsecase := usecase.NewSubmissionUsecase(
		options.submissions,
		problemRepo,
		&fakeSourceCodeStorage{},
		admission,
		255,
	)
	return New(Handlers{
		Problems:  handler.NewProblemHandler(usecase.NewProblemUsecase(problemRepo, testCaseRepo)),
		TestCases: handler.NewTestCaseHandler(usecase.NewTestCaseUsecase(problemRepo, testCaseRepo, &fakeSourceCodeStorage{})),
		CodeRuns: handler.NewCodeRunHandler(usecase.NewCodeRunUsecase(
			&fakeCodeRunRepository{},
			&fakeSourceCodeStorage{},
			admission,
			2500,
			255,
		)),
		Groups:      handler.NewGroupHandler(usecase.NewGroupUsecase(options.groups)),
		Submissions: handler.NewSubmissionHandler(submissionUsecase),
		Me:          handler.NewMeHandler(usecase.NewUserProfileUsecase(options.profiles, options.avatars)),
		AuthHTTP:    handler.NewAuthHandler(authUsecase, false, "/"),
		Auth:        appmiddleware.NewAuthMiddleware(authRepo, options.oauth, true).WithResourceMetadata(handler.ResourceMetadataURL(routerBaseURL)),
		Profiles: handler.NewUserProfileHandler(
			usecase.NewUserProfileUsecase(options.profiles, options.avatars),
			usecase.NewUserContentUsecase(options.profiles, options.categories, options.libraries, problemRepo, options.activity),
		),
		Categories: handler.NewCategoryHandler(usecase.NewCategoryUsecase(options.categories, options.profiles)),
		Libraries:  handler.NewLibraryHandler(usecase.NewLibraryUsecase(options.categories, options.libraries)),
		LibraryVersions: handler.NewLibraryVersionHandler(usecase.NewLibraryVersionUsecase(
			usecase.NewLibraryUsecase(options.categories, options.libraries), options.versions,
		)),
		OAuth: handler.NewOAuthHandler(usecase.NewOAuthUsecase(options.oauth, routerBaseURL+"/mcp"), routerBaseURL, false),
		MCP: mcpserver.NewHandler(mcpserver.Deps{
			Problems:     usecase.NewProblemUsecase(problemRepo, testCaseRepo),
			TestCases:    usecase.NewTestCaseUsecase(problemRepo, testCaseRepo, &fakeSourceCodeStorage{}),
			Submissions:  submissionUsecase,
			SubmitWait:   options.mcpSubmitWait,
			PollInterval: time.Millisecond,
		}),
	})
}

func groupRequest(method, path, body, role string) *http.Request {
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-User-ID", "00000000-0000-4000-8000-000000000001")
	req.Header.Set("X-User-Role", role)
	return req
}

type fakeProblemRepository struct{}

func (r *fakeProblemRepository) ListPublic(_ context.Context, _ repository.ListProblemsParams) ([]domain.Problem, error) {
	return []domain.Problem{}, nil
}

func (r *fakeProblemRepository) ListByCreator(_ context.Context, params repository.ListProblemsByCreatorParams) ([]domain.Problem, error) {
	return []domain.Problem{{ID: 7, Title: "Mine", Visibility: domain.ProblemVisibilityPrivate, CreatedBy: params.CreatedBy, CreatedByHandle: "seed-author"}}, nil
}

// FindByID serves routerUserID's private problem.
// ListCreatedBy serves routerUserID's private problem to its creator only.
func (r *fakeProblemRepository) ListCreatedBy(_ context.Context, params repository.ListProblemsCreatedByParams) ([]domain.Problem, error) {
	if !params.IncludeHidden {
		return []domain.Problem{}, nil
	}
	return []domain.Problem{{ID: 7, Title: "Mine", Visibility: domain.ProblemVisibilityPrivate, CreatedBy: params.CreatedBy, CreatedByHandle: "seed-author"}}, nil
}

func (r *fakeProblemRepository) CountCreatedBy(_ context.Context, _ string, includeHidden bool) (int, error) {
	if includeHidden {
		return 1, nil
	}
	return 0, nil
}

func (r *fakeProblemRepository) FindByID(_ context.Context, id int64) (*domain.Problem, error) {
	return &domain.Problem{
		ID: id, Title: "A + B", Statement: "Compute.", TimeLimitMS: 1000, MemoryLimitKB: 262144,
		Visibility: domain.ProblemVisibilityPrivate, CurrentTestCasesKey: "problems/1/testcases/current.json", CreatedBy: routerUserID,
	}, nil
}

type fakeCodeRunRepository struct{}

func (r *fakeCodeRunRepository) Create(_ context.Context, params repository.CreateCodeRunParams) (*domain.CodeRun, error) {
	return &domain.CodeRun{
		ID:         1,
		UserID:     params.UserID,
		Language:   params.Language,
		SourceCode: params.SourceCode,
		Stdin:      params.Stdin,
		Status:     domain.CodeRunStatusPending,
	}, nil
}

func (r *fakeCodeRunRepository) FindByID(_ context.Context, id int64) (*domain.CodeRun, error) {
	return &domain.CodeRun{ID: id, UserID: "00000000-0000-4000-8000-000000000002"}, nil
}

func (r *fakeCodeRunRepository) ListByUserID(_ context.Context, _ repository.ListCodeRunsParams) ([]domain.CodeRun, error) {
	return []domain.CodeRun{}, nil
}

type fakeSubmissionRepository struct {
	submission       *domain.Submission
	findErr          error
	caseResults      []domain.SubmissionCaseResult
	caseResultsCalls int
	caseResultsErr   error
	list             []domain.Submission
}

func (r *fakeSubmissionRepository) Create(_ context.Context, params repository.CreateSubmissionParams) (*domain.Submission, error) {
	return &domain.Submission{
		ID:            1,
		UserID:        params.UserID,
		ProblemID:     params.ProblemID,
		Language:      params.Language,
		SourceCodeKey: params.SourceCodeKey,
		TestCasesKey:  params.TestCasesKey,
		Status:        params.Status,
		Score:         params.Score,
	}, nil
}

func (r *fakeSubmissionRepository) CreateWithOutbox(_ context.Context, params repository.CreateSubmissionWithOutboxParams) (*domain.Submission, error) {
	return r.Create(context.Background(), params.CreateSubmissionParams)
}

func (r *fakeSubmissionRepository) FindByID(_ context.Context, id int64) (*domain.Submission, error) {
	if r.findErr != nil {
		return nil, r.findErr
	}
	if r.submission != nil {
		return r.submission, nil
	}
	return &domain.Submission{ID: id, UserID: "00000000-0000-4000-8000-000000000001"}, nil
}

func (r *fakeSubmissionRepository) ListCaseResults(_ context.Context, _ int64) ([]domain.SubmissionCaseResult, error) {
	r.caseResultsCalls++
	return r.caseResults, r.caseResultsErr
}

func (r *fakeSubmissionRepository) ListRecentPublic(_ context.Context, _ repository.ListRecentSubmissionsParams) ([]domain.PublicSubmission, error) {
	return []domain.PublicSubmission{{ID: 9, ProblemID: 1, ProblemTitle: "A + B", Language: "python", Status: "ac", SubmitterHandle: "seed-author"}}, nil
}

func (r *fakeSubmissionRepository) ListByUserID(_ context.Context, _ repository.ListSubmissionsParams) ([]domain.Submission, error) {
	return r.list, nil
}

type fakeSourceCodeStorage struct{}

func (s *fakeSourceCodeStorage) PutTestCases(_ context.Context, _ repository.PutTestCasesParams) (string, error) {
	return "problems/1/testcases/content-hash.json", nil
}

func (s *fakeSourceCodeStorage) PutSourceCode(_ context.Context, _ repository.PutSourceCodeParams) error {
	return nil
}

func (s *fakeSourceCodeStorage) GetSourceCode(_ context.Context, _ string) (string, error) {
	return "print(1)", nil
}

type fakeExecutionDispatcher struct{}

func (d *fakeExecutionDispatcher) Dispatch(_ context.Context, _ repository.ExecutionJob) error {
	return nil
}

type fakeRouterAdmissionControl struct{}

func (a *fakeRouterAdmissionControl) CreateSubmission(_ context.Context, params repository.CreateSubmissionWithOutboxParams, _ *repository.IdempotencyKeyInfo) (*domain.Submission, error) {
	return &domain.Submission{
		ID:            1,
		UserID:        params.UserID,
		ProblemID:     params.ProblemID,
		Language:      params.Language,
		SourceCodeKey: params.SourceCodeKey,
		TestCasesKey:  params.TestCasesKey,
		Status:        params.Status,
		Score:         params.Score,
	}, nil
}

func (a *fakeRouterAdmissionControl) CreateCodeRun(_ context.Context, params repository.CreateCodeRunParams, _ *repository.IdempotencyKeyInfo, _ int, codeRunID int64) (*domain.CodeRun, error) {
	return &domain.CodeRun{
		ID:         codeRunID,
		UserID:     params.UserID,
		Language:   params.Language,
		SourceCode: params.SourceCode,
		Stdin:      params.Stdin,
		Status:     domain.CodeRunStatusPending,
	}, nil
}

func (a *fakeRouterAdmissionControl) ReserveCodeRunID(_ context.Context) (int64, error) {
	return 1, nil
}

type routerGroupRepository struct {
	member       *domain.GroupMember
	createParams repository.CreateGroupParams
	addParams    repository.AddGroupMemberParams
}

func newRouterGroupRepository() *routerGroupRepository {
	return &routerGroupRepository{member: &domain.GroupMember{
		GroupID: 1,
		UserID:  "00000000-0000-4000-8000-000000000001",
		Role:    domain.GroupRoleOwner,
	}}
}

func (r *routerGroupRepository) CreateWithOwner(_ context.Context, params repository.CreateGroupParams) (*domain.Group, error) {
	r.createParams = params
	return &domain.Group{ID: 1, Name: params.Name, Description: params.Description, CreatedBy: params.CreatedBy}, nil
}

func (r *routerGroupRepository) FindByID(_ context.Context, id int64) (*domain.Group, error) {
	return &domain.Group{ID: id, Name: "Team"}, nil
}

func (r *routerGroupRepository) ListByUserID(_ context.Context, _ string) ([]domain.Group, error) {
	return []domain.Group{{ID: 1, Name: "Team"}}, nil
}

func (r *routerGroupRepository) FindMember(_ context.Context, _ int64, _ string) (*domain.GroupMember, error) {
	return r.member, nil
}

func (r *routerGroupRepository) AddMember(_ context.Context, params repository.AddGroupMemberParams) (*domain.GroupMember, error) {
	r.addParams = params
	return &domain.GroupMember{GroupID: params.GroupID, UserID: params.UserID, Role: params.Role}, nil
}

type fakeAuthRepository struct{}

func (r *fakeAuthRepository) UpsertGoogleUser(_ context.Context, _ repository.GoogleUser) (repository.GoogleLogin, error) {
	return repository.GoogleLogin{}, nil
}

func (r *fakeAuthRepository) CreateSession(_ context.Context, _ repository.CreateSessionParams) error {
	return nil
}

func (r *fakeAuthRepository) FindActorBySessionTokenHash(_ context.Context, _ string) (auth.Actor, error) {
	return auth.Actor{
		UserID: "00000000-0000-4000-8000-000000000001",
		Role:   domain.UserRoleAuthor,
	}, nil
}

func (r *fakeAuthRepository) RevokeSessionByTokenHash(_ context.Context, _ string) error {
	return nil
}

func (r *fakeProblemRepository) Create(_ context.Context, params repository.CreateProblemParams) (*domain.Problem, error) {
	return &domain.Problem{
		ID:              42,
		Title:           params.Title,
		Statement:       params.Statement,
		TimeLimitMS:     params.TimeLimitMS,
		MemoryLimitKB:   params.MemoryLimitKB,
		Visibility:      params.Visibility,
		CreatedBy:       params.CreatedBy,
		CreatedByHandle: "seed-author",
	}, nil
}

func (r *fakeProblemRepository) Update(_ context.Context, params repository.UpdateProblemParams) (*domain.Problem, error) {
	return &domain.Problem{
		ID: params.ID, Title: params.Title, Statement: params.Statement, TimeLimitMS: params.TimeLimitMS,
		MemoryLimitKB: params.MemoryLimitKB, Visibility: params.Visibility, CreatedBy: routerUserID,
	}, nil
}

func (r *fakeProblemRepository) Delete(_ context.Context, _ int64) error {
	return nil
}

func (r *fakeProblemRepository) SetCurrentTestCasesKey(_ context.Context, _ int64, _ string) error {
	return nil
}

type fakeRouterTestCaseRepository struct{}

func (r *fakeRouterTestCaseRepository) CountByProblemID(_ context.Context, _ int64) (int, error) {
	return 2, nil
}

func (r *fakeRouterTestCaseRepository) ListSamplesByProblemID(_ context.Context, _ int64) ([]domain.ProblemSample, error) {
	return []domain.ProblemSample{{Input: "1 2\n", Output: "3\n"}}, nil
}

func (r *fakeRouterTestCaseRepository) ListByProblemID(_ context.Context, problemID int64) ([]domain.TestCase, error) {
	return []domain.TestCase{{ID: 7, ProblemID: problemID, Score: 1}}, nil
}

func (r *fakeRouterTestCaseRepository) FindByID(_ context.Context, problemID, id int64) (*domain.TestCase, error) {
	return &domain.TestCase{ID: id, ProblemID: problemID, Input: "1 2\n", ExpectedOutput: "3\n", IsSample: true, Score: 1}, nil
}

func (r *fakeRouterTestCaseRepository) Create(_ context.Context, params repository.CreateTestCaseParams) (*domain.TestCase, error) {
	return &domain.TestCase{ID: 7, ProblemID: params.ProblemID, Input: params.Input, ExpectedOutput: params.ExpectedOutput, IsSample: params.IsSample, Score: params.Score}, nil
}

func (r *fakeRouterTestCaseRepository) Update(_ context.Context, params repository.UpdateTestCaseParams) (*domain.TestCase, error) {
	return &domain.TestCase{ID: params.ID, ProblemID: params.ProblemID, Input: params.Input, ExpectedOutput: params.ExpectedOutput, IsSample: params.IsSample, Score: 1}, nil
}

func (r *fakeRouterTestCaseRepository) Delete(_ context.Context, _, _ int64) error {
	return nil
}

const submissionURLPath = "/api/v1/libraries/bbbbbbbbbbbbbbbbbbbb/versions/1/submission-url"

func putSubmissionURL(t *testing.T, router http.Handler, userID, role, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPut, submissionURLPath, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	if userID != "" {
		setAuthAsUser(req, userID, role)
	}
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)
	return res
}

func TestSubmissionURLRoutesOwnerSetsAndClears(t *testing.T) {
	options := newTestRouterOptions(newRouterGroupRepository(), &fakeSubmissionRepository{})
	router := newTestRouterWithHandlers(options)
	const url = "https://judge.example.com/submissions/7"

	if res := putSubmissionURL(t, router, "", "", `{"submission_url":"`+url+`"}`); res.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous PUT status = %d, want 401", res.Code)
	}
	res := putSubmissionURL(t, router, routerUserID, "user", `{"submission_url":"`+url+`"}`)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), url) {
		t.Fatalf("owner PUT = %d: %s", res.Code, res.Body.String())
	}
	for _, banned := range []string{"case_results", "verdict", `"score"`, `"status"`} {
		if strings.Contains(res.Body.String(), banned) {
			t.Fatalf("PUT response must not contain %q: %s", banned, res.Body.String())
		}
	}

	get := httptest.NewRecorder()
	router.ServeHTTP(get, httptest.NewRequest(http.MethodGet, "/api/v1/libraries/bbbbbbbbbbbbbbbbbbbb/versions/1", nil))
	if get.Code != http.StatusOK || !strings.Contains(get.Body.String(), url) {
		t.Fatalf("anonymous version read must expose the URL: %d %s", get.Code, get.Body.String())
	}

	del := httptest.NewRequest(http.MethodDelete, submissionURLPath, nil)
	setAuth(del, "user")
	delRes := httptest.NewRecorder()
	router.ServeHTTP(delRes, del)
	if delRes.Code != http.StatusNoContent {
		t.Fatalf("owner DELETE status = %d, want 204: %s", delRes.Code, delRes.Body.String())
	}
	if options.versions.byNumber[1].SubmissionURL != "" {
		t.Fatalf("DELETE left URL %q", options.versions.byNumber[1].SubmissionURL)
	}
}

func TestSubmissionURLRoutesRejectNonOwner(t *testing.T) {
	body := `{"submission_url":"https://judge.example.com/submissions/7"}`

	public := newTestRouterWithHandlers(newTestRouterOptions(newRouterGroupRepository(), &fakeSubmissionRepository{}))
	res := putSubmissionURL(t, public, adminUserID, string(domain.UserRoleAdmin), body)
	if res.Code != http.StatusForbidden {
		t.Fatalf("non-owner PUT on public library status = %d, want 403: %s", res.Code, res.Body.String())
	}
	assertErrorCode(t, res, "LIBRARY_FORBIDDEN")

	options := newTestRouterWithPrivateLibrary()
	private := newTestRouterWithHandlers(options)
	res = putSubmissionURL(t, private, adminUserID, string(domain.UserRoleAdmin), body)
	if res.Code != http.StatusNotFound {
		t.Fatalf("non-owner PUT on private library status = %d, want 404: %s", res.Code, res.Body.String())
	}
	if res := putSubmissionURL(t, private, routerUserID, "user", body); res.Code != http.StatusOK {
		t.Fatalf("owner PUT on private library status = %d, want 200: %s", res.Code, res.Body.String())
	}
}

func TestSubmissionURLRejectsInvalidURL(t *testing.T) {
	router := newTestRouter()
	for _, url := range []string{"ftp://example.com/x", "https://judge.example.com/" + strings.Repeat("a", domain.MaxSubmissionURLLength)} {
		body, err := json.Marshal(struct {
			SubmissionURL string `json:"submission_url"`
		}{SubmissionURL: url})
		if err != nil {
			t.Fatal(err)
		}
		res := putSubmissionURL(t, router, routerUserID, "user", string(body))
		if res.Code != http.StatusBadRequest {
			t.Fatalf("invalid URL status = %d, want 400: %s", res.Code, res.Body.String())
		}
		assertErrorCode(t, res, "INVALID_SUBMISSION_URL")
	}
}

func TestProfileAndCategoryRoutesRequireAuth(t *testing.T) {
	routes := []struct {
		method string
		path   string
		body   string
	}{
		{method: http.MethodPost, path: "/api/v1/me/profile", body: `{"handle":"seed-author"}`},
		{method: http.MethodPatch, path: "/api/v1/me/profile", body: `{"github":"octo"}`},
		{method: http.MethodPut, path: "/api/v1/me/avatar", body: "image"},
		{method: http.MethodDelete, path: "/api/v1/me/avatar"},
		{method: http.MethodGet, path: "/api/v1/me/categories"},
		{method: http.MethodPost, path: "/api/v1/me/libraries", body: `{"name":"UnionFind","category":"グラフ","visibility":"public"}`},
		{method: http.MethodPatch, path: "/api/v1/categories/aaaaaaaaaaaaaaaaaaaa", body: `{"name":"グラフ"}`},
	}
	for _, route := range routes {
		router := newTestRouter()
		req := httptest.NewRequest(route.method, route.path, bytes.NewBufferString(route.body))
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s status = %d, want %d", route.method, route.path, res.Code, http.StatusUnauthorized)
		}
	}
}

func TestCreateMyProfileRoute(t *testing.T) {
	options := newTestRouterOptions(newRouterGroupRepository(), &fakeSubmissionRepository{})
	router := newTestRouterWithHandlers(options)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/me/profile", bytes.NewBufferString(`{"handle":"alice"}`))
	req.Header.Set("Content-Type", "application/json")
	setAuth(req, "user")
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d: %s", res.Code, http.StatusCreated, res.Body.String())
	}
	if res.Body.String() != `{"data":{"handle":"alice","avatar_url":null,"external_links":[]}}`+"\n" {
		t.Fatalf("body = %s", res.Body.String())
	}
	if options.profiles.createParams.UserID != routerUserID {
		t.Fatalf("params = %+v", options.profiles.createParams)
	}
}

func TestGetUserProfileRoute(t *testing.T) {
	router := newTestRouter()
	res := httptest.NewRecorder()
	router.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/api/v1/users/seed-author", nil))
	if res.Code != http.StatusOK || res.Body.String() != `{"data":{"handle":"seed-author","avatar_url":null,"external_links":[],"library_count":0,"problem_count":0}}`+"\n" {
		t.Fatalf("GET /users/seed-author = %d %s", res.Code, res.Body.String())
	}

	res = httptest.NewRecorder()
	router.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/api/v1/users/nobody", nil))
	if res.Code != http.StatusNotFound {
		t.Fatalf("unknown handle status = %d, want 404", res.Code)
	}
	assertErrorCode(t, res, "USER_NOT_FOUND")
}

func TestUserPageRoutesShowTheOwnerEverything(t *testing.T) {
	options := newTestRouterOptions(newRouterGroupRepository(), &fakeSubmissionRepository{})
	private := options.libraries.library
	private.Visibility = domain.LibraryVisibilityPrivate
	options.libraries.listAll = []domain.Library{options.libraries.library, private}
	options.libraries.listPublic = []domain.Library{options.libraries.library}
	router := newTestRouterWithHandlers(options)

	get := func(path string, owner bool) string {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if owner {
			setAuth(req, "author")
		}
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != http.StatusOK {
			t.Fatalf("GET %s = %d %s", path, res.Code, res.Body.String())
		}
		return res.Body.String()
	}

	if body := get("/api/v1/users/seed-author", true); !strings.Contains(body, `"library_count":2,"problem_count":1`) {
		t.Fatalf("owner counts: %s", body)
	}
	if body := get("/api/v1/users/seed-author", false); !strings.Contains(body, `"library_count":1,"problem_count":0`) {
		t.Fatalf("visitor counts: %s", body)
	}
	if body := get("/api/v1/users/seed-author/libraries", true); strings.Count(body, `"name":"UnionFind"`) != 2 {
		t.Fatalf("owner libraries: %s", body)
	}
	if body := get("/api/v1/users/seed-author/libraries?category="+routerCategoryID, false); strings.Count(body, `"name":"UnionFind"`) != 1 {
		t.Fatalf("visitor libraries in category: %s", body)
	}
	if body := get("/api/v1/users/seed-author/problems", true); !strings.Contains(body, `"title":"Mine"`) {
		t.Fatalf("owner problems: %s", body)
	}
	if body := get("/api/v1/users/seed-author/problems", false); body != `{"data":[]}`+"\n" {
		t.Fatalf("visitor problems: %s", body)
	}
}

func TestUserLibrariesRouteIgnoresUnknownCategories(t *testing.T) {
	options := newTestRouterOptions(newRouterGroupRepository(), &fakeSubmissionRepository{})
	options.libraries.listPublic = []domain.Library{options.libraries.library}
	router := newTestRouterWithHandlers(options)
	// A stale filter link must leave an empty list, not an error page.
	for _, category := range []string{"cccccccccccccccccccc", "not-an-id"} {
		res := httptest.NewRecorder()
		router.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/api/v1/users/seed-author/libraries?category="+category, nil))
		if res.Code != http.StatusOK || res.Body.String() != `{"data":[]}`+"\n" {
			t.Fatalf("category %s = %d %s", category, res.Code, res.Body.String())
		}
	}
}

func TestUserPageRoutesErrors(t *testing.T) {
	router := newTestRouter()
	tests := []struct {
		path   string
		status int
		code   string
	}{
		{path: "/api/v1/users/nobody/libraries", status: http.StatusNotFound, code: "USER_NOT_FOUND"},
		{path: "/api/v1/users/nobody/problems", status: http.StatusNotFound, code: "USER_NOT_FOUND"},
		{path: "/api/v1/users/seed-author/libraries?limit=0", status: http.StatusBadRequest, code: "INVALID_LIMIT"},
		{path: "/api/v1/users/seed-author/problems?offset=x", status: http.StatusBadRequest, code: "INVALID_OFFSET"},
	}
	for _, test := range tests {
		res := httptest.NewRecorder()
		router.ServeHTTP(res, httptest.NewRequest(http.MethodGet, test.path, nil))
		if res.Code != test.status {
			t.Fatalf("GET %s = %d, want %d: %s", test.path, res.Code, test.status, res.Body.String())
		}
		assertErrorCode(t, res, test.code)
	}
}

func TestUserActivityRoute(t *testing.T) {
	options := newTestRouterOptions(newRouterGroupRepository(), &fakeSubmissionRepository{})
	router := newTestRouterWithHandlers(options)
	get := func(owner bool) map[string]any {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/users/seed-author/activity", nil)
		if owner {
			setAuth(req, "author")
		}
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != http.StatusOK {
			t.Fatalf("GET activity = %d %s", res.Code, res.Body.String())
		}
		var body struct {
			Data map[string]any `json:"data"`
		}
		if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		return body.Data
	}

	visitor := get(false)
	if options.activity.includePrivate {
		t.Fatal("a visitor counted private activity")
	}
	from, to := domain.ActivityRange(time.Now())
	if visitor["from"] != from.Format(time.DateOnly) || visitor["to"] != to.Format(time.DateOnly) || !options.activity.since.Equal(from) {
		t.Fatalf("range = %v..%v, since %v", visitor["from"], visitor["to"], options.activity.since)
	}
	days, _ := visitor["days"].([]any)
	want := map[string]any{"date": "2026-12-01", "libraries": float64(2), "problems": float64(0), "acs": float64(1)}
	if len(days) != 1 || !reflect.DeepEqual(days[0], want) {
		t.Fatalf("visitor days = %v", days)
	}

	if days, _ := get(true)["days"].([]any); len(days) != 2 || !options.activity.includePrivate {
		t.Fatalf("owner days = %v, includePrivate = %v", days, options.activity.includePrivate)
	}

	res := httptest.NewRecorder()
	router.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/api/v1/users/nobody/activity", nil))
	if res.Code != http.StatusNotFound {
		t.Fatalf("unknown handle = %d", res.Code)
	}
}

func TestUpdateMyProfileLinksRoute(t *testing.T) {
	options := newTestRouterOptions(newRouterGroupRepository(), &fakeSubmissionRepository{})
	router := newTestRouterWithHandlers(options)
	patch := func(body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPatch, "/api/v1/me/profile", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		setAuth(req, "author")
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		return res
	}

	res := patch(`{"atcoder":" @tourist ","x":"jack","github":"octo-cat"}`)
	want := `{"data":{"handle":"seed-author","avatar_url":null,"external_links":[` +
		`{"service":"atcoder","username":"tourist","url":"https://atcoder.jp/users/tourist"},` +
		`{"service":"x","username":"jack","url":"https://x.com/jack"},` +
		`{"service":"github","username":"octo-cat","url":"https://github.com/octo-cat"}]}}` + "\n"
	if res.Code != http.StatusOK || res.Body.String() != want {
		t.Fatalf("PATCH = %d %s", res.Code, res.Body.String())
	}

	// Left out keeps a link; null and "" remove one.
	res = patch(`{"x":null,"github":""}`)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"external_links":[{"service":"atcoder"`) || strings.Contains(res.Body.String(), `"service":"x"`) || strings.Contains(res.Body.String(), `"service":"github"`) {
		t.Fatalf("PATCH removal = %d %s", res.Code, res.Body.String())
	}

	// The public profile shows the links too.
	res = httptest.NewRecorder()
	router.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/api/v1/users/seed-author", nil))
	if !strings.Contains(res.Body.String(), `"url":"https://atcoder.jp/users/tourist"`) {
		t.Fatalf("GET /users/seed-author = %s", res.Body.String())
	}
}

func TestUpdateMyProfileLinksRouteRejects(t *testing.T) {
	tests := []struct {
		name     string
		body     string
		noHandle bool
		status   int
		code     string
	}{
		{name: "bad atcoder", body: `{"atcoder":"ab"}`, status: http.StatusBadRequest, code: "INVALID_ATCODER_USERNAME"},
		{name: "bad x", body: `{"x":"way_too_long_for_x_handles"}`, status: http.StatusBadRequest, code: "INVALID_X_USERNAME"},
		{name: "a URL", body: `{"github":"https://github.com/octo"}`, status: http.StatusBadRequest, code: "INVALID_GITHUB_USERNAME"},
		{name: "javascript", body: `{"github":"javascript:alert(1)"}`, status: http.StatusBadRequest, code: "INVALID_GITHUB_USERNAME"},
		{name: "unknown service", body: `{"topcoder":"tourist"}`, status: http.StatusBadRequest, code: "INVALID_REQUEST_BODY"},
		{name: "not a string", body: `{"github":42}`, status: http.StatusBadRequest, code: "INVALID_REQUEST_BODY"},
		{name: "no handle", body: `{"github":"octo"}`, noHandle: true, status: http.StatusConflict, code: "HANDLE_REQUIRED"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			options := newTestRouterOptions(newRouterGroupRepository(), &fakeSubmissionRepository{})
			if test.noHandle {
				options.profiles.profile = nil
			}
			router := newTestRouterWithHandlers(options)
			req := httptest.NewRequest(http.MethodPatch, "/api/v1/me/profile", bytes.NewBufferString(test.body))
			req.Header.Set("Content-Type", "application/json")
			setAuth(req, "author")
			res := httptest.NewRecorder()
			router.ServeHTTP(res, req)
			if res.Code != test.status {
				t.Fatalf("status = %d, want %d: %s", res.Code, test.status, res.Body.String())
			}
			assertErrorCode(t, res, test.code)
			if !test.noHandle && options.profiles.profile.Links != (domain.ExternalLinks{}) {
				t.Fatalf("a rejected request changed the links: %+v", options.profiles.profile.Links)
			}
		})
	}
}

func TestMyAvatarRoutes(t *testing.T) {
	options := newTestRouterOptions(newRouterGroupRepository(), &fakeSubmissionRepository{})
	router := newTestRouterWithHandlers(options)

	put := func() string {
		t.Helper()
		req := httptest.NewRequest(http.MethodPut, "/api/v1/me/avatar", bytes.NewReader(routerPNG(t, 40, 20)))
		setAuth(req, "user")
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		var body struct {
			Data struct {
				AvatarURL *string `json:"avatar_url"`
			} `json:"data"`
		}
		if err := json.NewDecoder(res.Body).Decode(&body); err != nil || res.Code != http.StatusOK || body.Data.AvatarURL == nil {
			t.Fatalf("PUT /me/avatar = %d, url = %v, err = %v", res.Code, body.Data.AvatarURL, err)
		}
		return *body.Data.AvatarURL
	}

	first := put()
	res := httptest.NewRecorder()
	router.ServeHTTP(res, httptest.NewRequest(http.MethodGet, first, nil))
	if res.Code != http.StatusOK {
		t.Fatalf("GET %s = %d %s", first, res.Code, res.Body.String())
	}
	for header, want := range map[string]string{
		"Content-Type":           "image/png",
		"X-Content-Type-Options": "nosniff",
		"Cache-Control":          "public, max-age=31536000, immutable",
	} {
		if got := res.Header().Get(header); got != want {
			t.Fatalf("%s = %q, want %q", header, got, want)
		}
	}
	if !bytes.HasPrefix(res.Body.Bytes(), []byte("\x89PNG")) {
		t.Fatalf("avatar body is not a PNG")
	}

	// A new picture gets a new URL, and the old one is gone.
	second := put()
	if second == first {
		t.Fatalf("avatar URL did not change: %s", second)
	}
	res = httptest.NewRecorder()
	router.ServeHTTP(res, httptest.NewRequest(http.MethodGet, first, nil))
	if res.Code != http.StatusNotFound {
		t.Fatalf("old avatar status = %d, want 404", res.Code)
	}

	req := httptest.NewRequest(http.MethodDelete, "/api/v1/me/avatar", nil)
	setAuth(req, "user")
	res = httptest.NewRecorder()
	router.ServeHTTP(res, req)
	if res.Code != http.StatusNoContent || options.profiles.profile.AvatarID != nil || len(options.avatars.objects) != 0 {
		t.Fatalf("DELETE /me/avatar = %d, avatar = %v, objects = %d", res.Code, options.profiles.profile.AvatarID, len(options.avatars.objects))
	}
}

func TestPutMyAvatarRouteRejects(t *testing.T) {
	tests := []struct {
		name     string
		body     []byte
		noHandle bool
		status   int
		code     string
	}{
		{name: "not an image", body: []byte("<svg></svg>"), status: http.StatusBadRequest, code: "INVALID_AVATAR_IMAGE"},
		{name: "over 1 MB", body: bytes.Repeat([]byte{0}, 1<<20+1), status: http.StatusBadRequest, code: "AVATAR_TOO_LARGE"},
		{name: "no handle", body: routerPNG(t, 8, 8), noHandle: true, status: http.StatusConflict, code: "HANDLE_REQUIRED"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			options := newTestRouterOptions(newRouterGroupRepository(), &fakeSubmissionRepository{})
			if test.noHandle {
				options.profiles.profile = nil
			}
			router := newTestRouterWithHandlers(options)
			req := httptest.NewRequest(http.MethodPut, "/api/v1/me/avatar", bytes.NewReader(test.body))
			setAuth(req, "user")
			res := httptest.NewRecorder()
			router.ServeHTTP(res, req)
			if res.Code != test.status {
				t.Fatalf("status = %d, want %d: %s", res.Code, test.status, res.Body.String())
			}
			assertErrorCode(t, res, test.code)
			if len(options.avatars.objects) != 0 {
				t.Fatalf("stored %d avatars", len(options.avatars.objects))
			}
		})
	}
}

func TestGetAvatarRouteNotFound(t *testing.T) {
	router := newTestRouter()
	for _, path := range []string{
		"/api/v1/avatars/0123456789abcdef0123456789abcdef",
		"/api/v1/avatars/not-an-id",
		"/api/v1/avatars/..%2Fsubmissions",
	} {
		res := httptest.NewRecorder()
		router.ServeHTTP(res, httptest.NewRequest(http.MethodGet, path, nil))
		if res.Code != http.StatusNotFound {
			t.Fatalf("GET %s = %d, want 404", path, res.Code)
		}
	}
}

func routerPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, width, height))); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func TestRemovedCategoryWritesAreGone(t *testing.T) {
	router := newTestRouter()
	for _, route := range []struct{ method, path string }{
		{http.MethodPost, "/api/v1/me/categories"},
		{http.MethodDelete, "/api/v1/categories/" + routerCategoryID},
		{http.MethodPost, "/api/v1/categories/" + routerCategoryID + "/libraries"},
	} {
		req := httptest.NewRequest(route.method, route.path, bytes.NewBufferString(`{}`))
		setAuth(req, "author")
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != http.StatusMethodNotAllowed && res.Code != http.StatusNotFound {
			t.Fatalf("%s %s = %d, want no such route", route.method, route.path, res.Code)
		}
	}
}

func TestListMyCategoriesRoute(t *testing.T) {
	repo := newRouterCategoryRepository()
	options := newTestRouterOptions(newRouterGroupRepository(), &fakeSubmissionRepository{})
	options.categories = repo
	router := newTestRouterWithHandlers(options)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/me/categories", nil)
	setAuth(req, "author")
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"id":"`+routerCategoryID+`"`) {
		t.Fatalf("GET /me/categories = %d %s", res.Code, res.Body.String())
	}
	if !repo.listParams.IncludeHidden || repo.listParams.OwnerUserID != routerUserID {
		t.Fatalf("params = %+v", repo.listParams)
	}
}

func TestListCategoriesByHandleRoute(t *testing.T) {
	repo := newRouterCategoryRepository()
	options := newTestRouterOptions(newRouterGroupRepository(), &fakeSubmissionRepository{})
	options.categories = repo
	router := newTestRouterWithHandlers(options)
	res := httptest.NewRecorder()

	router.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/api/v1/users/seed-author/categories?limit=5&offset=1", nil))

	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"owner":"seed-author"`) {
		t.Fatalf("GET /users/seed-author/categories = %d %s", res.Code, res.Body.String())
	}
	want := repository.ListCategoriesParams{OwnerUserID: routerUserID, IncludeHidden: false, Limit: 5, Offset: 1}
	if repo.listParams != want {
		t.Fatalf("params = %+v, want %+v", repo.listParams, want)
	}
}

func TestGetCategoryRoute(t *testing.T) {
	router := newTestRouter()
	res := httptest.NewRecorder()
	router.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/api/v1/categories/aaaaaaaaaaaaaaaaaaaa", nil))
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"id":"`+routerCategoryID+`","owner":"seed-author","name":"グラフ"`) {
		t.Fatalf("GET category = %d %s", res.Code, res.Body.String())
	}
}

func TestGetHiddenCategoryRoute(t *testing.T) {
	options := newTestRouterOptions(newRouterGroupRepository(), &fakeSubmissionRepository{})
	options.categories.(*routerCategoryRepository).category.HasPublicLibrary = false
	router := newTestRouterWithHandlers(options)

	res := httptest.NewRecorder()
	router.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/api/v1/categories/aaaaaaaaaaaaaaaaaaaa", nil))
	if res.Code != http.StatusNotFound {
		t.Fatalf("anonymous status = %d, want 404", res.Code)
	}
	assertErrorCode(t, res, "CATEGORY_NOT_FOUND")

	req := httptest.NewRequest(http.MethodGet, "/api/v1/categories/aaaaaaaaaaaaaaaaaaaa", nil)
	setAuth(req, "user")
	res = httptest.NewRecorder()
	router.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("owner status = %d, want 200: %s", res.Code, res.Body.String())
	}
}

func TestGetCategoryRouteNotFound(t *testing.T) {
	options := newTestRouterOptions(newRouterGroupRepository(), &fakeSubmissionRepository{})
	options.categories.(*routerCategoryRepository).category = nil
	router := newTestRouterWithHandlers(options)
	res := httptest.NewRecorder()

	router.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/api/v1/categories/eeeeeeeeeeeeeeeeeeee", nil))

	if res.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusNotFound)
	}
	assertErrorCode(t, res, "CATEGORY_NOT_FOUND")
}

func TestUpdateCategoryRoute(t *testing.T) {
	repo := newRouterCategoryRepository()
	options := newTestRouterOptions(newRouterGroupRepository(), &fakeSubmissionRepository{})
	options.categories = repo
	router := newTestRouterWithHandlers(options)

	patch := httptest.NewRequest(http.MethodPatch, "/api/v1/categories/"+routerCategoryID, bytes.NewBufferString(`{"description":"graphs and trees"}`))
	setAuth(patch, "user")
	res := httptest.NewRecorder()
	router.ServeHTTP(res, patch)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"owner":"seed-author"`) || !strings.Contains(res.Body.String(), `"description":"graphs and trees"`) {
		t.Fatalf("PATCH = %d %s", res.Code, res.Body.String())
	}

	other := httptest.NewRequest(http.MethodPatch, "/api/v1/categories/"+routerCategoryID, bytes.NewBufferString(`{"name":"x"}`))
	setAuthAsUser(other, adminUserID, string(domain.UserRoleAdmin))
	res = httptest.NewRecorder()
	router.ServeHTTP(res, other)
	if res.Code != http.StatusForbidden {
		t.Fatalf("non-owner PATCH = %d, want 403", res.Code)
	}
}

func TestLibraryRoutes(t *testing.T) {
	router := newTestRouter()

	create := httptest.NewRequest(http.MethodPost, "/api/v1/me/libraries", bytes.NewBufferString(`{"name":"UnionFind","description":"","visibility":"private","category":"グラフ"}`))
	req := create
	req.Header.Set("Content-Type", "application/json")
	setAuth(req, "author")
	createRes := httptest.NewRecorder()
	router.ServeHTTP(createRes, create)
	if createRes.Code != http.StatusCreated {
		t.Fatalf("create status = %d: %s", createRes.Code, createRes.Body.String())
	}
	var created struct {
		Data struct {
			ID       string `json:"id"`
			Owner    string `json:"owner"`
			Category struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"category"`
			Name       string `json:"name"`
			Visibility string `json:"visibility"`
		} `json:"data"`
	}
	if err := json.NewDecoder(createRes.Body).Decode(&created); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if created.Data.ID != routerLibraryID || created.Data.Owner != "seed-author" || created.Data.Category.ID != routerCategoryID ||
		created.Data.Category.Name != "グラフ" || created.Data.Name != "UnionFind" || created.Data.Visibility != "private" {
		t.Fatalf("data = %+v", created.Data)
	}

	patch := httptest.NewRequest(http.MethodPatch, "/api/v1/libraries/bbbbbbbbbbbbbbbbbbbb", bytes.NewBufferString(`{"visibility":"public"}`))
	patch.Header.Set("Content-Type", "application/json")
	setAuth(patch, "author")
	patchRes := httptest.NewRecorder()
	router.ServeHTTP(patchRes, patch)
	if patchRes.Code != http.StatusOK {
		t.Fatalf("patch status = %d: %s", patchRes.Code, patchRes.Body.String())
	}

	get := httptest.NewRequest(http.MethodGet, "/api/v1/libraries/bbbbbbbbbbbbbbbbbbbb", nil)
	getRes := httptest.NewRecorder()
	router.ServeHTTP(getRes, get)
	if getRes.Code != http.StatusOK {
		t.Fatalf("get status = %d: %s", getRes.Code, getRes.Body.String())
	}

	list := httptest.NewRequest(http.MethodGet, "/api/v1/categories/aaaaaaaaaaaaaaaaaaaa/libraries?limit=3", nil)
	listRes := httptest.NewRecorder()
	router.ServeHTTP(listRes, list)
	if listRes.Code != http.StatusOK {
		t.Fatalf("list status = %d: %s", listRes.Code, listRes.Body.String())
	}
}

func TestLibraryRoutesRequireAuth(t *testing.T) {
	router := newTestRouter()
	for _, route := range []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodPost, "/api/v1/me/libraries", `{"name":"UnionFind","category":"グラフ","visibility":"public"}`},
		{http.MethodPatch, "/api/v1/libraries/bbbbbbbbbbbbbbbbbbbb", `{"visibility":"public"}`},
	} {
		req := httptest.NewRequest(route.method, route.path, bytes.NewBufferString(route.body))
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s status = %d, want %d", route.method, route.path, res.Code, http.StatusUnauthorized)
		}
	}
}

func TestPrivateLibraryHiddenFromAdminViaHTTP(t *testing.T) {
	options := newTestRouterWithPrivateLibrary()
	router := newTestRouterWithHandlers(options)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/libraries/bbbbbbbbbbbbbbbbbbbb", nil)
	req.Header.Set("X-User-ID", adminUserID)
	req.Header.Set("X-User-Role", "admin")
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d; body=%s", res.Code, http.StatusNotFound, res.Body.String())
	}
	assertErrorCode(t, res, "LIBRARY_NOT_FOUND")

	list := httptest.NewRequest(http.MethodGet, "/api/v1/categories/aaaaaaaaaaaaaaaaaaaa/libraries", nil)
	list.Header.Set("X-User-ID", adminUserID)
	list.Header.Set("X-User-Role", "admin")
	listRes := httptest.NewRecorder()
	router.ServeHTTP(listRes, list)
	if listRes.Code != http.StatusOK {
		t.Fatalf("list status = %d", listRes.Code)
	}
	var body struct {
		Data []struct {
			Visibility string `json:"visibility"`
		} `json:"data"`
	}
	if err := json.NewDecoder(listRes.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	for _, library := range body.Data {
		if library.Visibility == "private" {
			t.Fatal("private library must not leak into other users' list")
		}
	}
}

func TestLibraryOwnerRequiredViaHTTP(t *testing.T) {
	router := newTestRouter()
	req := httptest.NewRequest(http.MethodPatch, "/api/v1/libraries/bbbbbbbbbbbbbbbbbbbb", bytes.NewBufferString(`{"visibility":"public"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-User-ID", adminUserID)
	req.Header.Set("X-User-Role", "admin")
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusForbidden)
	}
	assertErrorCode(t, res, "LIBRARY_FORBIDDEN")
}

func TestLibraryUpdateEmptyAndUnknownFields(t *testing.T) {
	router := newTestRouter()
	empty := httptest.NewRequest(http.MethodPatch, "/api/v1/libraries/bbbbbbbbbbbbbbbbbbbb", bytes.NewBufferString(`{}`))
	empty.Header.Set("Content-Type", "application/json")
	setAuth(empty, "author")
	emptyRes := httptest.NewRecorder()
	router.ServeHTTP(emptyRes, empty)
	if emptyRes.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", emptyRes.Code, http.StatusBadRequest)
	}
	assertErrorCode(t, emptyRes, "EMPTY_UPDATE")

	unknown := httptest.NewRequest(http.MethodPatch, "/api/v1/libraries/bbbbbbbbbbbbbbbbbbbb", bytes.NewBufferString(`{"slug":"union-find"}`))
	unknown.Header.Set("Content-Type", "application/json")
	setAuth(unknown, "author")
	unknownRes := httptest.NewRecorder()
	router.ServeHTTP(unknownRes, unknown)
	if unknownRes.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", unknownRes.Code, http.StatusBadRequest)
	}
	assertErrorCode(t, unknownRes, "INVALID_REQUEST_BODY")
}

func TestLibraryListPaginationInvalid(t *testing.T) {
	router := newTestRouter()
	for _, query := range []string{"?limit=0", "?limit=101", "?offset=-1"} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/categories/aaaaaaaaaaaaaaaaaaaa/libraries"+query, nil)
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != http.StatusBadRequest {
			t.Fatalf("query = %q, status = %d", query, res.Code)
		}
	}
}

func newTestRouterWithPrivateLibrary() *testRouterOptions {
	options := newTestRouterOptions(newRouterGroupRepository(), &fakeSubmissionRepository{})
	repo := newFakeLibraryRouterRepository(domain.LibraryVisibilityPrivate)
	options.libraries = repo
	return options
}

func TestLibraryVersionRoutes(t *testing.T) {
	router := newTestRouter()

	create := httptest.NewRequest(http.MethodPost, "/api/v1/libraries/bbbbbbbbbbbbbbbbbbbb/versions", bytes.NewBufferString(`{"source_code":"def add(a, b):\n    return a + b\n"}`))
	create.Header.Set("Content-Type", "application/json")
	setAuth(create, "author")
	createRes := httptest.NewRecorder()
	router.ServeHTTP(createRes, create)
	if createRes.Code != http.StatusCreated {
		t.Fatalf("create status = %d: %s", createRes.Code, createRes.Body.String())
	}
	var created struct {
		Data struct {
			ID            string `json:"id"`
			VersionNumber int    `json:"version_number"`
			SourceCode    string `json:"source_code"`
			ContentSHA256 string `json:"content_sha256"`
			ByteSize      int    `json:"byte_size"`
		} `json:"data"`
	}
	if err := json.NewDecoder(createRes.Body).Decode(&created); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if created.Data.VersionNumber != 1 || created.Data.SourceCode != "def add(a, b):\n    return a + b\n" || created.Data.ContentSHA256 == "" {
		t.Fatalf("data = %+v", created.Data)
	}

	detail := httptest.NewRequest(http.MethodGet, "/api/v1/libraries/bbbbbbbbbbbbbbbbbbbb/versions/1", nil)
	detailRes := httptest.NewRecorder()
	router.ServeHTTP(detailRes, detail)
	if detailRes.Code != http.StatusOK {
		t.Fatalf("detail status = %d: %s", detailRes.Code, detailRes.Body.String())
	}

	list := httptest.NewRequest(http.MethodGet, "/api/v1/libraries/bbbbbbbbbbbbbbbbbbbb/versions?limit=2&offset=1", nil)
	listRes := httptest.NewRecorder()
	router.ServeHTTP(listRes, list)
	if listRes.Code != http.StatusOK {
		t.Fatalf("list status = %d: %s", listRes.Code, listRes.Body.String())
	}
	var listBody struct {
		Data []struct {
			VersionNumber int `json:"version_number"`
		} `json:"data"`
	}
	if err := json.NewDecoder(listRes.Body).Decode(&listBody); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(listBody.Data) != 0 {
		t.Fatalf("list = %+v", listBody.Data)
	}
}

func TestLibraryVersionCreateRequiresAuth(t *testing.T) {
	router := newTestRouter()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/libraries/bbbbbbbbbbbbbbbbbbbb/versions", bytes.NewBufferString(`{"source_code":"x"}`))
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)
	if res.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusUnauthorized)
	}
}

func TestLibraryVersionDetailNotFound(t *testing.T) {
	router := newTestRouter()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/libraries/bbbbbbbbbbbbbbbbbbbb/versions/9", nil)
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)
	if res.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusNotFound)
	}
	assertErrorCode(t, res, "LIBRARY_VERSION_NOT_FOUND")
}

func TestLibraryVersionNumberValidation(t *testing.T) {
	router := newTestRouter()
	for _, raw := range []string{"abc", "0", "-1", "99999999999999999999999"} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/libraries/bbbbbbbbbbbbbbbbbbbb/versions/"+raw, nil)
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != http.StatusBadRequest {
			t.Fatalf("version %q status = %d, want 400", raw, res.Code)
		}
		assertErrorCode(t, res, "INVALID_VERSION_NUMBER")
	}
}

// TestLibraryVersionNumberRejectsInt32Overflow guards both paths that feed a
// version number to the repository. The sqlc query casts version_number to
// int32, so 4294967297 would wrap to version 1 without the handler bound.
func TestLibraryVersionNumberRejectsInt32Overflow(t *testing.T) {
	router := newTestRouter()
	for _, raw := range []string{"2147483648", "4294967296", "4294967297"} {
		getReq := httptest.NewRequest(http.MethodGet, "/api/v1/libraries/bbbbbbbbbbbbbbbbbbbb/versions/"+raw, nil)
		getRes := httptest.NewRecorder()
		router.ServeHTTP(getRes, getReq)
		if getRes.Code != http.StatusBadRequest {
			t.Fatalf("GET version %q status = %d, want 400", raw, getRes.Code)
		}
		assertErrorCode(t, getRes, "INVALID_VERSION_NUMBER")

		linkReq := httptest.NewRequest(http.MethodPut, "/api/v1/libraries/bbbbbbbbbbbbbbbbbbbb/versions/"+raw+"/submission-url", bytes.NewBufferString(`{"submission_url":"https://judge.example.com/submissions/7"}`))
		linkReq.Header.Set("Content-Type", "application/json")
		setAuth(linkReq, "user")
		linkRes := httptest.NewRecorder()
		router.ServeHTTP(linkRes, linkReq)
		if linkRes.Code != http.StatusBadRequest {
			t.Fatalf("submission URL version %q status = %d, want 400: %s", raw, linkRes.Code, linkRes.Body.String())
		}
		assertErrorCode(t, linkRes, "INVALID_VERSION_NUMBER")
	}
}

// TestLibraryErrorMessagesMatchSpecContract pins the exact spec §10 messages
// returned to clients: the documented invalid cases (non-numeric/non-positive
// version, negative offset) keep their exact strings, while int32 overflow uses
// distinct stable 400 messages.
func TestLibraryErrorMessagesMatchSpecContract(t *testing.T) {
	router := newTestRouter()
	cases := []struct {
		name        string
		path        string
		wantCode    string
		wantMessage string
	}{
		{"non-positive version", "/api/v1/libraries/bbbbbbbbbbbbbbbbbbbb/versions/0", "INVALID_VERSION_NUMBER", "version_number must be a positive integer"},
		{"non-numeric version", "/api/v1/libraries/bbbbbbbbbbbbbbbbbbbb/versions/abc", "INVALID_VERSION_NUMBER", "version_number must be a positive integer"},
		{"version overflow", "/api/v1/libraries/bbbbbbbbbbbbbbbbbbbb/versions/4294967297", "INVALID_VERSION_NUMBER", "version_number is too large"},
		{"negative offset", "/api/v1/categories/aaaaaaaaaaaaaaaaaaaa/libraries?offset=-1", "INVALID_OFFSET", "offset must be greater than or equal to 0"},
		{"offset overflow", "/api/v1/categories/aaaaaaaaaaaaaaaaaaaa/libraries?offset=4294967297", "INVALID_OFFSET", "offset is too large"},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != http.StatusBadRequest {
			t.Fatalf("%s: status = %d, want 400: %s", tc.name, res.Code, res.Body.String())
		}
		var body struct {
			Error struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
			t.Fatalf("%s: decode response: %v", tc.name, err)
		}
		if body.Error.Code != tc.wantCode || body.Error.Message != tc.wantMessage {
			t.Fatalf("%s: got (%q, %q), want (%q, %q)", tc.name, body.Error.Code, body.Error.Message, tc.wantCode, tc.wantMessage)
		}
	}
}

// TestLibraryListOffsetRejectsInt32Overflow verifies every library list casts
// its offset to int32; an overflowing offset must produce a stable client error
// instead of silently wrapping to a different page.
func TestLibraryListOffsetRejectsInt32Overflow(t *testing.T) {
	router := newTestRouter()
	for _, path := range []string{
		"/api/v1/categories/aaaaaaaaaaaaaaaaaaaa/libraries",
		"/api/v1/libraries/bbbbbbbbbbbbbbbbbbbb/versions",
	} {
		for _, raw := range []string{"2147483648", "4294967297"} {
			req := httptest.NewRequest(http.MethodGet, path+"?offset="+raw, nil)
			setAuth(req, "user")
			res := httptest.NewRecorder()
			router.ServeHTTP(res, req)
			if res.Code != http.StatusBadRequest {
				t.Fatalf("%s?offset=%s status = %d, want 400: %s", path, raw, res.Code, res.Body.String())
			}
			assertErrorCode(t, res, "INVALID_OFFSET")
		}
	}
}

func TestLibraryVersionMethodNotAllowed(t *testing.T) {
	router := newTestRouter()
	for _, pair := range []struct{ method, path string }{
		{http.MethodPatch, "/api/v1/libraries/bbbbbbbbbbbbbbbbbbbb/versions/1"},
		{http.MethodDelete, "/api/v1/libraries/bbbbbbbbbbbbbbbbbbbb/versions/1"},
	} {
		req := httptest.NewRequest(pair.method, pair.path, nil)
		setAuth(req, "author")
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != http.StatusMethodNotAllowed {
			t.Fatalf("%s status = %d, want 405", pair.method, res.Code)
		}
	}
}

const (
	routerCategoryID = "aaaaaaaaaaaaaaaaaaaa"
	routerLibraryID  = "bbbbbbbbbbbbbbbbbbbb"
)

type routerCategoryRepository struct {
	listParams repository.ListCategoriesParams
	category   *domain.Category
}

// newRouterCategoryRepository serves the router user's category
// routerCategoryID, which holds a public library.
func newRouterCategoryRepository() *routerCategoryRepository {
	return &routerCategoryRepository{
		category: &domain.Category{
			ID:               "11111111-1111-4111-8111-111111111111",
			PublicID:         routerCategoryID,
			OwnerUserID:      routerUserID,
			OwnerHandle:      "seed-author",
			Name:             "グラフ",
			HasPublicLibrary: true,
		},
	}
}

func (r *routerCategoryRepository) FindByPublicID(_ context.Context, publicID string) (*domain.Category, error) {
	if r.category == nil || publicID != r.category.PublicID {
		return nil, apperror.NotFound("CATEGORY_NOT_FOUND", "category not found")
	}
	category := *r.category
	return &category, nil
}

func (r *routerCategoryRepository) ListByOwner(_ context.Context, params repository.ListCategoriesParams) ([]domain.Category, error) {
	r.listParams = params
	return []domain.Category{*r.category}, nil
}

func (r *routerCategoryRepository) Update(_ context.Context, params repository.UpdateCategoryParams) (*domain.Category, error) {
	category := *r.category
	category.OwnerHandle, category.HasPublicLibrary = "", false
	if params.Name != nil {
		category.Name = *params.Name
	}
	if params.Description != nil {
		category.Description = *params.Description
	}
	return &category, nil
}

type routerUserProfileRepository struct {
	createParams repository.CreateUserProfileParams
	profile      *domain.UserProfile
}

// newRouterUserProfileRepository knows the router user as "seed-author".
func newRouterUserProfileRepository() *routerUserProfileRepository {
	return &routerUserProfileRepository{
		profile: &domain.UserProfile{UserID: routerUserID, Handle: "seed-author"},
	}
}

func (r *routerUserProfileRepository) Create(_ context.Context, params repository.CreateUserProfileParams) (*domain.UserProfile, error) {
	r.createParams = params
	return &domain.UserProfile{UserID: params.UserID, Handle: params.Handle}, nil
}

func (r *routerUserProfileRepository) FindByUserID(_ context.Context, userID string) (*domain.UserProfile, error) {
	if r.profile == nil || r.profile.UserID != userID {
		return nil, apperror.NotFound("USER_NOT_FOUND", "user not found")
	}
	return r.profile, nil
}

func (r *routerUserProfileRepository) FindByHandle(_ context.Context, handle string) (*domain.UserProfile, error) {
	if r.profile == nil || r.profile.Handle != handle {
		return nil, apperror.NotFound("USER_NOT_FOUND", "user not found")
	}
	return r.profile, nil
}

func (r *routerUserProfileRepository) SetAvatar(_ context.Context, userID string, avatarID *string) (*domain.UserProfile, error) {
	if r.profile == nil || r.profile.UserID != userID {
		return nil, apperror.NotFound("USER_NOT_FOUND", "user not found")
	}
	updated := *r.profile
	updated.AvatarID = avatarID
	r.profile = &updated
	return r.profile, nil
}

func (r *routerUserProfileRepository) UpdateLinks(_ context.Context, params repository.UpdateUserProfileLinksParams) (*domain.UserProfile, error) {
	if r.profile == nil || r.profile.UserID != params.UserID {
		return nil, apperror.NotFound("USER_NOT_FOUND", "user not found")
	}
	updated := *r.profile
	for _, link := range []struct {
		change repository.LinkChange
		field  **string
	}{{params.AtCoder, &updated.Links.AtCoder}, {params.X, &updated.Links.X}, {params.GitHub, &updated.Links.GitHub}} {
		if link.change.Set {
			*link.field = link.change.Value
		}
	}
	r.profile = &updated
	return r.profile, nil
}

// fakeActivityRepository has one public day and one more for the owner.
type fakeActivityRepository struct {
	includePrivate bool
	since          time.Time
}

func (r *fakeActivityRepository) ListDays(_ context.Context, _ string, since time.Time, includePrivate bool) ([]domain.ActivityDay, error) {
	r.includePrivate, r.since = includePrivate, since
	days := []domain.ActivityDay{{Date: time.Date(2026, 12, 1, 0, 0, 0, 0, domain.ActivityLocation), Libraries: 2, ACs: 1}}
	if includePrivate {
		days = append(days, domain.ActivityDay{Date: time.Date(2026, 12, 3, 0, 0, 0, 0, domain.ActivityLocation), Problems: 1})
	}
	return days, nil
}

type fakeAvatarStorage struct {
	objects map[string][]byte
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
	delete(s.objects, avatarID)
	return nil
}

type fakeLibraryRouterRepository struct {
	library      domain.Library
	updateParams repository.UpdateLibraryParams
	createParams repository.CreateLibraryParams
	createErr    error
	listPublic   []domain.Library
	listAll      []domain.Library
}

// newFakeLibraryRouterRepository serves the router user's library
// routerLibraryID in category routerCategoryID.
func newFakeLibraryRouterRepository(visibility domain.LibraryVisibility) *fakeLibraryRouterRepository {
	return &fakeLibraryRouterRepository{
		library: domain.Library{
			ID:               "22222222-2222-4222-8222-222222222222",
			PublicID:         routerLibraryID,
			CategoryPublicID: routerCategoryID,
			CategoryName:     "グラフ",
			OwnerUserID:      routerUserID,
			OwnerHandle:      "seed-author",
			Name:             "UnionFind",
			Visibility:       visibility,
		},
	}
}

func (r *fakeLibraryRouterRepository) Create(_ context.Context, params repository.CreateLibraryParams) (*domain.Library, error) {
	r.createParams = params
	if r.createErr != nil {
		return nil, r.createErr
	}
	library := r.library
	library.Name = params.Name
	library.Description = params.Description
	library.Visibility = params.Visibility
	return &library, nil
}

func (r *fakeLibraryRouterRepository) Update(_ context.Context, params repository.UpdateLibraryParams) (*domain.Library, error) {
	r.updateParams = params
	library := r.library
	if params.Visibility != nil {
		library.Visibility = domain.LibraryVisibility(*params.Visibility)
	}
	if params.Name != nil {
		library.Name = *params.Name
	}
	return &library, nil
}

func (r *fakeLibraryRouterRepository) FindByPublicID(_ context.Context, publicID string) (*domain.Library, error) {
	if publicID != r.library.PublicID {
		return nil, apperror.NotFound("LIBRARY_NOT_FOUND", "library not found")
	}
	library := r.library
	return &library, nil
}

func (r *fakeLibraryRouterRepository) ListByCategory(_ context.Context, params repository.ListLibrariesParams) ([]domain.Library, error) {
	if params.IncludePrivate {
		return r.listAll, nil
	}
	return r.listPublic, nil
}

func (r *fakeLibraryRouterRepository) ListByOwner(_ context.Context, params repository.ListOwnerLibrariesParams) ([]domain.Library, error) {
	if params.IncludePrivate {
		return r.listAll, nil
	}
	return r.listPublic, nil
}

func (r *fakeLibraryRouterRepository) CountByOwner(_ context.Context, _ string, includePrivate bool) (int, error) {
	if includePrivate {
		return len(r.listAll), nil
	}
	return len(r.listPublic), nil
}

func (r *fakeLibraryRouterRepository) ListAllPublic(_ context.Context, _, _ int) ([]domain.Library, error) {
	return []domain.Library{r.library}, nil
}

type fakeLibraryVersionRouterRepository struct {
	createParams repository.CreateLibraryVersionParams
	createErr    error
	createCalls  int
	byNumber     map[int]*domain.LibraryVersion
	summaries    []domain.LibraryVersion
	listParams   repository.ListLibraryVersionsParams
}

func newFakeLibraryVersionRouterRepository() *fakeLibraryVersionRouterRepository {
	return &fakeLibraryVersionRouterRepository{
		byNumber: map[int]*domain.LibraryVersion{
			1: {ID: "33333333-3333-4333-8333-333333333333", VersionNumber: 1, SourceCode: "def add(a, b):\n    return a + b\n", ContentSHA256: "ba1a531f581d2e6094e978ed6f7aca7a8d92eeb62c6e7ad73ee692f7f18bc772", ByteSize: 31},
		},
	}
}

func (r *fakeLibraryVersionRouterRepository) Create(_ context.Context, params repository.CreateLibraryVersionParams) (*domain.LibraryVersion, error) {
	r.createCalls++
	r.createParams = params
	if r.createErr != nil {
		return nil, r.createErr
	}
	return &domain.LibraryVersion{
		ID:            "33333333-3333-4333-8333-333333333333",
		LibraryID:     params.LibraryID,
		VersionNumber: 1,
		SourceCode:    params.SourceCode,
		ContentSHA256: domain.LibrarySourceSHA256(params.SourceCode),
		ByteSize:      len([]byte(params.SourceCode)),
		CreatedBy:     params.CreatedBy,
	}, nil
}

func (r *fakeLibraryVersionRouterRepository) FindByNumber(_ context.Context, _ string, versionNumber int, _ string) (*domain.LibraryVersion, error) {
	if version, ok := r.byNumber[versionNumber]; ok {
		return version, nil
	}
	return nil, apperror.NotFound("LIBRARY_VERSION_NOT_FOUND", "library version not found")
}

func (r *fakeLibraryVersionRouterRepository) ListSummaries(_ context.Context, params repository.ListLibraryVersionsParams) ([]domain.LibraryVersion, error) {
	r.listParams = params
	return r.summaries, nil
}

func (r *fakeLibraryVersionRouterRepository) SetSubmissionURL(_ context.Context, params repository.SetLibraryVersionSubmissionURLParams) (*domain.LibraryVersion, error) {
	version, ok := r.byNumber[params.VersionNumber]
	if !ok {
		return nil, apperror.NotFound("LIBRARY_VERSION_NOT_FOUND", "library version not found")
	}
	version.SubmissionURL = ""
	if params.SubmissionURL != nil {
		version.SubmissionURL = *params.SubmissionURL
	}
	return version, nil
}

func TestSiteWideListRoutes(t *testing.T) {
	router := newTestRouter()

	get := func(path string, authed bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if authed {
			setAuth(req, "user")
		}
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		return res
	}

	if res := get("/api/v1/libraries", false); res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"owner":"seed-author","category":{"id":"`+routerCategoryID+`","name":"グラフ"}`) {
		t.Fatalf("anonymous GET /libraries = %d %s", res.Code, res.Body.String())
	}

	// /submissions/recent must not be captured by /submissions/{submission_id}.
	res := get("/api/v1/submissions/recent", false)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"problem_title":"A + B"`) {
		t.Fatalf("anonymous GET /submissions/recent = %d %s", res.Code, res.Body.String())
	}
	for _, private := range []string{"user_id", "source_code"} {
		if strings.Contains(res.Body.String(), private) {
			t.Fatalf("recent submissions must not expose %q: %s", private, res.Body.String())
		}
	}

	if res := get("/api/v1/me/problems", false); res.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous GET /me/problems = %d, want 401", res.Code)
	}
	res = get("/api/v1/me/problems", true)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"created_by":"seed-author"`) || strings.Contains(res.Body.String(), routerUserID) {
		t.Fatalf("GET /me/problems = %d %s", res.Code, res.Body.String())
	}
}
