# CLAUDE.md

Tag Judge は Python・Rust・C++ の提出をテストケースで判定するオンラインジャッジ。設計と動作の説明は [README.md](README.md) にあり、ここには作業時に守る前提と制約だけを書く。README と食い違ったら実装が正で、README は追従させる（README の「フロントはプレースホルダー」などの記述は古い）。

## 構成と境界

| ディレクトリ | 言語 | 責務 | 持ってはいけない依存 |
| --- | --- | --- | --- |
| `backend/` | Go 1.26 | HTTP API・認証認可・問題/提出の保存・Outbox 発行・MCP (`/mcp`)・OAuth 2.1 | — |
| `frontend/` | Next.js 16 / React 19 / TS | UI。`/api/*`・`/mcp`・`/oauth/*` を Go API へ rewrite | Go API の origin をブラウザに出さない |
| `judge/worker/` | Rust 2024 | SQS 受信・S3 取得・core 呼び出し・得点計算・DB 保存 | — |
| `judge/core/` | Rust 2024 | ケース実行・TLE 判定・出力比較・verdict 生成 | S3 / SQS / DB / ユーザー ID を知らない |
| `judge/rust-env/` | Rust 2021 | Rust 提出が使えるクレートの事前ビルド（提出側の edition は 2021） | — |
| `infra/aws/` | Terraform | dev 環境（EC2・RDS・S3・SQS・CloudWatch・Cloudflare Tunnel） | — |

- backend はレイヤードで、依存の向きは `handler → usecase → repository(interface) ← infra/*`。usecase から `infra/` や `sqlc` を直接 import しない。組み立ては `backend/cmd/api/main.go` だけで行う。
- API と Worker は別プロセスで、共有するのは PostgreSQL・S3・SQS だけ。Worker は Go のコードを呼ばない。
- フロントと Go API も別プロセス（`:3000` と `:8080`）。Go が HTML を配信する構成にはしない。

## 壊してはいけない不変条件

- **Submission と Outbox は同じトランザクションで保存する。** SQS へ直接送らない。Publisher は送信成功後にだけ `dispatched_at` を更新する。
- **配送は at-least-once 前提。** 結果保存側の冪等性（終端状態の行ロックチェック、`(submission_id, test_case_id)` 一意制約、結果と終端状態を同一トランザクションで更新）で守る。exactly-once に依存する変更はしない。
- **SQS メッセージの削除は DB 保存の成功後。** S3/DB の基盤障害ではメッセージを残して再配送させる。壊れた入力は `IE` で確定して削除する。
- **提出はテストケースの snapshot キー（`current_test_cases_key`）を固定する。** 判定中に問題が編集されても入力・期待出力・配点が変わらないこと。
- **隠しテストを漏らさない。** 提出詳細 API は入力・期待出力・stdout・stderr を管理者にも返さない。
- **未信頼コードは Linux では isolate 内でのみ実行する。** コンパイルも box 内。`DirectRunner` はローカル開発用で、isolate が無い Linux で direct へ自動フォールバックさせない。
- **状態の表記:** core の verdict は大文字（`AC`/`WA`/…）、DB と API の status は小文字（`ac`/`wa`/…）。
- **private なリソースは他人には 404**（403 で存在を明かさない）。フロントの所有者表示は補助で、認可は必ず API 側で行う。
- **フロントは HTML を描画しない。** `dangerouslySetInnerHTML` / `innerHTML` を使わない。Markdown は react-markdown 経由のみ。
- `DEV_HEADER_AUTH`（`X-User-ID` / `X-User-Role`）は開発専用。本番設定で有効にする変更をしない。

## 変更するときの手順

- **DB スキーマ:** `make migrate-create name=...` で連番の up/down を両方作る。既存の migration は書き換えない。クエリは `backend/db/queries/*.sql` に書き、`make sqlc` で `internal/infra/postgres/sqlc/` を再生成してコミットする（生成物は手で編集しない）。
  - 適用は自動。ローカル DB にはフック（`.claude/hooks/migrate-local.sh`）が、dev の RDS には main へのマージ時に GitHub Actions（`.github/workflows/db-migrate.yml`）が流す。RDS の状態確認や失敗時の対応は `rds-migrate` スキルで行う。
  - **RDS には新しいコードより先に入る**（API はインスタンスを作り直すまで古いまま）。動いている古い API を壊す変更（使われているカラムの削除・改名、デフォルトのない `NOT NULL` 追加、CHECK 制約の絞り込み）は、追加 → コード切り替え → 削除の複数 PR に分ける。
  - 新しいテーブル・シーケンスには、同じ migration で `judge_api`（Worker が使うなら `judge_worker` も）への GRANT を入れる。ローカルにはこのロールがないので、`DO $$ ... IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'judge_api') ...` で囲む（例は `.claude/skills/rds-migrate/SKILL.md`）。
