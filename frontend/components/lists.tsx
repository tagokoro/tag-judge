// Plain markup with no hooks, so Server and Client Components can both use it.

import Link from "next/link";
import { descriptionSummary, formatDateTime, statusLabel, statusTone } from "@/lib/format";
import { languageLabel } from "@/lib/languages";
import { libraryPath, problemPath, submissionPath, userPath } from "@/lib/routes";
import type { Library, Problem } from "@/lib/types";
import { VisibilityBadge } from "./ui";

/**
 * Libraries as rows. `showCategory` adds the owner and category for site-wide
 * lists; `showVisibility` can drop the badge where every row is public.
 */
export function LibraryList({
  libraries,
  showCategory = false,
  showVisibility = true,
}: {
  libraries: Library[];
  showCategory?: boolean;
  showVisibility?: boolean;
}) {
  return (
    <ul className="lib-list">
      {libraries.map((library) => {
        // Rows are links, so the description is a plain-text summary, never rendered Markdown.
        const summary = descriptionSummary(library.description);
        return (
          <li key={library.id}>
            <Link className="lib-row" href={libraryPath(library.owner, library.id)}>
              <span>
                <span className="lib-name">{library.name}</span>
                <span className="lib-slug">
                  {showCategory ? `@${library.owner} / ${library.category.name}` : library.category.name}
                </span>
              </span>
              {showVisibility ? <VisibilityBadge visibility={library.visibility} /> : null}
              {summary ? <span className="lib-desc">{summary}</span> : null}
            </Link>
          </li>
        );
      })}
    </ul>
  );
}

export function ProblemList({ problems, showVisibility = false }: { problems: Problem[]; showVisibility?: boolean }) {
  return (
    <table className="table">
      <thead>
        <tr>
          <th scope="col" className="col-shrink">ID</th>
          <th scope="col">問題</th>
          <th scope="col" className="col-shrink">制限</th>
          {showVisibility ? <th scope="col">Visibility</th> : null}
        </tr>
      </thead>
      <tbody>
        {problems.map((problem) => (
          <tr key={problem.id}>
            <td className="num col-shrink" data-label="ID">{problem.id}</td>
            <td className="cell-main" data-label="問題">
              <Link href={problemPath(problem.id)}>{problem.title}</Link>
            </td>
            <td className="num muted col-shrink" data-label="制限">
              {problem.time_limit_ms / 1000} 秒 / {Math.round(problem.memory_limit_kb / 1024)} MB
            </td>
            {showVisibility ? (
              <td data-label="Visibility">
                <VisibilityBadge visibility={problemVisibility(problem.visibility)} />
              </td>
            ) : null}
          </tr>
        ))}
      </tbody>
    </table>
  );
}

function problemVisibility(visibility: string): "public" | "private" | "group" {
  return visibility === "public" || visibility === "group" ? visibility : "private";
}

export interface SubmissionRow {
  id: number;
  problem_id: number;
  /** Shown instead of "#{problem_id}" when known. */
  problem_title?: string;
  submitter?: string | null;
  language: string;
  status: string;
  score: number;
  created_at: string;
}

/** Submissions as rows; the date opens the submission, the problem its page. */
export function SubmissionTable({
  submissions,
  showSubmitter = false,
  showProblem = true,
}: {
  submissions: SubmissionRow[];
  showSubmitter?: boolean;
  /** Off where every row is for the same problem. */
  showProblem?: boolean;
}) {
  return (
    <table className="table">
      <thead>
        <tr>
          <th scope="col" className="col-shrink">提出日時</th>
          {showProblem ? <th scope="col">問題</th> : null}
          {showSubmitter ? <th scope="col">提出者</th> : null}
          <th scope="col">言語</th>
          <th scope="col">結果</th>
          <th scope="col">得点</th>
        </tr>
      </thead>
      <tbody>
        {submissions.map((submission) => (
          <tr key={submission.id}>
            <td className="num col-shrink" data-label="提出日時">
              <Link href={submissionPath(submission.id)}>{formatDateTime(submission.created_at)}</Link>
            </td>
            {showProblem ? (
              <td className="cell-main" data-label="問題">
                <Link href={problemPath(submission.problem_id)}>
                  {submission.problem_title ?? `#${submission.problem_id}`}
                </Link>
              </td>
            ) : null}
            {showSubmitter ? (
              <td data-label="提出者">
                {submission.submitter ? (
                  <Link href={userPath(submission.submitter)}>{submission.submitter}</Link>
                ) : (
                  <span className="muted">—</span>
                )}
              </td>
            ) : null}
            <td data-label="言語">{languageLabel(submission.language)}</td>
            <td data-label="結果">
              <span className={`status status-${statusTone(submission.status)}`}>
                {statusLabel(submission.status)}
              </span>
            </td>
            <td className="num" data-label="得点">{submission.score}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}
