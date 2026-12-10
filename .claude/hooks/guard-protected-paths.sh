#!/bin/sh
# PreToolUse (Write|Edit|NotebookEdit): refuse edits to files that must not be
# changed by hand. See "変更するときの手順" in CLAUDE.md.
set -eu

root="${CLAUDE_PROJECT_DIR:-$(pwd)}"
file="$(jq -r '.tool_input.file_path // .tool_input.notebook_path // empty')"
[ -n "$file" ] || exit 0

case "$file" in
  "$root"/*) rel="${file#"$root"/}" ;;
  *) exit 0 ;;
esac

deny() {
  jq -n --arg reason "$1" '{
    hookSpecificOutput: {
      hookEventName: "PreToolUse",
      permissionDecision: "deny",
      permissionDecisionReason: $reason
    }
  }'
  exit 0
}

case "$rel" in
  backend/internal/infra/postgres/sqlc/*)
    deny "$rel は sqlc の生成物なので手で編集しない。backend/db/queries/*.sql か migration を変えてから make sqlc で再生成する。"
    ;;
  backend/db/migrations/*.sql)
    # main に入った migration は適用済みの環境があるので書き換えない。
    # このブランチで作ったばかりの migration は編集してよい。
    if git -C "$root" cat-file -e "origin/main:$rel" 2>/dev/null; then
      deny "$rel は main にある既存の migration なので書き換えない。make migrate-create name=... で新しい連番の up/down を作る。"
    fi
    ;;
  *.tfstate | *.tfstate.* | .env | frontend/.env | frontend/.env.*)
    deny "$rel は秘密情報やローカル状態を含むので編集しない。値の追加は .env.example に書く。"
    ;;
esac

exit 0
