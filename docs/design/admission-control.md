# 受付制御と冪等キー

Submission と CodeRun の作成 API に実装している受付制御（admission control）の設計です。今後の拡張は issue #30 で扱います。

## 対象

- `POST /api/v1/problems/{problem_id}/submissions` と `POST /api/v1/code-runs` で共有する受付制御
- CodeRun の outbox による確実なジョブ送信（Submission の outbox と同じ仕組み）
- 両方の作成 API で使える、任意の `Idempotency-Key` ヘッダー

Rust worker は CodeRun の**実行**にまだ対応していません。API は CodeRun を受け付けて、ジョブを確実にキューへ送るところまでを行います。

## 上限

既定値は環境変数で変えられます。値は正の数でなければなりません。

| 上限 | 既定値 | 環境変数 |
| --- | --- | --- |
| ユーザーごとの受付件数 | 直近 60 秒で 10 件 | `ADMISSION_USER_RATE_LIMIT`・`ADMISSION_USER_RATE_WINDOW_SECONDS` |
| ユーザーごとの pending + running の件数 | 2 | `ADMISSION_USER_OUTSTANDING_LIMIT` |
| 全体の pending + running の件数 | 100 | `ADMISSION_GLOBAL_OUTSTANDING_LIMIT` |
| 受付ロックの待ち時間 | 5000 ms | `ADMISSION_LOCK_TIMEOUT_MS` |
| 冪等キーの最大長 | 255 | `IDEMPOTENCY_KEY_MAX_LENGTH` |

数えるのは受け付けた作成リクエストだけです。拒否したリクエストは行を作らないので、件数に入りません。

## 直列化

すべての作成処理は、短い `READ COMMITTED` トランザクションの中で、1 つのグローバルなロック行（`admission_control_lock`）を取ります。件数を数え直すクエリと実行レコードの INSERT より**前に**ロックを取るので、ユーザーごとのロックがなくても、複数の API プロセスにまたがって受付の判断が直列化されます。

3 つの上限（ユーザーごとの件数、ユーザーごとの実行中件数、全体の実行中件数）は**1 つのクエリ**でまとめて確かめます。そのため、ロックを持つ時間は件数の取得 1 往復と INSERT だけです。共有ロックがすべての受付を直列化するので、システム全体の受付の上限は、およそ「ロックを持つ時間あたり 1 件」になります。本番でこの上限に届いたら、ユーザーごとの確認をユーザーごとの advisory lock に分け、共有のロック行には全体の実行中件数の確認だけを残します。

ロックを持つトランザクションの中では、S3・SQS・ネットワークの操作を行いません。

- Submission は、受付のトランザクションの前にソースコードを保存します。
- CodeRun は、ロックの外で ID を予約し、その ID でソースの artifact を保存してから、そのキーを CodeRun と outbox をまとめて作る処理に渡します。受付の前に保存が失敗すれば、CodeRun も outbox の行も作られません。受付が拒否された場合や、既存のキーで冪等に再生した場合は、どの CodeRun からも参照されない artifact が残ることがあります。これは将来の掃除ジョブで消すまで残ります。

## HTTP の振る舞い

エラーは API 共通の JSON 形式で返します。

| 状況 | ステータス | エラーコード | Retry-After |
| --- | --- | --- | --- |
| ユーザーごとの件数の上限 | 429 | `USER_RATE_LIMIT_EXCEEDED` | 最も古いリクエストが期間から外れるまでの秒数 |
| ユーザーごとの実行中件数の上限 | 429 | `USER_OUTSTANDING_LIMIT_EXCEEDED` | 1（目安） |
| 全体の実行中件数の上限 | 503 | `GLOBAL_OUTSTANDING_LIMIT_EXCEEDED` | 5（目安） |
| DB のロック待ちの時間切れ・接続不可 | 503 | `TRANSIENT_DATABASE_ERROR` | 1 |
| 同じ冪等キーで内容が違う | 409 | `IDEMPOTENCY_KEY_CONFLICT` | なし |
| 空の冪等キー | 400 | `INVALID_IDEMPOTENCY_KEY` | なし |
| ソースの artifact の保存失敗 | 500 | `INTERNAL_ERROR` | なし |
| 想定外の内部エラー | 500 | `INTERNAL_ERROR` | なし |

成功を返すのは、トランザクションがコミットされた後だけです。クライアントが応答を受け取れなかったときは、同じ `Idempotency-Key` で再試行すれば、重複を作らずにコミット済みのレコードが返ります。

## 冪等キー

- キーは任意です。キーがなければ、再試行で重複が作られないことは保証しません。
- キーの範囲は、認証済みのユーザーと操作の名前空間（`submissions:create` または `code-runs:create`）の組です。
- サーバーは正規化したリクエスト本文のフィンガープリントを保存します。同じキーで同じフィンガープリントなら既存の実行を返し、違えば `409` を返します。
- キーは文字数で長さを確かめ、ログには出しません。空や空白だけのキーは、黙って冪等性を無効にせず `400` で拒否します。
- 今の実装ではキーを無期限に残します。保持期間の掃除はまだありません（早く消しすぎると、望まない重複を許してしまうため）。本番では `execution_idempotency_keys` の行数を監視し、テーブルや一意インデックスが大きくなる前に掃除ジョブを追加します。受付を拒否したときに残る artifact も同じ扱いです。

## CodeRun の outbox

CodeRun は `code_run_job_outbox` を使い、その publisher は Submission の publisher と一緒に起動します。publisher は SQS への送信を指数バックオフ（1 秒から最大 64 秒）で再試行し、`SendMessage` が成功した後にだけ送信済みにします。**試行回数の上限も DLQ もありません**。受け付けたレコードは、送信できるまで再試行し続けます。これで「受け付けた実行は失われない」ことを保証しますが、送信の健全性は監視が必要です。`dispatched_at IS NULL` かつ `last_error` がある行を警告の対象にし、未送信の滞留が増えたら障害として扱います。

## テスト

PostgreSQL の統合テストは `backend/internal/infra/postgres/admission_integration_test.go` にあります。実行ごとに専用の schema を使い、共有データを消しません。`ADMISSION_TEST_DATABASE_URL` を設定すると実行されます。

主に次を確かめます。

- 件数の上限のちょうど境目と、期間の移動
- Submission と CodeRun をまたいだ実行中件数
- 全体の上限とユーザーごとの上限の組み合わせ
- 拒否したときに実行レコードも outbox の行も残らないこと
- CodeRun の outbox の送信・再試行・メッセージの互換性
- 冪等な再生、内容の違いによる衝突、同じキーの同時呼び出し、上限に達しているときの再生
- 別々のユーザーの同時作成で、ユーザーごとと全体の実行中の枠がちょうど 1 つずつ使われること
- トランザクションの失敗で、実行レコード・outbox・冪等キーの行がまとめて戻ること
- Submission や CodeRun を消したときに冪等キーも消えること
- CodeRun のソースの事前保存：outbox のメッセージが事前に保存したキーを使い、保存が失敗したら CodeRun も outbox の行も作られないこと
