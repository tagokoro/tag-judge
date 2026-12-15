# AWS dev 環境（API・judge worker）

API は、Worker とは別の EC2 インスタンスで、専用の IAM role と inbound を閉じた security group で動きます。HTTP には、既定では SSM のポートフォワーディングで接続します。RDS・S3 bucket・SQS queue は Worker と共有します。オプションの公開 HTTPS エンドポイントは、インスタンスから外向きに接続する Cloudflare Tunnel を使い、インスタンス自体はインターネットに開きません。Next.js のフロントエンドも、同じインスタンスで同じ tunnel の後ろに、別のドメインで動かせます。

## リソース

- 提出コードとテストケースの artifact を置く S3 bucket
- SQS queue と dead-letter queue
- API の EC2 インスタンス（`judge-api`、フロントを公開するときは `judge-web` も）と IAM role
- Worker の EC2 インスタンス（`judge-worker`）と IAM role・instance profile
- inbound のルールを持たない security group
- CloudWatch のロググループとアラーム

EC2 には SSH ではなく AWS Systems Manager の Session Manager で入ります。

## API のデプロイの前提

plan の前に、デプロイ先のリージョンに Secrets Manager の secret `tag-judge/dev/api`（または `<project_name>/<environment>/api`）を作ります。

```json
{"DATABASE_URL": "postgresql://judge_api:<URL-encoded-password>@<RDS-host>:5432/judge?sslmode=verify-full&sslrootcert=/opt/tag-judge-api/rds-bundle.pem"}
```

既存の `judge` データベースには、アプリケーションのすべての migration と、専用のログイン `judge_api`（sessions、code runs、提出の snapshot、submission job outbox を含むアプリケーションのテーブル・シーケンスの権限）が必要です。この stack は DB のユーザー作成、権限の付与、migration、パスワードの変更を行いません。管理者や Worker の認証情報は使わないでください。Secrets Manager の暗号鍵は既定のものを使います。カスタマー管理の鍵を使うなら、範囲を絞った `kms:Decrypt` の付与が別に必要です。

共有の `scripts/configure_service_env.py` は URL をそのままコピーします。URL を組み立てたり、パスワードをエンコードしたり、DB のログインを選んだり、TLS のオプションを足したりはしません。ユーザー名・パスワードの予約文字はパーセントエンコードしてから保存し、実際の RDS endpoint と例にある TLS のパラメータを使ってください。API の CA bundle は `/opt/tag-judge-api/rds-bundle.pem` に入り、Worker はセットアップで設定したシステムの trust store を使います。DB の endpoint・ポート・データベース・パスワードを変えたときは、関係する secret の URL を更新します。

secret には `GOOGLE_OAUTH_CLIENT_ID`・`GOOGLE_OAUTH_CLIENT_SECRET`・`GOOGLE_OAUTH_REDIRECT_URL`（3 つまとめて設定する）と `AUTH_SUCCESS_REDIRECT_URL` も入れられます。入れなければ Google ログインは設定されません。SSM の tunnel 経由でブラウザからログインするなら、localhost の callback URL を使い、同じ URL を Google に登録します。`api_domain_name` を設定すると cookie に Secure が付きます。ブラウザはフロントの `/api/*` rewrite を通してしか API に届かないので、セッション cookie はフロントのドメインに付ける必要があります。公開フロントを使うときは、どちらの URL にも API ではなくフロントのドメインを使います。

```json
{
  "GOOGLE_OAUTH_REDIRECT_URL": "https://judge.tagokoro.dev/api/v1/auth/google/callback",
  "AUTH_SUCCESS_REDIRECT_URL": "https://judge.tagokoro.dev/"
}
```

その callback を Google Cloud にそのまま登録します。MCP サーバーの OAuth issuer（`PUBLIC_BASE_URL`）は、既定で `AUTH_SUCCESS_REDIRECT_URL` のオリジン（`https://judge.tagokoro.dev`）になります。OAuth の設定はインスタンスのプロビジョニング時に読みます。変えるときは secret を更新して設定のヘルパーを再実行し `systemctl restart judge-api` するか、インスタンスを作り直します。

開発用のヘッダー認証を使うときは、commit しないローカルの tfvars で `api_dev_header_auth = true` を明示します（既定は false）。認証が必要なエンドポイントを試すときは、DB にあるユーザーの ID を使います。API を公開するときは、ヘッダー認証を有効にしないでください。

