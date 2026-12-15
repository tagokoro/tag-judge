# Tag Judge

## ドキュメント

文書の目次と書くときのルールは [docs/README.md](docs/README.md) にある。文書を足す・直すときは必ず従う。要点は次のとおり。

- 正は 1 か所に置き、ほかからはリンクする。食い違ったらコードと OpenAPI（`backend/docs/openapi.yaml`）が正。
- 文書には `main` での今の振る舞いを書く。実装の計画（PR の分け方、作業の順序）は PR の本文に書き、リポジトリには残さない。
- 振る舞いを変える PR では、同じ PR で README・`docs/`・各ディレクトリの `README.md` の関係する箇所を直す。
- 日本語で書く。
