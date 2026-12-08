// Types mirroring backend/docs/openapi.yaml. This module is type-only: it is imported with
// `import type` everywhere and never loaded at runtime, which also keeps the
// Node test runner happy.

import type { SubmissionLanguage } from "./languages";

export type Visibility = "public" | "private";
export type Role = "user" | "author" | "admin";

export interface Me {
  user_id: string;
  role: Role;
  /** The user's only name. Null until they register at /signup. */
  handle: string | null;
  /** Where the uploaded picture is served from. Null shows the handle's first letter. */
  avatar_url: string | null;
}

export type ExternalService = "atcoder" | "x" | "github";

/** A link the user set. The server builds `url` from the validated username. */
export interface ExternalLink {
  service: ExternalService;
  username: string;
  url: string;
}

/** A user's public profile. */
export interface UserProfile {
  handle: string;
  avatar_url: string | null;
  /** Only the links that are set, AtCoder → X → GitHub. */
  external_links: ExternalLink[];
}

/**
 * PATCH /me/profile. A service left out keeps its link; null or "" removes
 * it; a username replaces it.
 */
export type UpdateLinksInput = Partial<Record<ExternalService, string | null>>;

/** One day of a user's activity; days without any are left out. */
export interface ActivityDay {
  /** YYYY-MM-DD in Japan time. */
  date: string;
  /** Code uploaded to the user's libraries. */
  libraries: number;
  /** Problems the user created. */
  problems: number;
  /** Problems the user got accepted, each at most once a day. */
  acs: number;
}

/** GET /users/{handle}/activity: the past year, as the caller may see it. */
export interface UserActivity {
  /** The Sunday the heatmap starts on. */
  from: string;
  /** Today in Japan. */
  to: string;
  days: ActivityDay[];
}

/** GET /users/{handle}: the profile and its page's tab counts, as the caller sees them. */
export interface UserPage extends UserProfile {
  library_count: number;
  problem_count: number;
}

export interface UserListOptions {
  limit: number;
  offset?: number;
}

export interface CreateProfileInput {
  handle: string;
}

export interface DevHeaders {
  "X-User-ID": string;
  "X-User-Role": string;
}

/**
 * Categories and libraries are found by `id`: 20 random hex characters the
 * server assigns. A category is created with the first library filed under its
 * name and removed when its last library moves out.
 */
export interface Category {
  id: string;
  /** The owner's handle. */
  owner: string;
  /** Free text, unique per owner. */
  name: string;
  description: string;
  created_at: string;
  updated_at: string;
}

export interface UpdateCategoryInput {
  name?: string;
  description?: string;
}

export interface Library {
  id: string;
  /** The owner's handle. */
  owner: string;
  category: { id: string; name: string };
  /** Free text; may repeat. */
  name: string;
  description: string;
  visibility: Visibility;
  created_at: string;
  updated_at: string;
}

export interface CreateLibraryInput {
  /** The category's name: the caller's category by that name, created when missing. */
  category: string;
  name: string;
  description: string;
  visibility: Visibility;
}

export interface UpdateLibraryInput {
  name?: string;
  description?: string;
  visibility?: Visibility;
  /** Moves the library to the owner's category by that name, created when missing. */
  category?: string;
}

/**
 * submission_url is the owner's self-declared "related submission" URL (null
 * when unset). It is never fetched, parsed for content, or judged: authenticity
 * of the submitter, verdict, or library version used is NOT guaranteed.
 */
export interface LibraryVersion {
  id: string;
  version_number: number;
  source_code: string;
  content_sha256: string;
  byte_size: number;
  created_at: string;
  submission_url: string | null;
  submission_url_updated_at: string | null;
}

export interface LibraryVersionSummary {
  id: string;
  version_number: number;
  content_sha256: string;
  byte_size: number;
  created_at: string;
  submission_url: string | null;
  submission_url_updated_at: string | null;
}

// The existing judge Problems API (GET /problems).
export interface Problem {
  id: number;
  title: string;
  statement: string;
  time_limit_ms: number;
  memory_limit_kb: number;
  visibility: string;
  /** The creator's handle, or null when they have none. */
  created_by: string | null;
  created_at: string;
  updated_at: string;
}

export interface ProblemSample {
  input: string;
  output: string;
}

/** One problem with its sample cases (GET /problems/{id}); lists carry no samples. */
export interface ProblemDetail extends Problem {
  samples: ProblemSample[];
}

export type SubmissionStatus = "pending" | "running" | "ac" | "wa" | "tle" | "mle" | "re" | "ce" | "ie";

/** The signed-in user's own submission (GET /submissions). */
export interface Submission {
  id: number;
  user_id: string;
  problem_id: number;
  language: string;
  status: SubmissionStatus;
  score: number;
  created_at: string;
  judged_at: string | null;
}

export interface SubmissionCaseResult {
  test_case_id: number;
  status: SubmissionStatus;
  execution_time_ms: number | null;
  memory_kb: number | null;
}

/**
 * One submission with its source and case results (GET /submissions/{id}).
 * Anyone may read a public one, so it names the submitter by handle only.
 */
export interface SubmissionDetail {
  id: number;
  problem_id: number;
  problem_title: string;
  /** The submitter's handle, or null when they have none. */
  submitter: string | null;
  language: string;
  source_code: string;
  status: SubmissionStatus;
  score: number;
  /** Fixed when accepted: true when the problem was public then. */
  is_public: boolean;
  created_at: string;
  judged_at: string | null;
  /** Empty while pending or running. */
  case_results: SubmissionCaseResult[];
  /** Compiler output when the status is ce, otherwise null. */
  compile_error: string | null;
}

export interface CreateSubmissionInput {
  language: SubmissionLanguage;
  source_code: string;
}

/** A submission to a public problem, as anyone may see it (no source, no user id). */
export interface PublicSubmission {
  id: number;
  problem_id: number;
  problem_title: string;
  language: string;
  status: SubmissionStatus;
  score: number;
  created_at: string;
  judged_at: string | null;
  /** The submitter's handle, or null when they have none. */
  submitter: string | null;
}

/** PUT body for setting a version's submission URL: one absolute HTTP(S) URL. */
export interface SetSubmissionUrlInput {
  submission_url: string;
}
