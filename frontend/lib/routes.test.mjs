import { test } from "node:test";
import assert from "node:assert/strict";
import {
  libraryCodeEditPath,
  libraryEditPath,
  libraryPath,
  categoryPath,
  categoryEditPath,
  newLibraryPath,
  parseIdSegment,
  parseSearchString,
  parseUserPage,
  parseUserTab,
  problemPath,
  signupNextPath,
  submissionPath,
  submissionUrlEditPath,
  userPath,
  userTabPath,
} from "./routes.ts";

const ns = "aaaaaaaaaaaaaaaaaaaa";
const lib = "bbbbbbbbbbbbbbbbbbbb";

test("pages nest under /users/{handle} and find resources by id", () => {
  assert.equal(userPath("alice"), "/users/alice");
  assert.equal(categoryPath("alice", ns), `/users/alice/categories/${ns}`);
  assert.equal(libraryPath("alice", lib), `/users/alice/libraries/${lib}`);
  assert.equal(userPath("a/b"), "/users/a%2Fb");
});

test("edit pages live beside the read-only pages", () => {
  assert.equal(libraryEditPath("alice", lib), `/users/alice/libraries/${lib}/edit`);
  assert.equal(libraryCodeEditPath("alice", lib), `/users/alice/libraries/${lib}/code/edit`);
  assert.equal(submissionUrlEditPath("alice", lib), `/users/alice/libraries/${lib}/submission-url/edit`);
});

test("category editing and library creation take the category id", () => {
  assert.equal(categoryEditPath("alice", ns), `/users/alice/categories/${ns}/edit`);
  assert.equal(newLibraryPath(), "/libraries/new");
  assert.equal(newLibraryPath(ns), `/libraries/new?category=${ns}`);
});

test("problems and submissions are found by their numeric id", () => {
  assert.equal(problemPath(3), "/problems/3");
  assert.equal(problemPath(3, "submit"), "/problems/3?tab=submit");
  assert.equal(submissionPath(10), "/submissions/10");
});

test("only a positive integer segment names a problem or submission", () => {
  assert.equal(parseIdSegment("42"), 42);
  for (const segment of ["0", "-1", "01", "1.5", "abc", "", "1e3", "12345678901234567"]) {
    assert.equal(parseIdSegment(segment), null, segment);
  }
});

test("sign-up continues only to the OAuth consent page", () => {
  assert.equal(
    signupNextPath("?next=" + encodeURIComponent("/oauth/authorize?client_id=a&state=b")),
    "/oauth/authorize?client_id=a&state=b",
  );
  assert.equal(signupNextPath(""), null);
  assert.equal(signupNextPath("?next=" + encodeURIComponent("https://evil.example/oauth/authorize?")), null);
  assert.equal(signupNextPath("?next=" + encodeURIComponent("//evil.example/oauth/authorize?")), null);
});

test("userTabPath keeps defaults out of the URL", () => {
  assert.equal(userTabPath("alice"), "/users/alice");
  assert.equal(userTabPath("alice", { tab: "overview", page: 3, category: ns }), "/users/alice");
  assert.equal(userTabPath("alice", { tab: "problems" }), "/users/alice?tab=problems");
  assert.equal(userTabPath("alice", { tab: "problems", page: 2 }), "/users/alice?tab=problems&page=2");
  assert.equal(userTabPath("alice", { tab: "problems", category: ns }), "/users/alice?tab=problems");
  assert.equal(
    userTabPath("alice", { tab: "libraries", category: ns, page: 2 }),
    `/users/alice?tab=libraries&category=${ns}&page=2`,
  );
  assert.equal(userTabPath("alice", { tab: "libraries", category: "a&b" }), "/users/alice?tab=libraries&category=a%26b");
});

test("parseUserTab falls back to Overview", () => {
  assert.equal(parseUserTab("libraries"), "libraries");
  assert.equal(parseUserTab("problems"), "problems");
  for (const value of [undefined, "", "xyz", "Libraries", ["libraries", "problems"]]) {
    assert.equal(parseUserTab(value), "overview");
  }
});

test("parseUserPage reads positive integers only", () => {
  assert.equal(parseUserPage("2"), 2);
  for (const value of [undefined, "", "0", "-1", "1.5", "02", "abc", ["2"]]) {
    assert.equal(parseUserPage(value), 1);
  }
  // Far past the end is still a page (an empty one), never an API error.
  assert.equal(parseUserPage("99999999999"), Math.floor((2 ** 31 - 1) / 20) + 1);
});

test("parseSearchString takes one non-empty value", () => {
  assert.equal(parseSearchString(ns), ns);
  assert.equal(parseSearchString(""), null);
  assert.equal(parseSearchString(undefined), null);
  assert.equal(parseSearchString([ns, ns]), null);
});
