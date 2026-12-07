import { test } from "node:test";
import assert from "node:assert/strict";
import { draftOf, linksPatch, serviceOfError, SERVICES } from "./profileLinks.ts";

test("SERVICES are in the profile's order", () => {
  assert.deepEqual(
    SERVICES.map((info) => info.service),
    ["atcoder", "x", "github"],
  );
});

test("draftOf fills unset services with empty strings", () => {
  assert.deepEqual(draftOf([{ service: "github", username: "octo", url: "https://github.com/octo" }]), {
    atcoder: "",
    x: "",
    github: "octo",
  });
});

test("linksPatch sends only what changed, and null for a cleared link", () => {
  const saved = { atcoder: "tourist", x: "jack", github: "" };
  assert.deepEqual(linksPatch(saved, saved), {});
  assert.deepEqual(linksPatch(saved, { atcoder: "tourist", x: "", github: "octo" }), { x: null, github: "octo" });
  assert.deepEqual(linksPatch(saved, { atcoder: "  ", x: "jack", github: "" }), { atcoder: null });
});

test("serviceOfError maps the username error codes", () => {
  assert.equal(serviceOfError("INVALID_ATCODER_USERNAME"), "atcoder");
  assert.equal(serviceOfError("INVALID_X_USERNAME"), "x");
  assert.equal(serviceOfError("INVALID_GITHUB_USERNAME"), "github");
  assert.equal(serviceOfError("INVALID_HANDLE"), null);
});
