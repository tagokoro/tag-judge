# judge-core リファレンス

`judge-core`（`judge/core/`）は、提出コードと複数のテストケースを受け取り、判定結果を返す Rust 製の判定エンジンです。ライブラリとして `judge-worker` から呼ばれ、開発・デバッグ用に CLI も持ちます。

この文書は入出力の形式と CLI を扱います。各 verdict の条件、出力比較、Runner（direct / isolate）、Rust・C++ の実行環境と環境変数は [README の「判定ルールと実行環境」](../../README.md#判定ルールと実行環境) を正とします。

## 責務の境界

`judge-core` は Queue / DB / S3 / AWS を扱いません。ジョブの受信、artifact の取得、`caseIndex` と `testCaseId` の対応付け、得点の計算、結果の保存は `judge-worker` の責務です。

```text
judge-worker
  ├─ SQS からジョブを受け取る
  ├─ S3 から sourceCode と testCases を取得する
  ├─ judge-core に渡す
  └─ 結果を PostgreSQL に保存する

judge-core
  ├─ コンパイルする（Rust・C++）
  ├─ 各ケースを実行する
  ├─ 出力を比較する
  └─ verdict を返す
```

## 入力: JudgeRequest

| フィールド | 必須 | 説明 |
| --- | --- | --- |
| `language` | yes | `python`・`rust`・`cpp` のいずれか |
| `sourceCode` | yes | 提出コード（単一ファイル） |
| `timeLimitMs` | yes | 1 ケースあたりの制限時間 |
| `testCases` | yes | `TestCase` の配列。空なら `IE` |

`TestCase` は `input`（標準入力に渡す文字列）と `expectedOutput`（期待する標準出力）を持ちます。

```json
{
  "language": "python",
  "sourceCode": "print(sum(map(int, input().split())))",
  "timeLimitMs": 1000,
  "testCases": [
    { "input": "1 2\n", "expectedOutput": "3\n" },
    { "input": "10 20\n", "expectedOutput": "30\n" }
  ]
}
```

## 出力: JudgeResult

| フィールド | 説明 |
| --- | --- |
| `verdict` | 全体の判定。`AC`・`WA`・`TLE`・`RE`・`CE`・`IE` |
| `caseResults` | 実行したケースの結果。最初の非 `AC` で打ち切るため、未実行のケースは含まない。`CE` のときは空 |
| `message` | 補足メッセージ（省略可）。`CE` のときはコンパイラ出力（最大 64 KiB） |

`CaseResult` のフィールド:

| フィールド | 説明 |
| --- | --- |
| `caseIndex` | 0 始まりのケース番号 |
| `verdict` | そのケースの判定 |
| `runtimeMs` | 実行時間 |
| `stdout` / `stderr` | 実際の標準出力・標準エラー |
| `message` | 補足メッセージ（省略可） |

```json
{
  "verdict": "AC",
  "caseResults": [
    {
      "caseIndex": 0,
      "verdict": "AC",
      "runtimeMs": 20,
      "stdout": "3\n",
      "stderr": "",
      "message": "Accepted on case 0"
    }
  ],
  "message": "Accepted"
}
```

## CLI

```sh
cd judge/core
cargo run -- examples/requests/ac.json
```

JSON ファイルを `JudgeRequest` として読み、`JudgeResult` を標準出力に出します。Linux では CLI も既定で isolate を使います。`examples/requests/` には、各 verdict と言語のサンプル（`ac`・`wa`・`tle`・`re`・`rust_ac`・`rust_ce`・`rust_proconio`・`cpp_ac`・`cpp_acl`・`cpp_ce`）があります。

## コードの構成

| ファイル | 責務 |
| --- | --- |
| `src/lib.rs` | ライブラリの入口 |
| `src/main.rs` | CLI の入口 |
| `src/models.rs` | `JudgeRequest`・`JudgeResult`・`TestCase`・`CaseResult`・`Language`・`Verdict` |
| `src/judge.rs` | コンパイル、ケースの順次実行、全体 verdict の決定 |
| `src/compare.rs` | 出力比較 |
| `src/runner/mod.rs` | `Runner` トレイト（`compile` と `run`）と OS ごとの既定 |
| `src/runner/rust.rs`・`cpp.rs` | Rust・C++ のコンパイル設定 |
| `src/runner/direct/` | 一時ディレクトリで直接実行する開発用 Runner |
| `src/runner/isolate/` | isolate の box 内でコンパイル・実行する Runner |

## 未対応

Special Judge、浮動小数点の許容誤差、インタラクティブ問題、部分点、メモリ使用量の計測と MLE の分類、出力量の制限。
