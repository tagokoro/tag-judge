#!/bin/sh
# Stop: before Claude finishes, run the CI checks for the areas this branch
# touched (diff against origin/main plus untracked files). A failure is sent
# back to Claude to fix.
#
# The result is cached by the content of the change, so a turn that changes
# nothing does not rerun the checks, and Claude can still stop after a failure
# it could not fix (it will have the failure in context to report).
set -u

root="${CLAUDE_PROJECT_DIR:-$(pwd)}"
cd "$root" || exit 0
cat >/dev/null # hook input is not needed

base="$(git merge-base HEAD origin/main 2>/dev/null)" || exit 0
changed="$( { git diff --name-only "$base"; git ls-files --others --exclude-standard; } | sort -u)"
[ -n "$changed" ] || exit 0

hash="$( { git rev-parse HEAD; git diff "$base"; git ls-files -z --others --exclude-standard | xargs -0 cat 2>/dev/null; } | shasum | cut -d' ' -f1)"
cache="$(git rev-parse --git-path claude-stop-check)"
if [ -f "$cache" ] && [ "$(cut -d' ' -f1 "$cache")" = "$hash" ]; then
  exit 0
fi

touches() { printf '%s\n' "$changed" | grep -Eq "$1"; }

log="$(mktemp "${TMPDIR:-/tmp}/claude-stop-check.XXXXXX")"
failed=""
skipped=""

run() {
  name="$1"; shift
  if ! out="$("$@" 2>&1)"; then
    failed="$failed $name"
    { echo "=== $name: $*"; printf '%s\n' "$out" | tail -n 60; echo; } >>"$log"
  fi
}

if touches '^backend/db/'; then
  run "local migrations" .claude/hooks/migrate-local.sh
  run "sqlc diff（make sqlc で再生成する）" sh -c 'cd backend && sqlc diff'
fi

if touches '^backend/'; then
  run "backend gofmt" sh -c 'cd backend && test -z "$(gofmt -l .)" || { gofmt -l .; exit 1; }'
  run "backend test" sh -c 'cd backend && go test ./...'
fi

core=false; worker=false
touches '^judge/core/' && core=true && worker=true
touches '^judge/worker/' && worker=true
if $core; then
  run "judge-core fmt" cargo fmt --check --manifest-path judge/core/Cargo.toml
  run "judge-core test" cargo test --quiet --manifest-path judge/core/Cargo.toml
fi
if $worker; then
  run "judge-worker fmt" cargo fmt --check --manifest-path judge/worker/Cargo.toml
  run "judge-worker test" cargo test --quiet --manifest-path judge/worker/Cargo.toml
fi

if touches '^frontend/'; then
  # lib/*.test.mjs import .ts files, which needs Node's built-in type stripping.
  if node -e 'process.exit(process.features.typescript ? 0 : 1)' 2>/dev/null; then
    run "frontend test" sh -c 'cd frontend && npm test --silent'
  else
    skipped="$skipped frontend-test(Node $(node -v 2>/dev/null) は型ストリップ非対応。22.18+ が必要)"
  fi
  if [ -d frontend/node_modules ]; then
    run "frontend typecheck" sh -c 'cd frontend && npm run --silent typecheck'
    run "frontend lint" sh -c 'cd frontend && npm run --silent lint'
  else
    skipped="$skipped frontend-typecheck/lint(node_modules なし。make frontend-install)"
  fi
fi

if touches '^infra/.*\.tf$'; then
  run "terraform fmt" terraform fmt -check -recursive infra/aws
fi

printf '%s %s\n' "$hash" "${failed:+fail}" >"$cache"

if [ -n "$failed" ]; then
  jq -n --rawfile out "$log" --arg failed "$failed" --arg skipped "$skipped" '{
    decision: "block",
    reason: ("変更した領域のチェックが失敗した:" + $failed + "\n直してから終えること。直せない場合は失敗内容をユーザーに報告する。"
      + (if $skipped == "" then "" else "\n未実行:" + $skipped end)
      + "\n\n" + $out)
  }'
elif [ -n "$skipped" ]; then
  jq -n --arg skipped "$skipped" '{systemMessage: ("Stop チェック: 一部未実行 —" + $skipped)}'
fi
rm -f "$log"
exit 0
