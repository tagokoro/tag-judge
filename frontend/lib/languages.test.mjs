import { test } from "node:test";
import assert from "node:assert/strict";
import { isSubmissionLanguage, languageLabel } from "./languages.ts";

test("python, rust and cpp are the submission languages", () => {
  assert.equal(isSubmissionLanguage("python"), true);
  assert.equal(isSubmissionLanguage("rust"), true);
  assert.equal(isSubmissionLanguage("cpp"), true);
  assert.equal(isSubmissionLanguage("ruby"), false);
  assert.equal(isSubmissionLanguage(null), false);
});

test("languageLabel names known languages and keeps unknown ids", () => {
  assert.equal(languageLabel("python"), "Python");
  assert.equal(languageLabel("rust"), "Rust");
  assert.equal(languageLabel("cpp"), "C++");
  assert.equal(languageLabel("cobol"), "cobol");
});
