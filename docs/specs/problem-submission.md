# 問題提出フロー 仕様

問題の詳細ページ、問題への提出、提出結果の閲覧、任意の入力でのコード実行の仕様です。
受付制御（レート制限・Idempotency-Key・outbox）は [受付制御と冪等キー](../design/admission-control.md)、判定の流れは [README](../../README.md#ジャッジの設計)、HTTP API の詳細は [OpenAPI](../../backend/docs/openapi.yaml) を正とします。

## 目的

- public な問題と、自分が作った private な問題に提出できるようにする。
- private な問題への提出は、提出した本人だけが見られるようにする。
- public な問題への提出は、ソースコードも含めてだれでも見られるようにする。
- 任意の入力でコードを実行できるようにする（**未実装**。下記「未実装」を参照）。

## 決めたこと

| 論点 | 決定 |
| --- | --- |
| private の意味 | 下書き（draft）。作成者だけが見られ、公開前の確認のために作成者だけが提出できる |
| visibility の変更 | private / group → public の一方向だけ。**public から private / group には戻せない**（admin も不可） |
| 問題の閲覧 | public はだれでも（未ログイン含む）。private / group は作成者と admin のみ。それ以外は 404 |
| 提出 | public はログイン済みならだれでも。private / group は作成者のみ（admin も他人の private 問題には提出できない）。それ以外は 404 |
| group | グループ所属による権限は扱わず、private と同じ扱いにする |
| public 問題への提出 | ソースコードを含めてだれでも（未ログイン含む）閲覧できる |
| private 問題への提出 | 提出者本人と admin のみ。他人には 404。`/submissions/recent` や他人の一覧には出さない |
| 提出の可視性 | **提出した時点で決めて保存する**（`submissions.is_public`）。問題を後から公開しても、下書きの間の提出は非公開のまま |
| 公開後に問題が壊れていたら | 非公開には戻さず、問題文・テストケースを直す。公開停止の状態は作らない |
| コード実行 | 問題には紐づけない（既存の `code-runs` API）。問題ページのタブと単独ページ `/code-runs` の 2 か所に置く |

### visibility と提出の可視性

- `PATCH /problems/{id}` で、public の問題の visibility を private / group にしようとしたら 409 `PROBLEM_ALREADY_PUBLIC` を返す。public → public（変更なし）は通す。
- public にするには、テストケースが 1 件以上必要。
- visibility が狭まる方向に変わらないので、公開された提出のリンクや `/submissions/recent` が後から 404 になることはない。
- 提出の作成時に `is_public = (problem.visibility == 'public')` を入れ、以後は変えない。列の既定値は `false` で、値を入れ忘れたときに非公開になる側に倒す。
- 問題を読んでから提出を入れるまでの間に問題が公開されても、その提出は非公開になるだけで、公開すべきでない提出が公開されることはない。
- 提出のある問題は削除できない（`submissions.problem_id` に `ON DELETE` がない）ので、public の問題は実質ずっと残る。

## 権限の判定

判定は usecase の `backend/internal/usecase/problem_access.go` にまとめる。

| 関数 | 許可する actor |
| --- | --- |
| `canViewProblem` | 問題が public、作成者、admin |
| `canSubmitProblem` | 問題が public、作成者 |
| `canViewSubmission` | 提出が `is_public`、提出者、admin（問題の現在の visibility は見ない） |

- 見えない場合は存在しない場合と同じ 404 を返す（`PROBLEM_NOT_FOUND` / `SUBMISSION_NOT_FOUND`）。見えるが提出できないのは、admin が他人の private 問題に提出したときだけで、これも 404 にする。
- 1 件の取得は `FindByID` で取ってから上の関数で判定し、SQL には権限を持たせない。一覧は SQL で絞る（`ListPublic` は `visibility = 'public'`、`ListRecentPublic` は `s.is_public`）。
- 未ログインの actor はゼロ値の `auth.Actor` で表す。
- 管理系（`PATCH` / `DELETE /problems/{id}`、テストケースの CRUD）でも、見えない問題は 404 にする。見える問題（public）を作成者・admin 以外が管理しようとしたときは 403。

## API

| エンドポイント | 認証 | 振る舞い |
| --- | --- | --- |
| `GET /problems/{id}` | 任意 | 閲覧権限で判定。`samples` を含む |
| `PATCH /problems/{id}` | 必須 | public → private / group は 409 `PROBLEM_ALREADY_PUBLIC` |
| `POST /problems/{id}/submissions` | 必須 | 提出権限で判定。サイズ上限あり |
| `GET /submissions/{id}` | 任意 | 提出の閲覧権限で判定。見えなければ 404 |
| `GET /submissions` | 必須 | 自分の提出。`?problem_id=` で絞り込める |
| `POST /code-runs` | 必須 | サイズ上限あり |
| `GET /code-runs/{id}` | 必須 | 他人のものは 404 |

### `GET /problems/{id}` の `samples`

```json
{
  "id": 1, "title": "...", "statement": "...", "time_limit_ms": 2000, "memory_limit_kb": 262144,
  "visibility": "public", "created_by": "seed-author", "created_at": "...", "updated_at": "...",
  "samples": [{ "input": "1 2\n", "output": "3\n" }]
}
```

- `is_sample = true` のテストケースを id 順に返す。サンプルがなければ空配列。
- `samples` を付けるのは 1 件の取得だけ。一覧・作成・更新のレスポンスには付けない。
- `GET /problems/{id}/test-cases` は管理用（管理者のみ、非公開ケースと `score` を含む）。
- サンプルでないテストケースの中身はどこにも出さない。

### `GET /submissions/{id}` のレスポンス

```json
{
  "id": 10, "problem_id": 1, "problem_title": "A + B", "submitter": "alice",
  "language": "python", "source_code": "print(sum(map(int, input().split())))",
  "status": "ac", "score": 100, "is_public": true, "created_at": "...", "judged_at": "...",
  "compile_error": null,
  "case_results": [{ "test_case_id": 3, "status": "ac", "execution_time_ms": 12, "memory_kb": null }]
}
```

- `user_id` と `source_code_key`（内部のキー）は返さない。提出者はハンドル `submitter` で表す（ハンドルがなければ `null`）。
- `source_code` は API がストレージ（S3 / ローカル）から読む。
- `compile_error` は `ce` のときだけコンパイラ出力が入り、それ以外は `null`。
- `case_results` は `pending` / `running` の間は空配列。完了後は実行したケースだけを `test_case_id` の昇順で返す（最初の非 AC で打ち切るため、未実行のケースは含まない）。
- `case_results` は状態と時間だけで、入力・期待出力・stdout・stderr は admin にも返さない（非公開ケースの入力が漏れるため）。`memory_kb` は今は計測しないので `null`。

### サイズ上限

| 対象 | 上限 | エラー |
| --- | --- | --- |
| `source_code`（提出・実行） | 64 KiB（UTF-8 バイト数） | 400 `SOURCE_CODE_TOO_LARGE` |
| `stdin`（実行） | 128 KiB | 400 `STDIN_TOO_LARGE` |
| リクエスト body | 約 1.2 MiB（`6 × (64 KiB + 128 KiB) + 64 KiB`） | 400 `INVALID_REQUEST_BODY` |
| stdout / stderr（実行結果） | それぞれ 64 KiB | — |

- stdin は SQS メッセージ（上限 256 KiB）に入るので、JSON エスケープで膨らむ分を見込んで 128 KiB にする。
- 上限は定数（`domain.MaxExecutionSourceBytes` / `domain.MaxCodeRunStdinBytes`）にし、環境変数にはしない。
- body の上限は、すべて `\uXXXX` でエスケープされても通る大きさにし、超えたら不正な JSON と同じ 400 にする。デコード後の大きさは usecase が上の上限で確かめる。

### レート制限・時間制限

- 提出とコード実行は受付制御を共有する（1 ユーザー 60 秒に 10 件、実行中 2 件まで）。フロントは 429 の `Retry-After` を使って「n 秒後に再度お試しください」と出す。
- コード実行の時間制限は `CODE_RUN_TIME_LIMIT_MS`（既定 5000 ms）。問題の時間制限は使わない（問題に紐づけないため）。

## 画面

| URL | 内容 | 描画 |
| --- | --- | --- |
| `/problems/{id}` | 問題ページ。タブ：問題文 / 提出（`?tab=submit`） | 問題の取得は Server Component、タブの中身はクライアント |
| `/submissions/{id}` | 提出結果ページ | 初回は Server Component、判定中はクライアントでポーリング |

- 問題・提出が見つからない（または見えない）ときは共通の 404 ページを出す。「作成者だけ」などの文言は出さない。
- 問題一覧・自分の問題・提出一覧の各行から、`/problems/{id}` と `/submissions/{id}` にリンクする。

### 問題ページ `/problems/{id}`

- **問題文タブ**：タイトル、作成者（ハンドル）、時間・メモリ制限、private なら「private」バッジ、問題文（Markdown + KaTeX）、サンプル（入力・出力とコピー用ボタン）。
- **提出タブ**：言語（Python / Rust / C++）、エディタ、「提出」ボタン。
  - 提出は `Idempotency-Key`（クリックごとに新しい UUID、通信エラーで再試行するときは同じキー）を付けて送り、成功したら `/submissions/{id}` に移る。
  - エディタの下に、この問題への自分の提出（`GET /submissions?problem_id=`）を新しい順に出す。
  - 未ログインなら、エディタの代わりにログインの案内を出す。
  - 409 `PROBLEM_HAS_NO_TEST_CASES` は「この問題にはまだテストケースがないため提出できません」と出す。
- ソースは問題と言語ごとに `localStorage` に下書きとして保存し、最後に選んだ言語も覚える。読み書きの失敗は無視する。
- タブは URL の `?tab=submit` だけで持つ。切り替えは `history.replaceState` で URL を置き換える（履歴は積まない）。
- dev ヘッダー認証の actor はサーバーから見えないため、開発ビルドではサーバーで 404 だった問題・提出もブラウザ側で取り直す。本番ビルドはサーバーがそのまま 404 を返す。

### 提出結果ページ `/submissions/{id}`

- 問題（リンク）、提出者、言語、状態、得点、提出日時、ソースコード（読み取り専用のエディタ）、テストケースごとの結果、`ce` ならコンパイラ出力。
- 判定中（`pending` / `running`）の間だけポーリングする。間隔は 0.5 秒から 1.5 倍ずつ伸ばし、上限 3 秒。
- タブが非表示の間は止め、表示されたらすぐ 1 回取得する。ページを離れたら止める。
- 2 分たっても終わらないとき、3 回続けて失敗したとき、4xx が返ったときは止めて、「再読み込み」ボタンを出す。

## 未実装

コード実行は API（`POST /code-runs`・`GET /code-runs/{id}`）と outbox までできていて、Worker と画面がまだありません。

- **Worker**：今の Worker は SQS メッセージを提出のジョブ（`JudgeJob`）としてしか読めず、CodeRun のメッセージを受けると読み込みに失敗してプロセスが終了する。次のように直す。
  1. `reference.kind`（`submission` / `code_run`）でメッセージを分ける。API はすでに両方の形式で `reference` を送っている。
  2. 読めないメッセージでもプロセスを終了せず、ログに出して次に進む。削除はしないので、再配信を繰り返したあと DLQ に移る。
  3. `sourceCodeKey` のソースを `Runner::run`（`input = stdin`）で 1 回実行し、時間切れは `tle`、終了コード 0 以外は `re`、正常終了は `ac`（画面では「正常終了」）、runner の起動失敗などは `ie` にする。
  4. 提出と同じく `pending` / `running` のときだけ結果を書き込み、終了済みなら重複として何もせず削除する。stdout / stderr を UTF-8 の境界で 64 KiB に切り詰め、`execution_time_ms` を入れる。
  5. S3 や DB の一時的な失敗は、提出と同じくメッセージを残して再試行する。
- **SQS メッセージの大きさ**：今のメッセージは stdin を 2 か所（`stdin` と `stdinExecution.stdin`）に入れていて、改行や制御文字の多い入力では 128 KiB 以内でも 256 KiB を超えることがある。超えると送信が失敗し続け、CodeRun が `pending` のまま実行枠を占める。Worker を直すときに、stdin を 1 か所にしてエンコード後の大きさで確かめるか、stdin を S3 に置くかを決める。
- **画面**：
  - 問題ページの「コード実行」タブ（`?tab=run`）：エディタ、標準入力、「実行」ボタン、結果（状態・実行時間・stdout・stderr）。「サンプル n を入力」で標準入力にサンプルを入れ、そのまま実行したら stdout をサンプルの出力と比べて「一致 / 不一致」を出す。提出タブと同じソースを編集する。
  - 単独ページ `/code-runs`：同じ部品に自分の実行履歴（`GET /code-runs`）を加え、履歴の行を選ぶとそのときのソースと入力を読み込む。下書きは問題ページとは別のキーで保存する。ヘッダーに「コード実行」を足す。

## 対象外

- グループ所属による閲覧・提出の権限。
- 問題ごとの全員の提出一覧（`/submissions/recent` の `problem_id` での絞り込み）。
- 問題の作成・編集画面。作るときは、public にする操作に「公開すると非公開に戻せません」と表示する。
- 公開停止（archived）の状態。壊れた public 問題を隠す必要が出たら決める。
- コード実行のメモリ使用量の計測。
- 問題を削除したときの提出の扱い。
