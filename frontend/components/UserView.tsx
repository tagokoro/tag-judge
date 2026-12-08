"use client";

import Link from "next/link";
import { useAuth } from "./AuthProvider";
import { LibraryList, ProblemList } from "./lists";
import { useResource } from "./useResource";
import { Avatar, Card, EditLink, LoadState } from "./ui";
import {
  newLibraryPath,
  OVERVIEW_LIBRARIES,
  OVERVIEW_PROBLEMS,
  SETTINGS_PROFILE_PATH,
  USER_PAGE_SIZE,
  userTabPath,
  type UserTab,
} from "@/lib/routes";
import { SERVICES } from "@/lib/profileLinks";
import { isOwner } from "@/lib/session";
import type { Category, ExternalLink, Library, Problem, UserActivity, UserPage } from "@/lib/types";
import { ActivityHeatmap } from "./ActivityHeatmap";

const NO_LIBRARIES = "まだライブラリがありません。";
const NO_PROBLEMS = "まだ問題がありません。";

/** The open tab's data, as a Server Component fetched it with the visitor's cookies. */
export type UserTabData =
  | { tab: "overview"; activity: UserActivity; libraries: Library[]; problems: Problem[] }
  | { tab: "libraries"; categories: Category[]; libraries: Library[] }
  | { tab: "problems"; problems: Problem[] };

export interface UserViewState {
  tab: UserTab;
  category: string | null;
  page: number;
}

/**
 * The user page body: the profile, its tabs, and the open tab. The owner sees
 * their private libraries and problems too; everyone else sees public ones.
 * `initial` is what the server fetched with the visitor's cookies; a
 * dev-header owner, whom the server cannot see, loads everything again.
 */
export function UserView({
  profile: initialProfile,
  view,
  initial,
}: {
  profile: UserPage;
  view: UserViewState;
  initial: UserTabData | null;
}) {
  const { actor } = useAuth();
  const { handle } = initialProfile;
  const owner = isOwner(actor, handle);
  // The counts depend on who is looking, so they reload with the actor.
  const loaded = useResource(`user:${handle}`, (api) => api.getUser(handle), { data: initialProfile });
  const profile = loaded.data ?? initialProfile;
  const seed = initial?.tab === view.tab ? initial : null;

  return (
    <div className="page page-card">
      <section className="section profile-head">
        <Avatar name={profile.handle} src={profile.avatar_url} large />
        <div className="profile-name">
          <h1>@{profile.handle}</h1>
          <ExternalLinks links={profile.external_links} />
        </div>
        {owner ? (
          <div className="page-actions">
            <EditLink href={SETTINGS_PROFILE_PATH} what="プロフィール" />
          </div>
        ) : null}
      </section>

      <UserTabs handle={handle} current={view.tab} profile={profile} />

      {view.tab === "libraries" ? (
        <LibrariesTab
          handle={handle}
          owner={owner}
          category={view.category}
          page={view.page}
          initial={seed?.tab === "libraries" ? seed : null}
        />
      ) : view.tab === "problems" ? (
        <ProblemsTab handle={handle} owner={owner} page={view.page} initial={seed?.tab === "problems" ? seed : null} />
      ) : (
        <OverviewTab handle={handle} owner={owner} initial={seed?.tab === "overview" ? seed : null} />
      )}
    </div>
  );
}

/**
 * The tabs are links that change `?tab=`, so each tab has its own URL. No
 * role="tablist": that would promise arrow-key navigation these links do not
 * have.
 */
function UserTabs({ handle, current, profile }: { handle: string; current: UserTab; profile: UserPage }) {
  const tabs: { tab: UserTab; label: string; count?: number }[] = [
    { tab: "overview", label: "Overview" },
    { tab: "libraries", label: "Libraries", count: profile.library_count },
    { tab: "problems", label: "Problems", count: profile.problem_count },
  ];
  return (
    <nav className="profile-tabs" aria-label={`@${handle} のページ`}>
      {tabs.map(({ tab, label, count }) => (
        <Link key={tab} href={userTabPath(handle, { tab })} aria-current={tab === current ? "page" : undefined}>
          {label}
          {count === undefined ? null : <span className="tab-count">{count}</span>}
        </Link>
      ))}
    </nav>
  );
}

/** The latest libraries and problems, each with a link to its tab. */
function OverviewTab({
  handle,
  owner,
  initial,
}: {
  handle: string;
  owner: boolean;
  initial: Extract<UserTabData, { tab: "overview" }> | null;
}) {
  const activity = useResource(
    `user:${handle}:activity`,
    (api) => api.getUserActivity(handle),
    initial ? { data: initial.activity } : undefined,
  );
  const libraries = useResource(
    `user:${handle}:overview:libraries`,
    (api) => api.listUserLibraries(handle, { limit: OVERVIEW_LIBRARIES }),
    initial ? { data: initial.libraries } : undefined,
  );
  const problems = useResource(
    `user:${handle}:overview:problems`,
    (api) => api.listUserProblems(handle, { limit: OVERVIEW_PROBLEMS }),
    initial ? { data: initial.problems } : undefined,
  );

  return (
    <>
      <Card title="Activity">
        {activity.data ? (
          <ActivityHeatmap activity={activity.data} />
        ) : (
          <LoadState loading={activity.loading} error={activity.error} notFound="" />
        )}
      </Card>
      <Card title="Libraries" action={libraries.data?.length ? <SeeAll href={userTabPath(handle, { tab: "libraries" })} /> : null}>
        {libraries.data ? (
          libraries.data.length === 0 ? (
            <p className="empty">{NO_LIBRARIES}</p>
          ) : (
            <LibraryList libraries={libraries.data} showVisibility={owner} />
          )
        ) : (
          <LoadState loading={libraries.loading} error={libraries.error} notFound="" />
        )}
      </Card>
      <Card title="Problems" action={problems.data?.length ? <SeeAll href={userTabPath(handle, { tab: "problems" })} /> : null}>
        {problems.data ? (
          problems.data.length === 0 ? (
            <p className="empty">{NO_PROBLEMS}</p>
          ) : (
            <ProblemList problems={problems.data} showVisibility={owner} />
          )
        ) : (
          <LoadState loading={problems.loading} error={problems.error} notFound="" />
        )}
      </Card>
    </>
  );
}

