# ローカル開発環境

## 1. 目的

この Docker 環境は、アプリケーション全体をコンテナ化するためではなく、ローカル開発で必要な外部依存を再現するために用意する。

```text
Rust crates: ローカルで実行
PostgreSQL: Docker
SQS: AWS Emulator
S3: AWS Emulator
```

`judge-core` は DB / Queue / AWS を知らない判定エンジンとして保つ。  
`judge-worker` は Queue との接続を担うが、現段階では DB スキーマには依存させない。

## 2. 構成

| サービス | ローカル | 本番想定 | 役割 |
| --- | --- | --- | --- |
| DB | PostgreSQL 16 | RDS for PostgreSQL | API が管理する永続データ |
| Queue | AWS Emulator SQS | Amazon SQS | 判定ジョブの受け渡し |
| Object Storage | AWS Emulator S3 | Amazon S3 | 提出コード、テストケース、実行ログなどの保存候補 |

Redis は現時点では導入しない。判定ジョブの受け渡しは SQS を本番前提に設計し、キャッシュやセッション管理が必要になった段階で Redis を検討する。

## 3. 起動

```sh
cp .env.example .env
docker compose up -d
```

[AWS Emulator](https://github.com/aws/aws-emulator) は公式のビルド済みイメージがないため、初回の `docker compose up` で `aws-emulator/Dockerfile` から公式 RPM を使ってビルドする。emulator は状態を保存しないので、起動のたびに `aws-emulator-init` が queue と bucket を作り直す（`aws-emulator/init/*.sh`）。

emulator は HTTPS のみで、起動のたびに自己署名 CA と認証情報を作り直し、`./.aws-emulator/9297/` に書き出す。ホストで動かす API / Worker / AWS CLI は、リポジトリルートで次を読み込んでから起動する。emulator を再起動した後は読み込み直し、API と Worker も再起動する。

```sh
. ./aws-emulator/env.sh   # AWS_CA_BUNDLE と AWS_SHARED_CREDENTIALS_FILE を設定する
```

Linux でホストのユーザーが 1000 番でない場合は、`UID_GID="$(id -u):$(id -g)" docker compose up -d` で起動する（emulator がそのユーザーで `./.aws-emulator` に書き込む）。

状態確認:

```sh
docker compose ps
```

停止:

```sh
docker compose down
```

DB のデータも消す場合:

```sh
docker compose down -v
```

## 4. 接続情報

PostgreSQL:

```text
host: localhost
port: 5432
database: judge
user: judge_user
password: judge_pass
```

AWS Emulator:

```text
endpoint: https://127.0.0.1:9297
region: ap-northeast-1
queue: judge-submissions
dead-letter queue: judge-submissions-dlq
bucket: judge-storage
```

## 5. Judge Worker の実行

API Server は `JUDGE_STORAGE_BUCKET` と `JUDGE_SUBMISSIONS_QUEUE_NAME` が両方設定されている場合、Submission / CodeRun のソースコードを S3 に保存する。Submission はテストケースも提出時点の内容でS3へスナップショットする。
どちらかが未設定の場合は、ローカルファイル保存とログ出力 dispatcher を使うため、AWS / AWS Emulator なしでも API Server は起動できる。

AWS Emulator に接続する場合は、API Server と Worker の両方で同じ設定を使う。

```sh
. ./aws-emulator/env.sh
export AWS_DEFAULT_REGION=ap-northeast-1
export AWS_ENDPOINT_URL=https://127.0.0.1:9297
export JUDGE_SUBMISSIONS_QUEUE_NAME=judge-submissions
export JUDGE_STORAGE_BUCKET=judge-storage
```

`judge-worker` は AWS Emulator SQS の `judge-submissions` から problem execution job を 1 件受信し、AWS Emulator S3 から提出コードとテストケースの**提出時スナップショット**を取得して `judge-core` で判定する。Worker は PostgreSQL へ判定・ケース別結果・得点を一つのトランザクションで保存してから SQS message を削除する。DB/S3 障害時は削除しないため SQS が再配信する。長時間の判定中は10秒ごとにSQSのVisibility Timeoutを延長する。既に終端状態の submission は冪等にスキップして削除する。

Submission を作成するトランザクションは、同じDB内の `submission_job_outbox` にもジョブを記録する。API内のpublisherが未送信レコードをSQSへ送信し、成功した後にのみ `dispatched_at` を更新する。SQS一時障害は指数バックオフで再試行するため、DB登録成功とSQS送信の間で提出が失われない。SQS送信成功直後にプロセスが停止した場合は重複送信され得るが、Workerの終端状態チェックとケース結果の一意制約により安全である。

ローカルで AWS Emulator に接続する場合は、`AWS_ENDPOINT_URL` を明示する。  
`AWS_ENDPOINT_URL` が未設定の場合、worker は AWS 本番の SQS / S3 endpoint に接続する。

```sh
. ./aws-emulator/env.sh   # リポジトリルートで読み込む
cd judge/worker
export AWS_DEFAULT_REGION=ap-northeast-1
export AWS_ENDPOINT_URL=https://127.0.0.1:9297
export JUDGE_SUBMISSIONS_QUEUE_NAME=judge-submissions
export JUDGE_DATABASE_URL='postgres://judge_user:judge_pass@localhost:5432/judge?sslmode=disable'
export JUDGE_STORAGE_BUCKET=judge-storage
cargo run
```

Rust の提出を判定するには、提出が使えるクレート（proconio、ac-library-rs など）を一度ビルドし、その出力先を `JUDGE_RUST_ENV_DIR` で渡す。未設定でも Rust は判定できるが、標準ライブラリしか使えない。`rustc` は PATH 上のものを使う（`JUDGE_RUSTC` で変更できる）。

```sh
make rust-env
export JUDGE_RUST_ENV_DIR="$PWD/../rust-env/target/judge-env"   # judge/worker から見たパス
```

C++ は PATH 上の `g++` でコンパイルする（`JUDGE_CXX` で変更できる）。macOS の `g++` は clang で `bits/stdc++.h` がないので、Homebrew の GCC を指定する。AtCoder Library を使うには、clone した ac-library を `JUDGE_CXX_INCLUDE_DIR` で渡す。

```sh
brew install gcc
git clone --depth 1 --branch v1.6 https://github.com/atcoder/ac-library.git ~/ac-library
export JUDGE_CXX=g++-14
export JUDGE_CXX_INCLUDE_DIR=~/ac-library
```

API と Worker は必ず AWS Emulator を明示指定する（実 AWS へフォールバックさせない）。

```sh
. ./aws-emulator/env.sh
export AWS_DEFAULT_REGION=ap-northeast-1
export AWS_ENDPOINT_URL=https://127.0.0.1:9297
export JUDGE_STORAGE_BUCKET=judge-storage
export JUDGE_SUBMISSIONS_QUEUE_NAME=judge-submissions
```

### 結果と配送の確認

認証済みで `POST /api/v1/problems/{id}/submissions` を実行後、Worker を起動し、`GET /api/v1/submissions/{submission_id}` の `status` が `pending` から `ac`、`wa`、`tle`、`re`、`ce`、`ie` のいずれかへ変わり、`score` と `judged_at` が更新されることを確認する。Worker を停止して S3 または PostgreSQL を一時的に到達不能にした場合、SQS メッセージは削除されず visibility timeout 後に再配信される。

同じメッセージをもう一度送っても、終端状態の提出は再判定されずケース別結果も重複しない。`submission_results` の `(submission_id, test_case_id)` 一意制約と、Worker の行ロックがこの保証を担う。

### 提出結果の詳細API

詳細取得APIでは、ソースコードとケース別結果も取得できる（読める人は下記）。

```sh
curl -s -b cookies.txt "http://localhost:8080/api/v1/submissions/${SUBMISSION_ID}"
```

レスポンスの `data` は従来の提出情報に加えて、次のような `case_results` を持つ。

```json
{
  "case_results": [
    {"test_case_id": 1, "status": "ac", "execution_time_ms": 12, "memory_kb": null},
    {"test_case_id": 2, "status": "wa", "execution_time_ms": 8, "memory_kb": null}
  ]
}
```

- `pending` / `running` は `case_results: []` を返す。完了まで同じAPIをポーリングする。
- 完了後は保存済みの実行ケースだけを `test_case_id` 昇順で返す。最初の失敗で判定が止まった場合、未実行ケースは含まれない。ケース実行前のIEも空配列になる。
- 未計測の実行時間・メモリ使用量は `null`。現在のWorkerはメモリ使用量を保存しないため `memory_kb` は `null` となる。
- 隠しテストを保護するため、入力・期待出力・標準出力・標準エラーは管理者にもこのAPIからは返さない。
- public な提出は未認証でも読める（ソースコードを含む）。private な提出は提出者と管理者だけが読め、それ以外は存在しない提出と同じ `404`。提出一覧・提出作成レスポンスの形式は従来どおり。

詳細APIのPostgreSQL統合テストは、ローカルのテスト用DBを指定して実行できる。テスト専用schemaへmigrationとfixtureを投入し、終了時にschemaを削除する。指定ユーザーにはschema・extension作成権限が必要。CIではPostgreSQL 16の専用サービスで毎回実行する。

```sh
cd backend
SUBMISSION_DETAILS_TEST_DATABASE_URL='postgres://judge_user:judge_pass@localhost:5432/judge?sslmode=disable' \
  go test ./internal/infra/postgres -run TestSubmissionDetailsPostgres -v
```

AWS Emulator へ投入する message body は `ExecutionJob` の JSON とする。problem mode は既存workerとの互換フィールドも含める。

```json
{
  "reference": {
    "kind": "submission",
    "id": "sub_local_001"
  },
  "executionMode": "problem",
  "submissionId": "sub_local_001",
  "language": "python",
  "sourceCodeKey": "submissions/sub_local_001/main.py",
  "testCasesKey": "problems/prob_001/testcases.json",
  "timeLimitMs": 1000,
  "problemExecution": {
    "testCasesKey": "problems/prob_001/testcases.json",
    "timeLimitMs": 1000
  }
}
```

判定結果は標準出力にも出すが、PostgreSQLの `submissions` と `submission_results` が正の結果の永続先である。

## 6. S3 の動作確認

AWS Emulator には `aws-emulator-init` が `judge-storage` bucket を作成する。  
`judge-worker` は `JUDGE_STORAGE_BUCKET` で指定された bucket から `sourceCodeKey` と `testCasesKey` を読む。

sample object を put/get する例（ホストの AWS CLI v2 を使う）:

```sh
. ./aws-emulator/env.sh
export AWS_ENDPOINT_URL=https://127.0.0.1:9297 AWS_DEFAULT_REGION=ap-northeast-1

printf 'print("hello")\n' | aws s3 cp \
  - \
  s3://judge-storage/submissions/sub_local_001/main.py

printf '[{"input":"hello\n","expectedOutput":"hello\n"}]\n' | \
  aws s3 cp \
  - \
  s3://judge-storage/problems/prob_001/testcases.json

aws s3 cp \
  s3://judge-storage/submissions/sub_local_001/main.py \
  -
```

SQS へメッセージを投入する例:

```sh
aws sqs send-message \
  --queue-url https://127.0.0.1:9297/000000000000/judge-submissions \
  --message-body '{
    "submissionId": "sub_local_001",
    "language": "python",
    "sourceCodeKey": "submissions/sub_local_001/main.py",
    "testCasesKey": "problems/prob_001/testcases.json",
    "timeLimitMs": 1000
  }'
```

`cargo run` した `judge-worker` が上記メッセージを受信すると、標準出力に判定結果 JSON を出す。

## 7. 設計上の位置づけ

この段階では DB テーブルを先に作り込まない。  
`users`, `problems`, `submissions`, `test_cases` などのスキーマは、API Server の責務、認証、認可、提出データの保存場所を設計してから追加する。

Queue は先に用意する。  
理由は、提出受付と判定実行を分離する設計境界を早い段階で確認できるためである。

## 8. Admission Control と冪等キー

提出・CodeRun 作成 API は共有の admission control を通じて制限されます。環境変数の詳細と挙動は [docs/admission-control.md](admission-control.md) を参照してください。PostgreSQL 統合テストを実行するには `ADMISSION_TEST_DATABASE_URL` を設定します。

```sh
cd backend
ADMISSION_TEST_DATABASE_URL='postgres://judge_user:judge_pass@localhost:5432/judge?sslmode=disable' \
  go test ./internal/infra/postgres -run 'TestAdmission|TestCodeRunOutbox' -v
```

## 9. Next.js フロントエンド（別プロセス）

フロントエンドは `frontend/` の独立した Next.js（App Router + TypeScript）プロジェクトです。Go API（`localhost:8080`）とは**別プロセス**で `localhost:3000` に起動し、Go は API のみを提供して静的ファイルは配信しません（画面は Next.js が配信します）。Node.js 20.9.0 以上 / npm 10 以上が必要です。

```sh
make frontend-install   # npm ci（exact lockfile）
make run-frontend       # http://localhost:3000/
```

ブラウザは `http://localhost:3000/api/:path*` だけを呼び、`frontend/next.config.ts` の rewrite がサーバー側で `API_SERVER_ORIGIN`（開発既定 `http://localhost:8080`）へ転送します。この変数は `NEXT_PUBLIC_` を付けないサーバー側専用の値で、ブラウザには公開されません。Google OAuth のコールバックも同じ rewrite を通すため、ローカルの `.env` では次を設定します。

```text
GOOGLE_OAUTH_REDIRECT_URL=http://localhost:3000/api/v1/auth/google/callback
AUTH_SUCCESS_REDIRECT_URL=http://localhost:3000/
API_SERVER_ORIGIN=http://localhost:8080
```

lint / 型チェック / ビルドは `make frontend-check` で実行できます。画面はプレースホルダーのみで、ライブラリ共有 UI は後続の PR で実装します。
