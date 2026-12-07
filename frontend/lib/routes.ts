// Page URL builders. User pages live under /users/ so a handle can never
// collide with an app route such as /me or with the /api rewrite. Categories
// and libraries are found by their random id, under their owner's handle
// (like Qiita's /{user}/items/{id}); a library's URL does not name its
// category, so moving it keeps the URL. Each segment is percent-encoded.

export const HOME_PATH = "/";
export const ME_PATH = "/me";
export const PROBLEMS_PATH = "/problems";
export const SUBMISSIONS_PATH = "/submissions";
export const MY_PROBLEMS_PATH = "/me/problems";
export const MY_SUBMISSIONS_PATH = "/me/submissions";
/** Where a signed-in user without a handle registers one. */
export const SIGNUP_PATH = "/signup";
export const SETTINGS_PROFILE_PATH = "/settings/profile";
export const MCP_GUIDE_PATH = "/connect";

/** The problem page; `submit` opens its submission tab. */
export function problemPath(problemId: number, tab?: "submit"): string {
  return tab ? `${PROBLEMS_PATH}/${problemId}?tab=${tab}` : `${PROBLEMS_PATH}/${problemId}`;
}

export function submissionPath(submissionId: number): string {
  return `${SUBMISSIONS_PATH}/${submissionId}`;
}

/** Creates a library; with a category id, the form starts in that category. */
export function newLibraryPath(categoryId?: string): string {
  return categoryId ? `/libraries/new?category=${encodeURIComponent(categoryId)}` : "/libraries/new";
}

export function userPath(handle: string): string {
  return `/users/${encodeURIComponent(handle)}`;
}

/** The tabs of a user's profile page, Overview first. */
export const USER_TABS = ["overview", "libraries", "problems"] as const;
export type UserTab = (typeof USER_TABS)[number];

/** Rows per page on the Libraries and Problems tabs. */
export const USER_PAGE_SIZE = 20;
/** Rows the Overview tab's cards show. */
export const OVERVIEW_LIBRARIES = 6;
export const OVERVIEW_PROBLEMS = 5;
// The API takes offsets up to 2^31 - 1; later pages are simply empty.
const MAX_USER_PAGE = Math.floor((2 ** 31 - 1) / USER_PAGE_SIZE) + 1;

/**
 * A tab of the profile page. Defaults stay out of the URL: Overview has no
 * `tab`, page 1 no `page`, and only the Libraries tab takes a category.
 */
export function userTabPath(
  handle: string,
  { tab = "overview", category, page = 1 }: { tab?: UserTab; category?: string | null; page?: number } = {},
): string {
  const query = new URLSearchParams();
  if (tab !== "overview") {
    query.set("tab", tab);
  }
  if (tab === "libraries" && category) {
    query.set("category", category);
  }
  if (tab !== "overview" && page > 1) {
    query.set("page", String(page));
  }
  const search = query.toString();
  return search ? `${userPath(handle)}?${search}` : userPath(handle);
}

type SearchValue = string | string[] | undefined;

/** The profile tab a `?tab=` names; anything unexpected is Overview, never a 404. */
export function parseUserTab(value: SearchValue): UserTab {
  return USER_TABS.find((tab) => tab === value) ?? "overview";
}

/** The page a `?page=` names; anything but a positive integer is page 1. */
export function parseUserPage(value: SearchValue): number {
  if (typeof value !== "string" || !/^[1-9]\d{0,15}$/.test(value)) {
    return 1;
  }
  return Math.min(Number(value), MAX_USER_PAGE);
}

/** A single `?category=` value, or null. */
export function parseSearchString(value: SearchValue): string | null {
  return typeof value === "string" && value !== "" ? value : null;
}

export function categoryPath(handle: string, categoryId: string): string {
  return `${userPath(handle)}/categories/${encodeURIComponent(categoryId)}`;
}

/** Renames or describes a category. Categories are otherwise kept by their libraries. */
export function categoryEditPath(handle: string, categoryId: string): string {
  return `${categoryPath(handle, categoryId)}/edit`;
}

export function libraryPath(handle: string, libraryId: string): string {
  return `${userPath(handle)}/libraries/${encodeURIComponent(libraryId)}`;
}

// Edit pages are separate from the read-only pages, even for the owner.
export function libraryEditPath(handle: string, libraryId: string): string {
  return `${libraryPath(handle, libraryId)}/edit`;
}

/** Replaces the library's code. The server keeps each upload, but pages show only the latest. */
export function libraryCodeEditPath(handle: string, libraryId: string): string {
  return `${libraryPath(handle, libraryId)}/code/edit`;
}

/** Sets or clears the submission URL of the library's latest code. */
export function submissionUrlEditPath(handle: string, libraryId: string): string {
  return `${libraryPath(handle, libraryId)}/submission-url/edit`;
}

/**
 * The positive integer id a /problems/{id} or /submissions/{id} segment names,
 * or null for anything else (which the page answers with 404).
 */
export function parseIdSegment(segment: string): number | null {
  if (!/^[1-9]\d{0,15}$/.test(segment)) {
    return null;
  }
  return Number(segment);
}

/**
 * Where sign-up continues once the handle exists: the OAuth consent page an
 * MCP client such as Claude sent the user to, or null for the usual page.
 * Only that page is accepted, so `?next=` cannot send a user elsewhere.
 */
export function signupNextPath(search: string): string | null {
  const next = new URLSearchParams(search).get("next");
  return next?.startsWith("/oauth/authorize?") ? next : null;
}
