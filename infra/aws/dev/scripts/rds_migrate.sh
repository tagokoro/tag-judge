#!/bin/sh
# Apply backend/db/migrations to the dev RDS through an SSM port forward on the
# API instance, as the RDS master user (its password comes from the
# RDS-managed Secrets Manager secret and is passed only through PGPASSWORD).
#
#   rds_migrate.sh status        current version and pending migrations
#   rds_migrate.sh up            apply pending migrations (origin/main only)
#   rds_migrate.sh grants        privileges of judge_api / judge_worker per table
#   rds_migrate.sh missing-grants  tables/sequences judge_api has no privilege on
#   rds_migrate.sh psql FILE     run a SQL file in one transaction (e.g. GRANTs)
#
# GitHub Actions runs `up` on every merge to main (.github/workflows/db-migrate.yml).
#
# Environment: AWS_REGION (ap-northeast-1), RDS_NAME_PREFIX (tag-judge-dev),
# RDS_LOCAL_PORT (15432).
set -eu

cmd="${1:-status}"
region="${AWS_REGION:-ap-northeast-1}"
prefix="${RDS_NAME_PREFIX:-tag-judge-dev}"
port="${RDS_LOCAL_PORT:-15432}"
root="$(git rev-parse --show-toplevel)"
dir="$root/backend/db/migrations"

die() { echo "rds_migrate: $*" >&2; exit 1; }

case "$cmd" in
  status | up | grants | missing-grants) ;;
  psql) [ -f "${2:-}" ] || die "usage: rds_migrate.sh psql FILE" ;;
  *) die "usage: rds_migrate.sh status|up|grants|missing-grants|psql FILE" ;;
esac

if [ "$cmd" = up ]; then
  # Only what is merged may reach the shared dev DB.
  git -C "$root" fetch --quiet origin main
  git -C "$root" diff --quiet origin/main -- backend/db/migrations ||
    die "backend/db/migrations が origin/main と違う。main に入った migration だけを適用する（main を checkout して pull する）"
  [ -z "$(git -C "$root" ls-files --others --exclude-standard -- backend/db/migrations)" ] ||
    die "backend/db/migrations に未追跡ファイルがある"
fi

sql_file="${2:-}"
read -r host rds_port user db secret <<EOF
$(aws rds describe-db-instances --region "$region" --db-instance-identifier "$prefix-db" \
  --query 'DBInstances[0].[Endpoint.Address, Endpoint.Port, MasterUsername, DBName, MasterUserSecret.SecretArn]' \
  --output text)
EOF
[ -n "${secret:-}" ] || die "$prefix-db の情報を取得できない（AWS の認証情報を確認する）"

api="$(aws ec2 describe-instances --region "$region" \
  --filters "Name=tag:Name,Values=$prefix-api" Name=instance-state-name,Values=running \
  --query 'Reservations[].Instances[].InstanceId' --output text)"
[ -n "$api" ] && [ "$api" != None ] || die "起動中の $prefix-api インスタンスがない"

pg_isready -q -h 127.0.0.1 -p "$port" && die "localhost:$port が使用中。RDS_LOCAL_PORT で別のポートを指定する"

log="$(mktemp "${TMPDIR:-/tmp}/rds-migrate.XXXXXX")"
aws ssm start-session --region "$region" --target "$api" \
  --document-name AWS-StartPortForwardingSessionToRemoteHost \
  --parameters "{\"host\":[\"$host\"],\"portNumber\":[\"$rds_port\"],\"localPortNumber\":[\"$port\"]}" \
  >"$log" 2>&1 &
tunnel=$!
# session-manager-plugin is a child of aws and keeps the port open on its own.
trap 'pkill -P $tunnel 2>/dev/null; kill $tunnel 2>/dev/null; rm -f "$log"' EXIT INT TERM

i=0
until pg_isready -q -h 127.0.0.1 -p "$port"; do
  i=$((i + 1))
  [ "$i" -le 30 ] || { cat "$log" >&2; die "SSM のポートフォワードがつながらない"; }
  kill -0 "$tunnel" 2>/dev/null || { cat "$log" >&2; die "SSM セッションが終了した"; }
  sleep 1
done

PGPASSWORD="$(aws secretsmanager get-secret-value --region "$region" --secret-id "$secret" \
  --query SecretString --output text | jq -r .password)"
export PGPASSWORD PGSSLMODE=require
url="postgres://$user@127.0.0.1:$port/$db?sslmode=require"

mig() { migrate -path "$dir" -database "$url" "$@"; }
pending() {
  current="$(mig version 2>&1 || true)"
  echo "RDS version: $current"
  case "$current" in
    *dirty*) die "RDS の migration が dirty。force せずにユーザーへ報告する" ;;
    [0-9]*) v="${current%% *}" ;;
    *) v=0 ;;
  esac
  ls "$dir" | awk -F_ -v v="$v" '/\.up\.sql$/ && $1 + 0 > v { print "  pending: " $0 }'
}

case "$cmd" in
  status) pending ;;
  up)
    pending
    mig up
    echo "RDS version: $(mig version 2>&1)"
    ;;
  grants)
    psql -h 127.0.0.1 -p "$port" -U "$user" -d "$db" -X -P pager=off -c "
      SELECT * FROM (
        SELECT c.relname AS name,
               CASE c.relkind WHEN 'S' THEN 'sequence' ELSE 'table' END AS kind,
               pg_get_userbyid(c.relowner) AS owner,
               array_to_string(ARRAY(
                 SELECT a::text FROM unnest(coalesce(c.relacl, '{}')) a
                 WHERE a::text ~ '^judge_(api|worker)='), ' ') AS app_grants
        FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p', 'S')
          AND c.relname <> 'schema_migrations'
      ) t
      ORDER BY app_grants = '' DESC, name;"
    ;;
  missing-grants)
    psql -h 127.0.0.1 -p "$port" -U "$user" -d "$db" -X -At -c "
      SELECT c.relname
      FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
      WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p', 'S')
        AND c.relname <> 'schema_migrations'
        AND NOT EXISTS (
          SELECT FROM unnest(coalesce(c.relacl, '{}')) a
          WHERE a::text ~ '^judge_api=')
      ORDER BY 1;"
    ;;
  psql)
    psql -h 127.0.0.1 -p "$port" -U "$user" -d "$db" -X -v ON_ERROR_STOP=1 --single-transaction -f "$sql_file"
    ;;
esac
