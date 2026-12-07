// Links from a profile to the user's accounts on other services. Pure, with
// type-only imports, so node:test can load it directly.

import type { ExternalLink, ExternalService, UpdateLinksInput } from "./types";

export interface ServiceInfo {
  service: ExternalService;
  label: string;
  /** The URL before the username, shown in front of the settings input. */
  prefix: string;
  rule: string;
}

/** The services in the order profiles show them. */
export const SERVICES: readonly ServiceInfo[] = [
  { service: "atcoder", label: "AtCoder", prefix: "https://atcoder.jp/users/", rule: "3〜16 文字の英数字と _" },
  { service: "x", label: "X", prefix: "https://x.com/", rule: "1〜15 文字の英数字と _" },
  {
    service: "github",
    label: "GitHub",
    prefix: "https://github.com/",
    rule: "1〜39 文字の英数字とハイフン（先頭・末尾・連続のハイフンは不可）",
  },
];

export type LinkDraft = Record<ExternalService, string>;

/** The saved links as input values, "" where unset. */
export function draftOf(links: ExternalLink[]): LinkDraft {
  const draft: LinkDraft = { atcoder: "", x: "", github: "" };
  for (const link of links) {
    draft[link.service] = link.username;
  }
  return draft;
}

/**
 * The PATCH body for what changed between the saved links and the draft:
 * only changed services, with null for one that was cleared. Surrounding
 * spaces and a leading "@" are the server's to drop, so a change of those
 * alone still counts.
 */
export function linksPatch(saved: LinkDraft, draft: LinkDraft): UpdateLinksInput {
  const patch: UpdateLinksInput = {};
  for (const { service } of SERVICES) {
    if (draft[service] !== saved[service]) {
      patch[service] = draft[service].trim() === "" ? null : draft[service];
    }
  }
  return patch;
}

/** The service an INVALID_*_USERNAME error code names, or null. */
export function serviceOfError(code: string): ExternalService | null {
  const match = /^INVALID_(ATCODER|X|GITHUB)_USERNAME$/.exec(code);
  return match ? (match[1].toLowerCase() as ExternalService) : null;
}
