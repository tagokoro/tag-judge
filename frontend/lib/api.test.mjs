import { test } from "node:test";
import assert from "node:assert/strict";
import {
  apiRequest,
  createJudgeClient,
  describeError,
  isApiRequestError,
  probeCookieSession,
} from "./api.ts";

function jsonResponse(status, body) {
  return {
    status,
    ok: status >= 200 && status < 300,
    text: async () => (body === undefined ? "" : JSON.stringify(body)),
  };
}

function recorder(response) {
  const calls = [];
  const fake = async (url, init) => {
    calls.push({ url, init });
    return typeof response === "function" ? response(url, init) : response;
  };
  return { calls, fake };
}

test("apiRequest unwraps {data} and always uses same-origin /api/v1", async () => {
  const { calls, fake } = recorder(jsonResponse(200, { data: { id: "abc" } }));
  const data = await apiRequest("/me/categories", { method: "GET" }, null, fake);
  assert.deepEqual(data, { id: "abc" });
  assert.equal(calls[0].url, "/api/v1/me/categories");
  assert.equal(calls[0].init.credentials, "same-origin");
  assert.equal(calls[0].init.headers["X-User-ID"], undefined);
});

test("apiRequest attaches dev headers only when explicitly provided", async () => {
  const { calls, fake } = recorder(jsonResponse(200, { data: 1 }));
  await apiRequest("/me", {}, null, fake);
  assert.equal(calls[0].init.headers["X-User-ID"], undefined);
  await apiRequest(
    "/me",
    {},
    { "X-User-ID": "u1", "X-User-Role": "admin" },
    fake,
  );
  assert.equal(calls[1].init.headers["X-User-ID"], "u1");
  assert.equal(calls[1].init.headers["X-User-Role"], "admin");
});

test("apiRequest JSON-encodes the body and sets Content-Type", async () => {
  const { calls, fake } = recorder(jsonResponse(201, { data: { ok: true } }));
  const input = { name: "グラフ", description: "" };
  await apiRequest("/me/categories", { method: "POST", json: input }, null, fake);
  assert.equal(calls[0].init.method, "POST");
  assert.equal(calls[0].init.headers["Content-Type"], "application/json");
  assert.deepEqual(JSON.parse(calls[0].init.body), input);
});

test("apiRequest throws a typed ApiRequestError on an error envelope", async () => {
  const { fake } = recorder(
    jsonResponse(404, {
      error: { code: "LIBRARY_NOT_FOUND", message: "library not found" },
    }),
  );
  await assert.rejects(
    () => apiRequest("/whatever", {}, null, fake),
    (error) => {
      assert.ok(isApiRequestError(error));
      assert.equal(error.code, "LIBRARY_NOT_FOUND");
      assert.equal(error.message, "library not found");
      assert.equal(error.status, 404);
      return true;
    },
  );
  assert.match(
    describeError(
      Object.assign(new Error("boom"), { name: "ApiRequestError", code: "X", status: 400 }),
    ),
    /X: boom \(HTTP 400\)/,
  );
});

test("apiRequest treats 204 (logout) as an empty success", async () => {
  const { calls, fake } = recorder({ status: 204, ok: true, text: async () => "" });
  const result = await apiRequest("/auth/logout", { method: "POST" }, null, fake);
  assert.equal(result, undefined);
  assert.equal(calls[0].url, "/api/v1/auth/logout");
});

test("probeCookieSession calls /me with no dev headers", async () => {
  const { calls, fake } = recorder(
    jsonResponse(200, { data: { user_id: "u", role: "author" } }),
  );
  const me = await probeCookieSession(fake);
  assert.deepEqual(me, { user_id: "u", role: "author" });
  assert.equal(calls[0].url, "/api/v1/me");
  assert.equal(calls[0].init.headers["X-User-ID"], undefined);
  assert.equal(calls[0].init.credentials, "same-origin");
});

test("createJudgeClient builds the site-wide list endpoints", async () => {
  const { calls, fake } = recorder(jsonResponse(200, { data: [] }));
  const client = createJudgeClient(() => null, fake);
  await client.listPublicLibraries();
  await client.listProblems();
  await client.listMyProblems();
  await client.listRecentSubmissions();
  await client.listMySubmissions();
  assert.deepEqual(
    calls.map((call) => call.url),
    [
      "/api/v1/libraries?limit=100",
      "/api/v1/problems?limit=100",
      "/api/v1/me/problems?limit=100",
      "/api/v1/submissions/recent?limit=100",
      "/api/v1/submissions?limit=100",
    ],
  );
});