cloud-init は、バージョンを固定してチェックサムを確かめた Go をダウンロードし、`repository_ref` の `backend/cmd/api` をビルドします。その ref はリモートの repository にある必要があります。サービスは `judge-api` ユーザーで動きます。root が所有する環境変数ファイルは Secrets Manager から mode `0600` で作られ、上の URL を使えば DB の TLS は RDS のホスト名と CA bundle を確かめます。secret は Terraform の state にも user data にも入りません。secret を変えたら、設定を再実行してサービスを再起動するか、API のインスタンスを作り直します。設定のヘルパーは `/opt/tag-judge-setup` に残ります。

## 公開 HTTPS エンドポイント（オプション）

既定は SSM だけです。公開のトラフィックは、リモート管理の Cloudflare Tunnel を通ります。API インスタンスの `cloudflared` が Cloudflare に外向きに接続し、Cloudflare がドメインの TLS を終端するので、ロードバランサーも ACM 証明書も inbound のポートもありません。Cloudflare は Terraform では管理しません。

1. Cloudflare のダッシュボード（Zero Trust → Networks → Tunnels）で `cloudflared` の tunnel を作り、token をコピーします。public hostname はまだ足しません。
2. token を API の secret `tag-judge/dev/api` に `CLOUDFLARE_TUNNEL_TOKEN` として入れます。cloud-init が `cloudflared-tunnel` サービス用に `/etc/tag-judge/cloudflared.env`（mode `0600`）に書き出します。token はログにも user data にも出ません。
3. commit しない tfvars でドメインを設定します。

   ```hcl
   api_domain_name = "judge-api.tagokoro.dev"
   ```

   `main` からの自動デプロイには、同じ値を GitHub Actions の repository variables に設定します。

   ```sh
   gh variable set API_DOMAIN_NAME --body "judge-api.tagokoro.dev"
   # アラームを通知するとき:
   gh variable set ALARM_SNS_TOPIC_ARN --body "arn:aws:sns:ap-northeast-1:123456789012:tag-judge-alerts"
   ```

4. apply の後、tunnel が healthy になったら public hostname を足します：`judge-api.tagokoro.dev` → `http://localhost:8080`。Cloudflare が proxy された DNS レコードを作ります。同じ名前の古い CNAME があれば先に消します。

「Always Use HTTPS」を有効にしておくと、Cloudflare が HTTP を HTTPS にリダイレクトします。有効のままにしてください。公開エンドポイントでは `api_dev_header_auth` を有効にしないでください。URL は `terraform output -raw api_public_url` で分かります。

apply の後、Session Manager で API を確かめます。

```sh
aws ssm start-session --target "$(terraform output -raw api_instance_id)"
```

API の EC2 で:

```sh
sudo cloud-init status --wait
sudo systemctl is-active judge-api
sudo stat -c '%a %U' /etc/tag-judge/api.env
sudo journalctl -u judge-api -n 50 --no-pager
curl -i http://localhost:8080/healthz
curl -i http://localhost:8080/api/v1/problems
```

`/healthz` は 204 を返しますが、DB は確かめません。問題の一覧は DB へのアクセスも確かめます。手元のマシンから使うときは、次を実行します（AWS CLI の Session Manager plugin と、ポートフォワーディングを始める権限が必要です）。

```sh
aws ssm start-session \
  --target "$(terraform output -raw api_instance_id)" \
  --document-name AWS-StartPortForwardingSession \
  --parameters '{"portNumber":["8080"],"localPortNumber":["8080"]}'
```

その後は `http://localhost:8080` を使います。インスタンスはパッケージのダウンロード、AWS API へのアクセス、tunnel のために public IP を使いますが、security group に inbound のルールはありません。

## 公開フロントエンド（オプション）

Next.js のフロントは API インスタンスで動き、その tunnel を共有するので、上の公開 API エンドポイントが必要です。API のドメインと並べて設定します。

```hcl
api_domain_name      = "judge-api.tagokoro.dev"
frontend_domain_name = "judge.tagokoro.dev"
```

```sh
gh variable set FRONTEND_DOMAIN_NAME --body "judge.tagokoro.dev"
```

tunnel に 2 つ目の public hostname を足します：`judge.tagokoro.dev` → `http://localhost:3000`。URL は `terraform output -raw frontend_public_url` で分かります。API の secret の Google OAuth の URL を、上で説明したとおりフロントのドメインに変えます。API には `PUBLIC_BASE_URL` としてフロントの URL も渡るので、MCP サーバーの OAuth メタデータは MCP クライアントが接続するドメインを示します。

