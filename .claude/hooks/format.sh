#!/bin/sh
# PostToolUse (Write|Edit): format the edited file with the formatter CI checks.
# A formatter failure (usually a syntax error) is reported back to Claude
# instead of failing the edit.
set -u

root="${CLAUDE_PROJECT_DIR:-$(pwd)}"
file="$(jq -r '.tool_input.file_path // .tool_response.filePath // empty')"
[ -n "$file" ] && [ -f "$file" ] || exit 0

case "$file" in
  "$root"/*) rel="${file#"$root"/}" ;;
  *) exit 0 ;;
esac

case "$rel" in
  backend/internal/infra/postgres/sqlc/*) exit 0 ;;
  *.go) out="$(gofmt -w "$file" 2>&1)" ;;
  # Submissions build with edition 2021; judge-core and judge-worker use 2024.
  judge/rust-env/*.rs) out="$(rustfmt --edition 2021 "$file" 2>&1)" ;;
  *.rs) out="$(rustfmt --edition 2024 "$file" 2>&1)" ;;
  *.tf) out="$(terraform fmt "$file" 2>&1 >/dev/null)" ;;
  *) exit 0 ;;
esac
status=$?

if [ "$status" -ne 0 ]; then
  jq -n --arg ctx "$rel のフォーマットに失敗した（構文エラーの可能性）:
$out" '{
    hookSpecificOutput: {
      hookEventName: "PostToolUse",
      additionalContext: $ctx
    }
  }'
fi
exit 0