test("createJudgeClient builds the problem and submission endpoints", async () => {
  const { calls, fake } = recorder(jsonResponse(200, { data: { id: 10 } }));
  const client = createJudgeClient(() => null, fake);
  await client.getProblem(3);
  await client.listMySubmissions(3);
  await client.getSubmission(10);
  const created = await client.createSubmission(3, { language: "python", source_code: "print(1)" }, "key-1");
  assert.equal(created.id, 10);
  assert.deepEqual(
    calls.map((call) => [call.init.method ?? "GET", call.url]),
    [
      ["GET", "/api/v1/problems/3"],
      ["GET", "/api/v1/submissions?limit=100&problem_id=3"],
      ["GET", "/api/v1/submissions/10"],
      ["POST", "/api/v1/problems/3/submissions"],
    ],
  );
  const post = calls[3].init;
  assert.equal(post.headers["Idempotency-Key"], "key-1");
  assert.deepEqual(JSON.parse(post.body), { language: "python", source_code: "print(1)" });
});

test("apiRequest keeps Retry-After on a refused request", async () => {
  const response = {
    status: 429,
    ok: false,
    headers: new Headers({ "Retry-After": "7" }),
    text: async () => JSON.stringify({ error: { code: "USER_RATE_LIMIT_EXCEEDED", message: "slow down" } }),
  };
  await assert.rejects(apiRequest("/code-runs", {}, null, async () => response), (error) => {
    assert.equal(error.code, "USER_RATE_LIMIT_EXCEEDED");
    assert.equal(error.retryAfter, 7);
    return true;
  });
  await assert.rejects(apiRequest("/x", {}, null, async () => jsonResponse(500, { error: { code: "INTERNAL_ERROR" } })), (error) => {
    assert.equal(error.retryAfter, undefined);
    return true;
  });
});

// A version's submission URL is a self-declared related-submission URL set by
// the owner. PUT carries ONLY submission_url; DELETE clears it (204).
test("createJudgeClient builds the version submission-URL endpoints", async () => {
  const { calls, fake } = recorder((url, init) =>
    init.method === "DELETE" ? jsonResponse(204) : jsonResponse(200, { data: {} }),
  );
  const client = createJudgeClient(() => null, fake);

  await client.setSubmissionUrl("bbbbbbbbbbbbbbbbbbbb", 3, {
    submission_url: "https://judge.example/submissions/42",
  });
  assert.equal(
    calls[0].url,
    "/api/v1/libraries/bbbbbbbbbbbbbbbbbbbb/versions/3/submission-url",
  );
  assert.equal(calls[0].init.method, "PUT");
  const body = JSON.parse(calls[0].init.body);
  assert.deepEqual(body, {
    submission_url: "https://judge.example/submissions/42",
  });

  const cleared = await client.clearSubmissionUrl("bbbbbbbbbbbbbbbbbbbb", 3);
  assert.equal(cleared, undefined);
  assert.equal(
    calls[1].url,
    "/api/v1/libraries/bbbbbbbbbbbbbbbbbbbb/versions/3/submission-url",
  );
  assert.equal(calls[1].init.method, "DELETE");
});

test("createJudgeClient keeps the category/library/version contract", async () => {
  const { calls, fake } = recorder(jsonResponse(200, { data: {} }));
  const client = createJudgeClient(() => null, fake);

  await client.createLibrary({
    category: "グラフ",
    name: "UnionFind",
    description: "",
    visibility: "private",
  });
  assert.equal(calls[0].url, "/api/v1/me/libraries");
  assert.equal(calls[0].init.method, "POST");
  assert.deepEqual(JSON.parse(calls[0].init.body), {
    category: "グラフ",
    name: "UnionFind",
    description: "",
    visibility: "private",
  });

  await client.createVersion("bbbbbbbbbbbbbbbbbbbb", "def add(): pass\n");
  assert.equal(calls[1].url, "/api/v1/libraries/bbbbbbbbbbbbbbbbbbbb/versions");
  assert.deepEqual(JSON.parse(calls[1].init.body), {
    source_code: "def add(): pass\n",
  });

  await client.getCategory("a b");
  assert.equal(calls[2].url, "/api/v1/categories/a%20b");
  await client.listVersions("bbbbbbbbbbbbbbbbbbbb");
  assert.equal(calls[3].url, "/api/v1/libraries/bbbbbbbbbbbbbbbbbbbb/versions?limit=100");
  await client.listVersions("bbbbbbbbbbbbbbbbbbbb", 1);
  assert.equal(calls[4].url, "/api/v1/libraries/bbbbbbbbbbbbbbbbbbbb/versions?limit=1");
});