cloud-init は、バージョンを固定してチェックサムを確かめた Node.js（`frontend_node_version`）をダウンロードし、`repository_ref` の `frontend/` を `API_SERVER_ORIGIN=http://127.0.0.1:8080` でビルドして（API への rewrite はビルド時に決まります）、`.next/standalone` を `judge-web` サービスとしてポート 3000 で動かします。ログは API のロググループの `<instance-id>-web` ストリームに入ります。`next build` は t3.small で API の横で動くので、cloud-init は先に 2 GB の swap ファイルを足します。ビルドが遅いか失敗するときは、大きな `api_instance_type` を使ってください。ドメインを設定すると API の user data が変わり、API インスタンスが作り直されます。その後に変えたときも同じです。ドメインを設定しなければ何も変わりません。

ビルドはサードパーティの npm のコードを実行するので、別の `judge-build` ユーザーで `frontend/` のコピーに対して、`npm ci --ignore-scripts` で、インスタンスメタデータサービスを遮断して（`IPAddressDeny=169.254.169.254`）実行します。`judge-web` も遮断されます。どちらも role の認証情報を読めず、API のバイナリにも触れません。CloudWatch agent はビルドの前に起動するので、ビルドが失敗しても API のログは送られます。フロントが応答しないときは `/var/log/cloud-init-output.log` を確かめてください。

フロントの変更を `main` に merge しても再デプロイされません。フロントは API と同じくインスタンスを作るときにだけビルドされ、デプロイの workflow は `infra/aws/dev/**` が変わったときだけ動きます。新しい `main` を出すには、利用の少ない時間に API インスタンスを作り直します（新しいインスタンスの tunnel がつながるまでサイトは止まります）。

```sh
terraform apply -replace=aws_instance.api
```

API の EC2 で:

```sh
sudo systemctl is-active judge-web
sudo tail -n 50 /var/log/tag-judge/web.log
curl -i http://localhost:3000/healthz
curl -i http://localhost:3000/
```

`/healthz` は API を呼ばずに 204 を返します。tunnel は `sudo systemctl is-active cloudflared-tunnel` と `sudo journalctl -u cloudflared-tunnel -n 50 --no-pager` で確かめます。

## Worker

Worker のインスタンスは、apt からビルドの依存を入れ、Terraform の変数 `isolate_git_ref` で固定した `ioi/isolate` をビルドします。Ubuntu の既定の apt リポジトリには、`judge-core` が使う `isolate` のパッケージがないためです。C++ の提出のために、変数 `ac_library_git_ref` で固定した AtCoder Library のヘッダーを `/usr/local/include/atcoder` に入れます。`g++` は `build-essential` に入っています。

### 必要なときだけ起動する

判定するものがない間、Worker のインスタンスは止まっています。Worker はジョブがないまま `worker_idle_shutdown_seconds`（既定 600）たつと終了し、systemd がインスタンスの電源を切って停止させます。API は、ジョブをキューに入れた直後と、キューにジョブが残っている間は 15 秒ごとに、インスタンスを起動します（Worker が終了する途中にキューに入ったジョブを拾うため）。停止中のインスタンスは EBS ボリュームの分だけ課金されます。

停止から起動して判定が始まるまで、30〜60 秒ほどかかります。セットアップは最初の起動でだけ行うので、2 回目以降の起動では何もビルドし直しません。API は `Name` タグ（`tag-judge-dev-worker`）で Worker を探し、そのタグのインスタンスだけを起動できます。Session Manager でのデバッグ中など、Worker を動かし続けたいときは `sudo systemctl stop judge-worker` を実行するか（手で止めた場合は電源を切りません）、`aws ec2 start-instances` で起動します。

### Worker を作り直すときの前提

既存の RDS の `judge` データベースには、アプリケーションの migration と、専用のログイン `judge_worker` とその権限が必要です。EC2 を作り直しても、新しいデータベースの初期化や DB のパスワードのリセットは行いません。

plan の前に、デプロイ先のリージョンに Secrets Manager の secret `tag-judge/dev/worker-db`（または `<project_name>/<environment>/worker-db`）を作ります。値の JSON には Worker の接続 URL をまるごと入れます。

```json
{"JUDGE_DATABASE_URL": "postgresql://judge_worker:<URL-encoded-password>@<RDS-host>:5432/judge?sslmode=require"}
```

