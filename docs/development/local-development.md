# ローカル開発環境

最短の起動手順は [README の「ローカルで動かす」](../../README.md#ローカルで動かす) にあります。この文書は、その詳細（外部依存の構成、Worker の言語環境、LocalStack の中身の確認、統合テスト）を扱います。フロントエンドは [frontend/README.md](../../frontend/README.md) を参照してください。

## 構成

Docker Compose はアプリケーション全体ではなく、ローカル開発で必要な外部依存だけを起動します。Go API・Rust Worker・Next.js はホスト上で動かします。

| サービス | ローカル | AWS（dev） | 役割 |
| --- | --- | --- | --- |
| DB | PostgreSQL 16（`judge-postgres`） | RDS for PostgreSQL | API と Worker が使う永続データ |
| Queue | LocalStack SQS（`judge-localstack`） | Amazon SQS | 判定ジョブの受け渡し。3 回受信して失敗したら DLQ へ |
| Object Storage | LocalStack S3（`judge-localstack`） | Amazon S3 | 提出コード、テストケースの snapshot、プロフィール画像 |

LocalStack の queue と bucket は、起動時に `localstack/init/` のスクリプトが作ります。

## 起動と停止

```sh
cp .env.example .env
docker compose up -d
docker compose ps          # PostgreSQL と LocalStack が healthy になるまで待つ
make migrate-up
make seed
```

```sh
docker compose down        # 停止
docker compose down -v     # DB と LocalStack のデータも消す
```

## 接続情報

PostgreSQL:

```text
host: localhost
port: 5432
database: judge
user: judge_user
password: judge_pass
```

LocalStack:

```text
endpoint: http://localhost:4566
region: ap-northeast-1
queue: judge-submissions
dead-letter queue: judge-submissions-dlq
bucket: judge-storage
```

## API の保存先とジョブの送信先

API は `JUDGE_STORAGE_BUCKET` と `JUDGE_SUBMISSIONS_QUEUE_NAME` が両方設定されていれば、ソースコードとテストケースの snapshot を S3 に保存し、ジョブを SQS に送ります。どちらかが未設定なら、`SOURCE_CODE_ROOT` 以下へのファイル保存とログ出力の dispatcher を使います。この場合、AWS や LocalStack がなくても API は起動しますが、ジョブはキューに入らず判定されません。

`AWS_ENDPOINT_URL` が未設定だと、API と Worker は実際の AWS の endpoint に接続します。ローカルでは `.env.example` のとおり `http://localhost:4566` を必ず指定し、認証情報にはダミーの値を使います。

```sh
export AWS_ACCESS_KEY_ID=test
export AWS_SECRET_ACCESS_KEY=test
```

## Worker の実行

ルートで `.env` を読み込んでから起動します。DB の接続先は `JUDGE_DATABASE_URL`、未設定なら `DATABASE_URL` です。API と同じ DB・bucket・queue を指定します。

```sh
set -a; . ./.env; set +a
export AWS_ACCESS_KEY_ID=test AWS_SECRET_ACCESS_KEY=test
cargo run --manifest-path judge/worker/Cargo.toml
```

macOS などの Linux 以外では DirectRunner で実行します。Linux では isolate が必要です（自動で direct に切り替わることはありません）。

### Rust の提出を判定する

提出から使えるクレート（proconio、ac-library-rs など）を一度ビルドし、その出力先を `JUDGE_RUST_ENV_DIR` で渡します。未設定でも判定はできますが、標準ライブラリしか使えません。`rustc` は PATH 上のものを使います（`JUDGE_RUSTC` で変えられます）。

```sh
make rust-env
export JUDGE_RUST_ENV_DIR="$PWD/judge/rust-env/target/judge-env"
```

### C++ の提出を判定する

PATH 上の `g++` でコンパイルします（`JUDGE_CXX` で変えられます）。macOS の `g++` は clang で `bits/stdc++.h` がないので、Homebrew の GCC を指定します。AtCoder Library を使うには、clone したディレクトリを `JUDGE_CXX_INCLUDE_DIR` で渡します。

```sh
brew install gcc
git clone --depth 1 --branch v1.6 https://github.com/atcoder/ac-library.git ~/ac-library
export JUDGE_CXX=g++-14
export JUDGE_CXX_INCLUDE_DIR=~/ac-library
```

## 判定の流れを確かめる

提出の手順は [README の「提出して確認する」](../../README.md#提出して確認する) にあります。Worker を起動すると、`GET /api/v1/submissions/{id}` の `status` が `pending` から `running` を経て `ac`・`wa`・`tle`・`re`・`ce`・`ie` のいずれかに変わり、`score` と `judged_at` が入ります。

障害時の振る舞いも確かめられます。

- Worker の実行中に S3 か PostgreSQL を止めると、SQS メッセージは削除されず、visibility timeout の後に再配信されます。
- 同じメッセージがもう一度届いても、終端状態の提出は再判定されず、ケース別の結果も重複しません。

## LocalStack の中を見る

```sh
# 保存された提出コードとテストケースの snapshot
docker compose exec localstack awslocal s3 ls s3://judge-storage --recursive

# キューと DLQ に残っているメッセージの数
docker compose exec localstack awslocal sqs get-queue-attributes \
  --queue-url http://localhost:4566/000000000000/judge-submissions \
  --attribute-names ApproximateNumberOfMessages ApproximateNumberOfMessagesNotVisible
docker compose exec localstack awslocal sqs get-queue-attributes \
  --queue-url http://localhost:4566/000000000000/judge-submissions-dlq \
  --attribute-names ApproximateNumberOfMessages
```

Worker は DB の提出を更新するので、SQS に手でメッセージを入れるだけでは判定は確かめられません。API から提出してください。メッセージの形式は `backend/internal/infra/judge/sqs_dispatcher.go` の `executionJobMessage` が正です。

## 統合テスト

PostgreSQL と LocalStack を使うテストは、環境変数を設定したときだけ実行されます。PostgreSQL のテストは専用の schema に migration と fixture を入れ、終了時に schema を消します。指定するユーザーには schema と extension を作る権限が必要です。

| 対象 | 環境変数 | CI |
| --- | --- | --- |
| 提出詳細の取得など（`internal/infra/postgres`） | `SUBMISSION_DETAILS_TEST_DATABASE_URL` | 実行する |
| 受付制御と CodeRun の outbox（`internal/infra/postgres`） | `ADMISSION_TEST_DATABASE_URL` | 実行しない |
| S3 への保存（`internal/infra/judge`） | `LOCALSTACK_S3_INTEGRATION=1`（ほかに `AWS_ENDPOINT_URL` などの AWS 設定） | 実行しない |

```sh
cd backend
DB='postgres://judge_user:judge_pass@localhost:5432/judge?sslmode=disable'
SUBMISSION_DETAILS_TEST_DATABASE_URL="$DB" ADMISSION_TEST_DATABASE_URL="$DB" \
  go test ./internal/infra/postgres -v
```
