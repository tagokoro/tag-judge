// Submission languages. No React and no runtime imports from other local
// modules, so node:test can load this file directly.

export const SUBMISSION_LANGUAGES = [
  { id: "python", label: "Python" },
  { id: "rust", label: "Rust" },
  { id: "cpp", label: "C++" },
] as const;

export type SubmissionLanguage = (typeof SUBMISSION_LANGUAGES)[number]["id"];

export const DEFAULT_LANGUAGE: SubmissionLanguage = "python";

export function isSubmissionLanguage(value: unknown): value is SubmissionLanguage {
  return SUBMISSION_LANGUAGES.some((language) => language.id === value);
}

/** "Rust" for "rust"; an unknown id is shown as is. */
export function languageLabel(id: string): string {
  return SUBMISSION_LANGUAGES.find((language) => language.id === id)?.label ?? id;
}

/** Where the submit form remembers the language last chosen. */
export const LANGUAGE_STORAGE_KEY = "tag-judge:submission-language";