/** Every library, newest update first, optionally in one category. */
function LibrariesTab({
  handle,
  owner,
  category,
  page,
  initial,
}: {
  handle: string;
  owner: boolean;
  category: string | null;
  page: number;
  initial: Extract<UserTabData, { tab: "libraries" }> | null;
}) {
  const categories = useResource(
    `user:${handle}:categories`,
    (api) => api.listCategories(handle),
    initial ? { data: initial.categories } : undefined,
  );
  const libraries = useResource(
    `user:${handle}:libraries:${category ?? ""}:${page}`,
    (api) => api.listUserLibraries(handle, { ...pageOf(page), category }),
    initial ? { data: initial.libraries } : undefined,
  );

  return (
    <Card
      title="Libraries"
      action={
        owner ? (
          <Link className="btn btn-primary" href={newLibraryPath(category ?? undefined)}>
            Library を作成
          </Link>
        ) : null
      }
    >
      {categories.data && categories.data.length > 0 ? (
        <nav className="filter-row" aria-label="カテゴリで絞り込む">
          <Link href={userTabPath(handle, { tab: "libraries" })} aria-current={category === null ? "page" : undefined}>
            すべて
          </Link>
          {categories.data.map((item) => (
            <Link
              key={item.id}
              href={userTabPath(handle, { tab: "libraries", category: item.id })}
              aria-current={item.id === category ? "page" : undefined}
            >
              {item.name}
            </Link>
          ))}
        </nav>
      ) : null}
      {libraries.data ? (
        libraries.data.length === 0 ? (
          <p className="empty">{NO_LIBRARIES}</p>
        ) : (
          <>
            <LibraryList libraries={libraries.data.slice(0, USER_PAGE_SIZE)} showVisibility={owner} />
            <Pager
              page={page}
              hasNext={libraries.data.length > USER_PAGE_SIZE}
              href={(target) => userTabPath(handle, { tab: "libraries", category, page: target })}
            />
          </>
        )
      ) : (
        <LoadState loading={libraries.loading} error={libraries.error} notFound="" />
      )}
    </Card>
  );
}

/** Every problem the user created, newest update first. */
function ProblemsTab({
  handle,
  owner,
  page,
  initial,
}: {
  handle: string;
  owner: boolean;
  page: number;
  initial: Extract<UserTabData, { tab: "problems" }> | null;
}) {
  const problems = useResource(
    `user:${handle}:problems:${page}`,
    (api) => api.listUserProblems(handle, pageOf(page)),
    initial ? { data: initial.problems } : undefined,
  );

  return (
    <Card title="Problems">
      {problems.data ? (
        problems.data.length === 0 ? (
          <p className="empty">{NO_PROBLEMS}</p>
        ) : (
          <>
            <ProblemList problems={problems.data.slice(0, USER_PAGE_SIZE)} showVisibility={owner} />
            <Pager
              page={page}
              hasNext={problems.data.length > USER_PAGE_SIZE}
              href={(target) => userTabPath(handle, { tab: "problems", page: target })}
            />
          </>
        )
      ) : (
        <LoadState loading={problems.loading} error={problems.error} notFound="" />
      )}
    </Card>
  );
}

/** One page of rows plus one more, which tells whether a next page exists. */
function pageOf(page: number) {
  return { limit: USER_PAGE_SIZE + 1, offset: (page - 1) * USER_PAGE_SIZE };
}

function Pager({ page, hasNext, href }: { page: number; hasNext: boolean; href: (page: number) => string }) {
  if (page === 1 && !hasNext) {
    return null;
  }
  return (
    <nav className="pager" aria-label="ページ送り">
      {page > 1 ? <Link href={href(page - 1)}>← 前へ</Link> : <span />}
      <span className="muted">{page} ページ目</span>
      {hasNext ? <Link href={href(page + 1)}>次へ →</Link> : <span />}
    </nav>
  );
}

/**
 * The user's accounts on other services. They leave the site, so they open
 * in a new tab and pass on no referrer or ranking.
 */
function ExternalLinks({ links }: { links: ExternalLink[] }) {
  if (links.length === 0) {
    return null;
  }
  return (
    <ul className="external-links">
      {links.map((link) => (
        <li key={link.service}>
          <a href={link.url} target="_blank" rel="noopener noreferrer nofollow" title={`${labelOf(link.service)}: ${link.username}`}>
            {labelOf(link.service)}
            <span aria-hidden="true"> ↗</span>
            <span className="visually-hidden">（新しいタブで開きます）</span>
          </a>
        </li>
      ))}
    </ul>
  );
}

function labelOf(service: ExternalLink["service"]): string {
  return SERVICES.find((info) => info.service === service)?.label ?? service;
}

function SeeAll({ href }: { href: string }) {
  return (
    <Link className="see-all" href={href}>
      すべて見る →
    </Link>
  );
}