test("createJudgeClient builds the profile and category endpoints", async () => {
  const { calls, fake } = recorder((url, init) =>
    init.method === "DELETE" ? jsonResponse(204) : jsonResponse(200, { data: {} }),
  );
  const client = createJudgeClient(() => null, fake);

  await client.createProfile({ handle: "alice" });
  await client.getUser("alice");
  await client.listMyCategories();
  await client.listCategories("alice");
  await client.updateCategory("aaaaaaaaaaaaaaaaaaaa", { description: "trees" });
  await client.updateLibrary("bbbbbbbbbbbbbbbbbbbb", { category: "数学" });
  assert.deepEqual(
    calls.map((call) => `${call.init.method ?? "GET"} ${call.url}`),
    [
      "POST /api/v1/me/profile",
      "GET /api/v1/users/alice",
      "GET /api/v1/me/categories",
      "GET /api/v1/users/alice/categories?limit=100",
      "PATCH /api/v1/categories/aaaaaaaaaaaaaaaaaaaa",
      "PATCH /api/v1/libraries/bbbbbbbbbbbbbbbbbbbb",
    ],
  );
  assert.deepEqual(JSON.parse(calls[0].init.body), { handle: "alice" });
});

test("createJudgeClient builds the profile page list URLs", async () => {
  const { calls, fake } = recorder(jsonResponse(200, { data: [] }));
  const client = createJudgeClient(() => null, fake);

  await client.listUserLibraries("alice", { limit: 6 });
  await client.listUserLibraries("alice", { limit: 21, offset: 20, category: "aaaaaaaaaaaaaaaaaaaa" });
  await client.listUserProblems("a-b", { limit: 21, offset: 0 });
  await client.getUserActivity("alice");
  assert.deepEqual(
    calls.map((call) => call.url),
    [
      "/api/v1/users/alice/libraries?limit=6",
      "/api/v1/users/alice/libraries?limit=21&offset=20&category=aaaaaaaaaaaaaaaaaaaa",
      "/api/v1/users/a-b/problems?limit=21",
      "/api/v1/users/alice/activity",
    ],
  );
});

test("createJudgeClient patches the profile links as JSON", async () => {
  const { calls, fake } = recorder(jsonResponse(200, { data: {} }));
  const client = createJudgeClient(() => null, fake);

  await client.updateProfileLinks({ github: "octo", x: null });
  assert.equal(calls[0].url, "/api/v1/me/profile");
  assert.equal(calls[0].init.method, "PATCH");
  assert.deepEqual(JSON.parse(calls[0].init.body), { github: "octo", x: null });
});

test("createJudgeClient sends an avatar as the raw request body", async () => {
  const { calls, fake } = recorder((url, init) =>
    init.method === "DELETE" ? jsonResponse(204) : jsonResponse(200, { data: {} }),
  );
  const client = createJudgeClient(() => null, fake);
  const file = new Blob([new Uint8Array([0x89, 0x50, 0x4e, 0x47])], { type: "image/png" });

  await client.uploadAvatar(file);
  await client.deleteAvatar();
  assert.deepEqual(
    calls.map((call) => `${call.init.method ?? "GET"} ${call.url}`),
    ["PUT /api/v1/me/avatar", "DELETE /api/v1/me/avatar"],
  );
  assert.equal(calls[0].init.body, file);
  // The browser derives Content-Type from the Blob; JSON must not be forced.
  assert.equal(calls[0].init.headers["Content-Type"], undefined);
});

test("createJudgeClient uses the dev-header provider on every request", async () => {
  const { calls, fake } = recorder(jsonResponse(200, { data: {} }));
  const client = createJudgeClient(
    () => ({ "X-User-ID": "dev-user", "X-User-Role": "author" }),
    fake,
  );
  await client.getMe();
  assert.equal(calls[0].init.headers["X-User-ID"], "dev-user");
  assert.equal(calls[0].init.headers["X-User-Role"], "author");
});

test("client logout is a POST to the same-origin /auth/logout", async () => {
  const { calls, fake } = recorder({ status: 204, ok: true, text: async () => "" });
  const client = createJudgeClient(() => null, fake);
  const result = await client.logout();
  assert.equal(result, undefined);
  assert.equal(calls[0].url, "/api/v1/auth/logout");
  assert.equal(calls[0].init.method, "POST");
  assert.equal(calls[0].init.credentials, "same-origin");
});

test("withSignal forwards an AbortSignal so in-flight fetches can be cancelled", async () => {
  const { calls, fake } = recorder(jsonResponse(200, { data: {} }));
  const controller = new AbortController();
  const client = createJudgeClient(() => null, fake).withSignal(controller.signal);
  await client.getLibrary("bbbbbbbbbbbbbbbbbbbb");
  assert.equal(calls[0].init.signal, controller.signal);
  assert.equal(calls[0].init.credentials, "same-origin");
  // A client without a signal does not attach one.
  const plain = createJudgeClient(() => null, fake);
  await plain.getLibrary("bbbbbbbbbbbbbbbbbbbb");
  assert.equal(calls[1].init.signal, undefined);
});