- **API の追加・変更:** `backend/docs/openapi.yaml` と `frontend/lib/types.ts`・`frontend/lib/api.ts` を同じ PR で揃える。
- **言語の追加:** 全層にまたがる。DB migration（`submissions` / `code_runs` の `language` CHECK 制約）・`backend/internal/domain/`・MCP ツールの説明・`openapi.yaml`・`judge/core/src/runner/`（direct と isolate の両方）・`frontend/lib/languages.ts` と `CodeEditor.tsx`・CI（`.github/workflows/ci.yml`）・AWS の Worker セットアップ（`infra/aws/dev/user_data.sh.tftpl`）・README。直近の例は `8b85666`（C++ 対応）を `git show --stat` で見る。
- **フロントの依存:** バージョンは exact 固定、`package-lock.json` を更新し `npm ci` で入る状態を保つ。テストは追加の依存を入れず `node:test` で `lib/*.test.mjs` に書く。
- **環境変数:** 追加したらルートの `.env.example`（フロント専用なら `frontend/.env.example`）と `backend/internal/config/config.go` に反映する。フロントで `NEXT_PUBLIC_` を付けるのはブラウザに見せてよい値だけ。

`.claude/settings.json` のフックが、編集後に gofmt / rustfmt / terraform fmt をかけ、sqlc の生成物・main にある既存 migration・`.env` / tfstate の編集を拒否する。終了時（Stop）には `origin/main` からの差分がある領域の fmt チェックとテストを走らせ、失敗したら差し戻す。`terraform apply` / `destroy` / `state` と main への push は permissions で禁止している。拒否されたら Bash などで回避せず、メッセージの手順に従うかユーザーに頼む。

## 検証コマンド

CI（`.github/workflows/ci.yml`）と同じものを、触った領域について通してから完了とする。

```sh
# backend（CI は gofmt 差分があると落ちる）
cd backend && gofmt -l . && go test ./...
# PostgreSQL 統合テストは環境変数があるときだけ走る（無いと skip される）
SUBMISSION_DETAILS_TEST_DATABASE_URL='postgres://judge_user:judge_pass@localhost:5432/judge?sslmode=disable' go test ./...

# judge（fmt --check も CI 対象）
cargo fmt --check --manifest-path judge/core/Cargo.toml && cargo test --manifest-path judge/core/Cargo.toml
cargo fmt --check --manifest-path judge/worker/Cargo.toml && cargo test --manifest-path judge/worker/Cargo.toml

# frontend
cd frontend && npm test && npm run lint && npm run typecheck && npm run build   # build は make frontend-check でも可
```

- Rust・C++ 提出の core テストには `JUDGE_RUST_ENV_DIR`（`make rust-env` の出力）と `JUDGE_CXX_INCLUDE_DIR`（ac-library v1.6）が要る。macOS では `JUDGE_CXX=g++-14` など Homebrew の GCC を指定する（Apple の `g++` は clang で `bits/stdc++.h` が無い）。
- macOS では isolate が無いので core/worker は `DirectRunner` で動く。isolate 固有の挙動（`judge/core/tests/isolate_runner.rs` など）は Linux でしか確かめられないことを報告に書く。

## ローカル実行

手順は README の「ローカルで動かす」に従う。補足:

- `.env` は Makefile が読むが子プロセスに export しないので、`set -a; . ./.env; set +a` してから起動する。LocalStack 用に `AWS_ACCESS_KEY_ID=test` / `AWS_SECRET_ACCESS_KEY=test` も要る。
- `JUDGE_STORAGE_BUCKET` と `JUDGE_SUBMISSIONS_QUEUE_NAME` の両方が無いと API はファイル保存＋ログ出力 dispatcher になり、判定ジョブは Worker へ届かない。
- PostgreSQL は全 worktree で 1 つを共有する（`docker-compose.yml` の `name: tag-judge`）。セッション開始時と Stop 時にフックが DB を起動して migration を適用し、別の worktree が違う内容の migration を入れていたら手を出さずに報告する。報告されたら勝手に `migrate down` せず、ユーザーに確認する。
- seed のテストケースは snapshot が未生成なので、提出前に一度テストケースを PATCH して `current_test_cases_key` を作る。
- seed ユーザー: author `00000000-0000-4000-8000-000000000001`（`seed-author`）、admin `...0002`（`seed-admin`）。

## Git と PR

- 作業は `tagokoro/<topic>` ブランチで行い、`main` へは PR で入れる。
- コミットメッセージは Conventional Commits（`feat(judge): ...`、`fix(infra): ...`、`docs: ...`）。scope は `backend` / `frontend` / `judge` / `infra` / `profile` など。本文は英語、命令形で「何ができるようになるか」を書く。
- **`main` への push で Terraform が dev 環境に `apply -auto-approve` される**（`infra/aws/dev/**` を触ったとき）。infra の変更は PR の plan を確認してからマージする。`terraform apply` をローカルから実行しない。
- `.env`・`*.tfstate`・`docs/superpowers/` はコミットしない。

## ドキュメント

- 設計資料は `docs/`。初期構想が残っているものもあるので、現在の動作は実装で確認する。`docs/archive/` は過去資料。
- 機能の挙動を変えたら README の該当節（と関係する `docs/*.md`・`frontend/README.md`）を同じ PR で更新する。ドキュメントは日本語。
