# Terraform CI/CD

## 目的

Terraform workflow（`.github/workflows/terraform.yml`）は、AWS dev 環境（`infra/aws/dev`）の構成を GitHub Actions から検証し、`main` に merge された変更を apply する。

```text
pull_request
  -> terraform fmt
  -> terraform validate
  -> tflint
  -> terraform plan

push to main
  -> terraform fmt
  -> terraform validate
  -> tflint
  -> terraform plan
  -> terraform apply
```

workflow が動くのは `infra/aws/dev/**` が変わったときだけ。アプリケーションのコードを `main` に merge しても再デプロイされない（[AWS dev 環境](../../infra/aws/dev/README.md#公開フロントエンドオプション)を参照）。

## 前提

CI の `terraform apply` は GitHub の runner 上で動くので、ローカルの state は使わず、S3 backend に state を置く。

state bucket は、Terraform が管理する `tag-judge-dev-artifacts-*` bucket とは別に、先に作っておく。state bucket と GitHub Actions 用の IAM role は [`infra/aws/bootstrap`](../../infra/aws/bootstrap/README.md) が作る。

## GitHub Actions variables

Repository variables に次を設定する。設定のコマンドは [AWS bootstrap](../../infra/aws/bootstrap/README.md#github-の-repository-variables-を設定する) を参照。

```text
AWS_ROLE_ARN=arn:aws:iam::148362482619:role/tag-judge-github-actions-terraform
TF_STATE_BUCKET=tag-judge-dev-terraform-state-148362482619-ap-northeast-1
```

公開エンドポイントとアラームの通知を使うときは、`API_DOMAIN_NAME`・`FRONTEND_DOMAIN_NAME`・`ALARM_SNS_TOPIC_ARN` も設定する（[AWS dev 環境](../../infra/aws/dev/README.md)を参照）。

## AWS IAM role

GitHub Actions は OIDC で AWS の role を assume する。access key と secret key は GitHub の secrets に置かない。

信頼ポリシーでは、この repository の `main` branch と pull request からの実行だけを許可する。

```json
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Effect": "Allow",
      "Principal": {
        "Federated": "arn:aws:iam::148362482619:oidc-provider/token.actions.githubusercontent.com"
      },
      "Action": "sts:AssumeRoleWithWebIdentity",
      "Condition": {
        "StringEquals": {
          "token.actions.githubusercontent.com:aud": "sts.amazonaws.com"
        },
        "StringLike": {
          "token.actions.githubusercontent.com:sub": [
            "repo:tagokoro/tag-judge:ref:refs/heads/main",
            "repo:tagokoro/tag-judge:pull_request"
          ]
        }
      }
    }
  ]
}
```

今の role には `AdministratorAccess` を付けている。`infra/aws/dev` が作成・更新するリソースだけを許可する policy に縮める（[AWS bootstrap](../../infra/aws/bootstrap/README.md#セキュリティ上の注意)を参照）。