RDS の管理者や API のパスワードではなく、Worker のパスワードを使います。secret の値を commit したり、Terraform の変数で渡したりしないでください。Terraform は secret のメタデータだけを読み、EC2 の role にこの secret へのアクセスを許可します。

EC2 のセットアップでは、cloud-init が OpenSSL のビルドの依存と RDS のルート証明書を入れ、インスタンスの role で secret を取得し、root だけが入れるディレクトリに `/etc/tag-judge/worker.env` を mode `0600` でアトミックに作ります。セットアップが成功してから Worker のサービスを起動します。secret の値は cloud-init のログにも EC2 の user data にも出ません。

サービスを再起動するたびに secret を読み直すわけではありません。Worker の DB のパスワードを変えたら、secret を更新して環境変数ファイルを作り直すか、EC2 を作り直します。RDS の管理者のパスワードのローテーションは、このログインとは関係ありません。

## デプロイ

```sh
cd infra/aws/dev
terraform init
terraform plan
terraform apply
```

plan に関係のない置き換えがないか確かめてください。Worker は `most_recent` の AMI を使っています。`infra/aws/dev` 以下の変更を `main` に merge すると、Terraform の自動 apply の workflow が動きます（[Terraform CI/CD](../../../docs/development/terraform-cicd.md)）。

API の環境変数ヘルパーは、ローカルで次のように確かめます。

```sh
python3 -B -m unittest discover -s infra/aws/dev/scripts -p 'test_*.py'
```

## 確認

`terraform apply` の後、Session Manager のシェルを開きます。Worker がすでに自分で停止していたら、先に `aws ec2 start-instances --instance-ids "$(terraform output -raw judge_worker_instance_id)"` で起動します。

```sh
aws ssm start-session --target "$(terraform output -raw judge_worker_instance_id)"
```

EC2 で、セットアップの完了とサービスの状態を確かめます。

```sh
sudo cloud-init status --wait
sudo systemctl is-active judge-worker
sudo stat -c '%a %U' /etc/tag-judge/worker.env
sudo journalctl -u judge-worker -n 50 --no-pager
```

サービスが active で、環境変数ファイルの所有者が root、mode が `600` なら正常です。認証情報を表示せず、ファイルのメタデータだけを確かめてください。

端から端までの確認は、[README](../../../README.md#提出して確認する) のとおり API から提出して行います。API は提出と不変なテストケースの snapshot を記録してからジョブを送ります。AC と WA の提出を提出詳細 API で確かめ、ケース別の結果と得点も見ます。これでコードの実行に加えて、結果の保存も確かめられます。

### スモークテスト

スモークテストは、実際の Python の提出で API → RDS/S3/SQS → Worker → RDS → API を通します。問題とテストケースを作り、AC を待って、問題を private に戻します。提出があると問題は削除できないので、問題・提出・artifact はテストの記録として残ります。SSM の tunnel 経由で、`api_dev_header_auth = true` のときだけ実行してください。UUID は DB にあるユーザーのものを使います。

```sh
infra/aws/dev/scripts/aws_submission_smoke_test.sh \
  http://localhost:8080 <existing-user-uuid>
```

公開エンドポイントではヘッダー認証を無効のままにします。公開の経路を確かめるときは、Google OAuth でログインしてセッション cookie を使います。スモークテストはデプロイ済みの DB を書き換え、動いている Worker が必要なので、意図して CI では実行しません。

## ログ・アラーム・DLQ からの復旧

API と Worker の stdout / stderr は `/tag-judge/dev/api` と `/tag-judge/dev/worker` に送られ、既定で 14 日間残ります。Terraform は、EC2 のステータスチェック、提出キューのメッセージの滞留時間、DLQ が空でないことのアラームを作ります。`alarm_sns_topic_arn` に既存の SNS topic を設定すると、アラームと復旧の通知を受け取れます。設定しなければ、アラームは CloudWatch で見られますが通知はされません。

DLQ のメッセージは、再投入する前に中身を確かめます。原因を直したら、生成されるコマンドで、受け取れるメッセージを元のキューに戻します。

```sh
terraform output -raw dlq_redrive_command
# コマンドを確かめてから実行する
```

SQS の redrive allow policy により、再投入先は提出のキューに限られます。再投入の間は、Worker のロググループとキュー・DLQ のメトリクスを見てください。
