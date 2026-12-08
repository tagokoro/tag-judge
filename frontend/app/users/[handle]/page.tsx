import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { UserView, type UserTabData } from "@/components/UserView";
import {
  OVERVIEW_LIBRARIES,
  OVERVIEW_PROBLEMS,
  parseSearchString,
  parseUserPage,
  parseUserTab,
  USER_PAGE_SIZE,
} from "@/lib/routes";
import { getUser, orNull, serverClient } from "@/lib/serverApi";

type Params = Promise<{ handle: string }>;
type SearchParams = Promise<{ [key: string]: string | string[] | undefined }>;

export async function generateMetadata({ params }: { params: Params }): Promise<Metadata> {
  const profile = await getUser((await params).handle);
  return { title: profile ? `@${profile.handle}` : "ユーザーが見つかりません" };
}

/**
 * The profile page: the profile, then the Overview, Libraries, or Problems
 * tab that `?tab=` names. Only the open tab's data is fetched. A bad `tab` or
 * `page` shows Overview or page 1, never a 404.
 */
export default async function UserPage({ params, searchParams }: { params: Params; searchParams: SearchParams }) {
  const { handle } = await params;
  const query = await searchParams;
  const view = {
    tab: parseUserTab(query.tab),
    category: parseSearchString(query.category),
    page: parseUserPage(query.page),
  };

  const [profile, initial] = await Promise.all([getUser(handle), loadTab(handle, view)]);
  if (!profile) {
    notFound();
  }

  return <UserView profile={profile} view={view} initial={initial} />;
}

/** The open tab's data as the visitor sees it, or null when the user is missing. */
async function loadTab(handle: string, view: { tab: string; category: string | null; page: number }): Promise<UserTabData | null> {
  const api = await serverClient();
  // One row past the page tells whether a next page exists.
  const paging = { limit: USER_PAGE_SIZE + 1, offset: (view.page - 1) * USER_PAGE_SIZE };
  switch (view.tab) {
    case "libraries": {
      const [categories, libraries] = await Promise.all([
        orNull(api.listCategories(handle)),
        orNull(api.listUserLibraries(handle, { ...paging, category: view.category })),
      ]);
      return categories && libraries ? { tab: "libraries", categories, libraries } : null;
    }
    case "problems": {
      const problems = await orNull(api.listUserProblems(handle, paging));
      return problems ? { tab: "problems", problems } : null;
    }
    default: {
      const [activity, libraries, problems] = await Promise.all([
        orNull(api.getUserActivity(handle)),
        orNull(api.listUserLibraries(handle, { limit: OVERVIEW_LIBRARIES })),
        orNull(api.listUserProblems(handle, { limit: OVERVIEW_PROBLEMS })),
      ]);
      return activity && libraries && problems ? { tab: "overview", activity, libraries, problems } : null;
    }
  }
}
