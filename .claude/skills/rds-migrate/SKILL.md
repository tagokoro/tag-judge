---
name: rds-migrate
description: AWS dev 環境の RDS（tag-judge-dev-db）の migration 状態を確認し、GitHub Actions の DB migrate workflow が失敗したときや権限漏れの警告が出たときに調べて直す。「dev の DB に migration は入った？」「DB migrate の workflow が落ちた」「judge_api の権限が足りない」と言われたときに使う。適用そのものは main へのマージで CI が自動で行うので、通常はこのスキルで up しない。ローカル DB はフックが自動で適用する。
---

# dev RDS の migration を確認・復旧する

`backend/db/migrations` が main で変わると、`.github/workflows/db-migrate.yml` が RDS に `migrate up` を流し、`judge_api` に権限のないテーブルを警告する。このスキルは、その結果を確かめるときと、失敗したときの対応に使う。

RDS への操作はすべて `infra/aws/dev/scripts/rds_migrate.sh` を通す（SSM ポートフォワードとマスターユーザーのパスワード取得をスクリプトが行う）。`migrate` や `psql` を RDS に直接向けない。共有環境への書き込み（`up` / `psql`）は、ユーザーの明示的な OK をもらってから行う。

## 1. CI の結果を見る

```sh
gh run list --workflow db-migrate.yml --limit 5
gh run view <run-id> --log-failed
```

成功していて警告もなければ、それを報告して終わり。

## 2. RDS の状態を見る（ローカルから見る場合）

```sh
aws sts get-caller-identity   # 失効していたら、ユーザーに aws sso login などを頼む
infra/aws/dev/scripts/rds_migrate.sh status
infra/aws/dev/scripts/rds_migrate.sh grants
```

## 3. 失敗したときの対応

- **`up` が SQL エラーで失敗し、version が dirty になった:** `migrate force` で戻さない。失敗した migration の SQL と RDS の実際のスキーマ（`grants` や `psql` での確認）を突き合わせ、どこまで適用されたかをユーザーに報告する。直し方（後片付けの SQL を流してから force するか、など）はユーザーと決める。
- **ポートフォワードがつながらない:** API インスタンスが起動中か（`aws ec2 describe-instances`）、作り直しの途中でないかを確認する。直ったら、ユーザーの OK をもらって workflow を再実行する（`gh workflow run db-migrate.yml`）。
- **`origin/main` と migrations が一致しないで拒否された:** 実行中に main が進んだだけなら、次の push の実行で適用される。

## 4. 権限漏れの警告が出たとき

新しいテーブル・シーケンスに `judge_api` の権限がない。直すのは RDS への手作業ではなく、**新しい migration** で行う（ローカルにはアプリ用ロールがないので、存在するときだけ GRANT する）。

```sql
DO $$
BEGIN
  IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'judge_api') THEN
    GRANT SELECT, INSERT, UPDATE, DELETE ON new_table TO judge_api;
    GRANT USAGE ON SEQUENCE new_table_id_seq TO judge_api;
  END IF;
  IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'judge_worker') THEN
    GRANT SELECT ON new_table TO judge_worker;
  END IF;
END $$;
```

権限は、似た既存テーブルの権限（`grants` の `a`=INSERT、`r`=SELECT、`w`=UPDATE、`d`=DELETE、`U`=USAGE）と、そのテーブルを API・Worker のどちらが使うか（`backend/internal/infra/postgres/`、`judge/worker/src/result_sink.rs`）から、必要最小限にする。PR にしてマージすれば CI が適用する。

急ぎで RDS に直接 GRANT する必要があるときだけ、SQL ファイルをユーザーに見せて OK をもらってから `rds_migrate.sh psql <file>` で流し、同じ内容の migration も PR にする。
