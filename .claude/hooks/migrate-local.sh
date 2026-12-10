#!/bin/sh
# Bring the local PostgreSQL schema up to this worktree's migrations.
# Run by the SessionStart and Stop hooks. Prints what it did; exits 1 with an
# explanation when someone has to act (DB down, dirty, conflicting migrations).
#
# Every worktree shares one local DB, so a ledger in the git common dir records
# the content each applied version had and which worktree applied it. A
# branch-only migration edited after it was applied is rolled back and applied
# again; a version applied from another worktree with different content is
# reported instead of touched.
set -u

root="${CLAUDE_PROJECT_DIR:-$(git rev-parse --show-toplevel)}"
cd "$root" || exit 0
dir=backend/db/migrations

if [ -f .env ]; then set -a; . ./.env; set +a; fi
url="${DATABASE_URL:-postgres://${POSTGRES_USER:-judge_user}:${POSTGRES_PASSWORD:-judge_pass}@localhost:${POSTGRES_PORT:-5432}/${POSTGRES_DB:-judge}?sslmode=disable}"
case "$url" in
  *@localhost:* | *@127.0.0.1:*) ;;
  *) echo "migrate-local: DATABASE_URL がローカルを指していないので何もしない"; exit 0 ;;
esac

if ! pg_isready -q -d "$url"; then
  if ! out="$(docker compose up -d --wait postgres 2>&1)"; then
    echo "ローカル PostgreSQL に接続できず、docker compose up -d --wait postgres も失敗した:"
    printf '%s\n' "$out" | tail -n 5
    exit 1
  fi
  echo "ローカル PostgreSQL を起動した"
fi

mig() { migrate -path "$dir" -database "$url" "$@" 2>&1; }
file_of() { ls "$dir" | grep -E "^0*$1_.*\.up\.sql$" | head -n 1; }
sha_of() { shasum "$dir/$1" | cut -d' ' -f1; }
on_main() { git cat-file -e "origin/main:$dir/$1" 2>/dev/null; }

ledger="$(git rev-parse --git-common-dir)/claude-local-migrations"
touch "$ledger"
forget() { # forget <version>: drop the ledger entry for a version
  awk -v n="$1" '$1 != n' "$ledger" >"$ledger.tmp" && mv "$ledger.tmp" "$ledger"
}
remember() { # remember <version> <file>
  forget "$1"
  printf '%s %s %s\n' "$1" "$(sha_of "$2")" "$root" >>"$ledger"
}

latest="$(ls "$dir" | sed -n 's/^0*\([0-9][0-9]*\)_.*\.up\.sql$/\1/p' | sort -n | tail -n 1)"
latest="${latest:-0}"
v="$(mig version)"
case "$v" in
  *dirty*)
    echo "ローカル DB の migration が dirty（${v}、前回の適用が途中で失敗）。SQL を直し、ユーザーに確認してから migrate force <直前の version> で戻して再適用する。"
    exit 1 ;;
  *"no migration"*) current=0 ;;
  [0-9]*) current="$v" ;;
  *) echo "migrate version に失敗した: $v"; exit 1 ;;
esac

# Check the versions already applied against this worktree's files.
upto="$current"; [ "$latest" -lt "$upto" ] && upto="$latest"
reapply=""
conflicts=""
n=1
while [ "$n" -le "$upto" ]; do
  f="$(file_of "$n")"
  if [ -n "$f" ]; then
    entry="$(awk -v n="$n" '$1 == n' "$ledger" | tail -n 1)"
    if [ -z "$entry" ]; then
      remember "$n" "$f"
    else
      old_sha="$(echo "$entry" | cut -d' ' -f2)"
      old_wt="$(echo "$entry" | cut -d' ' -f3-)"
      if [ "$old_sha" != "$(sha_of "$f")" ]; then
        if [ "$old_wt" = "$root" ] && ! on_main "$f"; then
          [ -z "$reapply" ] && reapply="$n"
        else
          conflicts="$conflicts
  $f: $old_wt から別の内容で適用済み"
        fi
      fi
    fi
  fi
  n=$((n + 1))
done

if [ -n "$conflicts" ]; then
  echo "ローカル DB に、このブランチと内容の違う migration が適用されている:$conflicts"
  echo "共有 DB なので勝手に戻さない。ユーザーに確認する（相手の worktree で migrate down する、こちらの番号を振り直す、など）。"
  exit 1
fi

if [ "$current" -gt "$latest" ]; then
  echo "ローカル DB は version $current で、このブランチの最新 $latest より新しい（別の worktree で適用された）。このブランチのコードが新しいスキーマで動かない可能性がある。"
  exit 0
fi

if [ -n "$reapply" ]; then
  if ! out="$(mig down $((current - reapply + 1)))"; then
    echo "編集された migration $reapply 以降を戻そうとして migrate down に失敗した:"
    printf '%s\n' "$out" | tail -n 10
    exit 1
  fi
  n="$reapply"
  while [ "$n" -le "$current" ]; do forget "$n"; n=$((n + 1)); done
  echo "編集された migration $reapply..$current をローカル DB から戻した"
  current=$((reapply - 1))
fi

if [ "$current" -lt "$latest" ]; then
  if ! out="$(mig up)"; then
    echo "migrate up に失敗した:"
    printf '%s\n' "$out" | tail -n 10
    exit 1
  fi
  n=$((current + 1))
  while [ "$n" -le "$latest" ]; do
    f="$(file_of "$n")"
    [ -n "$f" ] && remember "$n" "$f"
    n=$((n + 1))
  done
  echo "ローカル DB に migration $((current + 1))..$latest を適用した"
fi
exit 0
