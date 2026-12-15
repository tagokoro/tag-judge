# AWS bootstrap

Terraform の GitHub Actions workflow を動かす前に必要な AWS のリソースを作る stack です。workflow の流れは [Terraform CI/CD](../../../docs/development/terraform-cicd.md) を参照してください。

## 作るもの

- Terraform の remote state を置く S3 bucket
- GitHub Actions の OIDC provider
- GitHub Actions が assume する IAM role

## 分けている理由

`infra/aws/dev` とは意図して分けています。`dev` は API・Worker などのリソースを管理し、`bootstrap` は GitHub Actions がその `dev` を管理できるようにします。state bucket と IAM role がなければ、GitHub Actions は S3 backend で `terraform init` を実行できません。

```text
ローカルのマシン
  -> terraform apply infra/aws/bootstrap
  -> state bucket と GitHub Actions 用の role を作る

GitHub Actions
  -> OIDC でその role を assume する
  -> infra/aws/dev を terraform plan / apply する
```

## Apply

AWS の認証を済ませたローカルのマシンから一度だけ実行します。

```sh
cd infra/aws/bootstrap
terraform init
terraform fmt
terraform validate
terraform plan
terraform apply
```

## GitHub の repository variables を設定する

apply の後、次の repository variables を設定します。

```sh
gh variable set AWS_ROLE_ARN --body "$(terraform output -raw github_actions_role_arn)"
gh variable set TF_STATE_BUCKET --body "$(terraform output -raw terraform_state_bucket_name)"
```

## セキュリティ上の注意

今の Terraform 用の role には、`github_actions_policy_arns` で `AdministratorAccess` を付けています。最初の AWS へのデプロイで、端から端までの経路を早く確かめるためです。stack が落ち着いたら、`infra/aws/dev` が管理するリソースだけを許可する狭い policy に置き換えます。
