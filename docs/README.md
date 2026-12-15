# ドキュメント

Tag Judge の文書の目次と、文書を書くときのルールです。全体像は [README](../README.md) から読んでください。

## 目次

| 種類 | 文書 | 内容 |
| --- | --- | --- |
| 全体像 | [README](../README.md) | 機能、全体構成、判定パイプラインの設計、判定ルールと実行環境、最短の起動手順 |
| 手順 | [ローカル開発環境](development/local-development.md) | 外部依存の構成、Worker の言語環境、LocalStack の確認、統合テスト |
| 手順 | [Terraform CI/CD](development/terraform-cicd.md) | GitHub Actions からの plan / apply と OIDC の設定 |
| 手順 | [AWS bootstrap](../infra/aws/bootstrap/README.md) | Terraform の state bucket と CI 用 IAM role |
| 手順 | [AWS dev 環境](../infra/aws/dev/README.md) | API・Worker・フロントのデプロイ、公開エンドポイント、運用 |
| 手順 | [フロントエンド](../frontend/README.md) | ページ構成、認証、データの読み込み、起動とテスト |
| 設計 | [受付制御と冪等キー](design/admission-control.md) | レート制限、実行中件数の上限、Idempotency-Key、CodeRun の outbox |
| 設計 | [MCP サーバー](design/mcp-server.md) | `/mcp` と OAuth 2.1 の認可サーバー、tool 一覧 |
| 仕様 | [問題提出フロー](specs/problem-submission.md) | 問題と提出の公開範囲、提出結果、コード実行 |
| 仕様 | [ライブラリ共有](specs/library-sharing.md) | カテゴリ、Library、Version、提出 URL |
| 仕様 | [ユーザープロフィール](specs/user-profile.md) | ハンドル、プロフィールページ、外部リンク、アバター |
| リファレンス | [judge-core](reference/judge-core.md) | 判定エンジンの入出力と CLI |
| リファレンス | [OpenAPI](../backend/docs/openapi.yaml) | HTTP API の契約 |

## 書くときのルール

### 正は 1 か所に置く

同じことを複数の文書に書かない。別の文書で触れるときはリンクする。食い違ったときの優先順位は次のとおり。

1. コードと [OpenAPI](../backend/docs/openapi.yaml)
2. この目次に載っている文書

### どこに書くか

| 書きたいこと | 置き場所 |
| --- | --- |
| プロダクトの概要、全体構成、判定パイプラインの設計 | `README.md` |
| 手を動かす手順（起動、テスト、デプロイ） | `docs/development/`。Terraform の手順はそのディレクトリの `README.md` |
| 横断的な設計とその理由 | `docs/design/` |
| 機能の振る舞い（権限、公開範囲、画面、API の使い方） | `docs/specs/` |
| 入出力の形式など、引いて使う情報 | `docs/reference/` |
| コンポーネント固有の説明 | そのディレクトリの `README.md`（例：`frontend/README.md`） |
| 実装の計画（PR の分け方、作業の順序、ある時点の問題点） | PR の本文。リポジトリには残さない |

### 今の振る舞いを書く

- 文書には、`main` で今どう動くかを書く。「今回」「従来」「〜に変更する」のような、ある変更を前提にした書き方はしない。
- 決めたがまだ作っていないことは、「未実装」の節にまとめる。作らないと決めたことは「対象外」の節に書く。
- 振る舞いを変える PR では、同じ PR で関係する文書を直す。
- 役目を終えた文書は削除する。経緯は git の履歴で追う。

### 書き方

- 日本語で書く。コード、識別子、エラーコード、コマンドはそのまま書く。
- ファイル名は英小文字とハイフン（`kebab-case.md`）にする。
- 新しい文書を足したら、この目次に追加する。
