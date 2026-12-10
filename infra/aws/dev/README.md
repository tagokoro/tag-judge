# AWS dev API and judge worker

The API runs on a separate EC2 instance with its own IAM role and an inbound-closed
security group. Access HTTP through SSM port forwarding by default. It shares the
existing RDS, S3 bucket and SQS queue with the worker. An optional public HTTPS
endpoint uses a Cloudflare Tunnel that the instance dials out to; the instance
itself is never opened to the internet. The Next.js frontend can run on the same
instance behind the same tunnel under its own domain.

## API deployment prerequisites

Before planning, create a Secrets Manager secret named `tag-judge/dev/api`
(or `<project_name>/<environment>/api`) in the deployment region:

```json
{"DATABASE_URL": "postgresql://judge_api:<URL-encoded-password>@<RDS-host>:5432/judge?sslmode=verify-full&sslrootcert=/opt/tag-judge-api/rds-bundle.pem"}
```

The existing `judge` database must have all application migrations and a dedicated
`judge_api` login with application table/sequence privileges, including sessions,
code runs, submission snapshots and the submission job outbox. This stack does not
create DB users or change passwords. Migrations are applied separately: the
`DB migrate` workflow (`.github/workflows/db-migrate.yml`) runs
`scripts/rds_migrate.sh up` as the RDS master user through an SSM port forward on
the API instance whenever `backend/db/migrations` changes on `main`, and warns
about tables `judge_api` has no privileges on. Grants for new tables belong in the
migration that creates them. Run `scripts/rds_migrate.sh status` (or `grants`)
locally to inspect the database. Do not use the administrator or worker
credentials in the API secret. Use the default Secrets Manager encryption
key; a customer-managed key needs a separate scoped `kms:Decrypt` grant.

The shared `scripts/configure_service_env.py` copies the complete URL unchanged;
it does not build URLs, encode passwords, choose a DB login, or add TLS options.
Percent-encode reserved characters in usernames/passwords before saving the URL.
Use the actual RDS endpoint and keep the TLS parameters shown in the examples.
The API CA bundle is installed at `/opt/tag-judge-api/rds-bundle.pem`; the worker
uses the system trust store configured during setup.

When migrating from the previous `{username, password}` format, update both
Secrets **before applying** this change. Old-format secrets are rejected. The
user-data changes can replace both EC2 instances; inspect the plan first. Existing
instances keep their old configuration until explicitly reconfigured or replaced.
Changing the DB endpoint, port, database, or password requires updating the URLs
in the affected Secrets.

The secret may also include `GOOGLE_OAUTH_CLIENT_ID`, `GOOGLE_OAUTH_CLIENT_SECRET`,
`GOOGLE_OAUTH_REDIRECT_URL` (supply all three together), and
`AUTH_SUCCESS_REDIRECT_URL`. Without these, Google login is not configured.
For browser login through the tunnel, use the localhost callback URL and register
the same URL with Google. When `api_domain_name` is configured, cookies are marked
Secure. Browsers reach the API only through the frontend's `/api/*` rewrite, so the
session cookie must be set on the frontend domain: with the public frontend, use the
frontend domain, not the API domain, for both URLs:

```json
{
  "GOOGLE_OAUTH_REDIRECT_URL": "https://judge.tagokoro.dev/api/v1/auth/google/callback",
  "AUTH_SUCCESS_REDIRECT_URL": "https://judge.tagokoro.dev/"
}
```

Register that exact callback in Google Cloud. With the MCP server, its OAuth issuer
(`PUBLIC_BASE_URL`) defaults to the origin of `AUTH_SUCCESS_REDIRECT_URL`
(`https://judge.tagokoro.dev`). OAuth settings are
read at instance provisioning time; rotate the secret and rerun the configuration
helper plus `systemctl restart judge-api`, or replace the instance.

For development header authentication, explicitly set `api_dev_header_auth = true`
in a local, uncommitted tfvars file. It defaults to false. Use an existing database
user ID when testing authenticated endpoints. Never enable header authentication
when exposing the API publicly.

Cloud-init downloads a pinned, checksum-verified Go release and builds
`backend/cmd/api` at `repository_ref`. The ref must be available in the remote
repository. The service runs as `judge-api`. Its root-owned environment file is
generated from Secrets Manager with mode `0600`; DB TLS verifies the RDS hostname
and CA bundle when the URL above is used. Secrets are not interpolated into Terraform state or user data.
Secret updates require rerunning configuration and restarting the service, or
recreating the API instance. Configuration helpers remain in `/opt/tag-judge-setup`.

## Optional public HTTPS endpoint

The default remains SSM-only. Public traffic goes through a remotely managed
Cloudflare Tunnel: `cloudflared` on the API instance dials out to Cloudflare, which
terminates TLS for the domain, so there is no load balancer, ACM certificate, or
inbound port. Terraform does not manage Cloudflare.

1. In the Cloudflare dashboard (Zero Trust → Networks → Tunnels), create a
   `cloudflared` tunnel and copy its token. Do not add public hostnames yet.
2. Add the token to the API secret `tag-judge/dev/api` as
   `CLOUDFLARE_TUNNEL_TOKEN`. Cloud-init writes it to
   `/etc/tag-judge/cloudflared.env` (mode `0600`) for the `cloudflared-tunnel`
   service; it is not printed or embedded in user data.
3. Set the domain in an uncommitted tfvars file:

   ```hcl
   api_domain_name = "judge-api.tagokoro.dev"
   ```

   For the automatic `main` deployment, configure the equivalent optional GitHub
   Actions repository variables:

   ```sh
   gh variable set API_DOMAIN_NAME --body "judge-api.tagokoro.dev"
   # Optional alarm notifications:
   gh variable set ALARM_SNS_TOPIC_ARN --body "arn:aws:sns:ap-northeast-1:123456789012:tag-judge-alerts"
   ```

4. After apply, once the tunnel shows as healthy, add a public hostname to it:
   `judge-api.tagokoro.dev` → `http://localhost:8080`. Cloudflare creates the
   proxied DNS record; delete any older CNAME for the same name first.

Cloudflare redirects HTTP to HTTPS when "Always Use HTTPS" is on; keep it on. Do
not enable `api_dev_header_auth` on a public endpoint. The final URL is available
as `terraform output -raw api_public_url`.

After a separately authorized apply, inspect the API through Session Manager:

```sh
aws ssm start-session --target "$(terraform output -raw api_instance_id)"
```

On the API EC2 instance:

```sh
sudo cloud-init status --wait
sudo systemctl is-active judge-api
sudo stat -c '%a %U' /etc/tag-judge/api.env
sudo journalctl -u judge-api -n 50 --no-pager
curl -i http://localhost:8080/healthz
curl -i http://localhost:8080/api/v1/problems
```

`/healthz` returns 204 but does not check the DB. The problems endpoint additionally
exercises database access. For local access, run this on your computer (requires
the AWS CLI Session Manager plugin and permission to start port forwarding):

```sh
aws ssm start-session \
  --target "$(terraform output -raw api_instance_id)" \
  --document-name AWS-StartPortForwardingSession \
  --parameters '{"portNumber":["8080"],"localPortNumber":["8080"]}'
```

Then use `http://localhost:8080`. The instance uses a public IP for
outbound package downloads, AWS API access, and the tunnel; its security group has
no inbound rules.

## Optional public frontend

The Next.js frontend runs on the API instance and shares its tunnel, so it needs
the public API endpoint above. Set the domain next to the API one:

```hcl
api_domain_name      = "judge-api.tagokoro.dev"
frontend_domain_name = "judge.tagokoro.dev"
```

```sh
gh variable set FRONTEND_DOMAIN_NAME --body "judge.tagokoro.dev"
```

Add a second public hostname to the tunnel: `judge.tagokoro.dev` →
`http://localhost:3000`. The URL is `terraform output -raw frontend_public_url`. Update the API secret's Google OAuth
URLs to the frontend domain as described above.
The API also gets `PUBLIC_BASE_URL` set to the frontend URL, so the MCP server's
OAuth metadata names the domain MCP clients connect to.

Cloud-init downloads a pinned, checksum-verified Node.js (`frontend_node_version`),
builds `frontend/` at `repository_ref` with `API_SERVER_ORIGIN=http://127.0.0.1:8080`
(the rewrites to the API are fixed at build time), and runs `.next/standalone` as the
`judge-web` service on port 3000. Its log goes to the API log group under the
`<instance-id>-web` stream. `next build` runs beside the API on a t3.small, so
cloud-init adds a 2 GB swap file first; use a larger `api_instance_type` if builds
are slow or fail. Setting the domain changes the API user data and replaces the API
instance, as does any later change to it; without the domain, nothing changes.

The build runs third-party npm code, so it runs as a separate `judge-build` user on
a copy of `frontend/`, with `npm ci --ignore-scripts`, and with the instance
metadata service blocked (`IPAddressDeny=169.254.169.254`); `judge-web` is blocked
from it too. Neither can read the role's credentials or touch the API binary. The
CloudWatch agent starts before the build, so a failed build still ships the API log;
check `/var/log/cloud-init-output.log` if the frontend does not respond.

Merging frontend changes to `main` does not redeploy them. The frontend, like the
API, is built only when the instance is created, and the deploy workflow runs only
for `infra/aws/dev/**` changes. To ship new `main`, replace the API instance in a
quiet window (the site is down until the new instance's tunnel connects):

```sh
terraform apply -replace=aws_instance.api
```

On the API EC2 instance:

```sh
sudo systemctl is-active judge-web
sudo tail -n 50 /var/log/tag-judge/web.log
curl -i http://localhost:3000/healthz
curl -i http://localhost:3000/
```

`/healthz` returns 204 without calling the API. Check the tunnel with
`sudo systemctl is-active cloudflared-tunnel` and
`sudo journalctl -u cloudflared-tunnel -n 50 --no-pager`.

## AWS submission smoke test

The smoke test exercises API -> RDS/S3/SQS -> Worker -> RDS -> API with a real
Python submission. It creates a problem and test case, waits for AC, and returns
the problem to private visibility. The problem, submission, and artifacts remain as
test evidence because submissions prevent problem deletion. Run it only through the
SSM tunnel with
`api_dev_header_auth = true`; the UUID must identify an existing database user.

```sh
infra/aws/dev/scripts/aws_submission_smoke_test.sh \
  http://localhost:8080 <existing-user-uuid>
```

Keep header authentication disabled for the public endpoint. For public-path verification,
log in through Google OAuth and use the session cookie instead. The smoke script is
intentionally not run by CI because it mutates the deployed database and requires a
live worker.

## Logs, alarms, and DLQ recovery

API and worker stdout/stderr are sent to `/tag-judge/dev/api` and
`/tag-judge/dev/worker` with 14-day retention by default. Terraform creates alarms
for EC2 status checks, submission queue age, and a non-empty DLQ. Set `alarm_sns_topic_arn` to an existing SNS topic to
receive alarm and recovery notifications; without it the alarms remain visible in
CloudWatch but do not notify.

Inspect the DLQ before replaying it. After fixing the cause, move available messages
back to the source queue with the generated command:

```sh
terraform output -raw dlq_redrive_command
# Review the command and then execute it.
```

The SQS redrive allow policy restricts replay to the submissions source queue. Watch
the worker log group and queue/DLQ metrics while replay is active.

Review the plan for unrelated replacements: the existing worker uses a
`most_recent` AMI. Merging changes under `infra/aws/dev` into `main` triggers
the repository's automatic Terraform apply workflow.

Local checks for the API environment helper:

```sh
python3 -B -m unittest discover -s infra/aws/dev/scripts -p 'test_*.py'
```

## Existing worker setup

This Terraform stack creates the smallest AWS environment needed to verify that the Rust judge worker can consume a job from SQS, read artifacts from S3, and run `judge-core` on EC2.

## Resources

- S3 bucket for source code and test case artifacts
- SQS queue and dead-letter queue
- IAM role and instance profile for the worker EC2 instance
- EC2 instance running `judge-worker` as a systemd service
- Security group with no inbound rules

The worker instance installs build dependencies from apt and builds `ioi/isolate` from the pinned `isolate_git_ref` Terraform variable. Ubuntu's default apt repositories do not provide the `isolate` package used by `judge-core`. For C++ submissions it installs the AtCoder Library headers from the pinned `ac_library_git_ref` variable into `/usr/local/include/atcoder`; `g++` comes from `build-essential`.

The EC2 instance is intended to be accessed through AWS Systems Manager Session Manager, not SSH.

### On-demand worker

The worker instance is stopped while there is nothing to judge. The worker
exits after `worker_idle_shutdown_seconds` (default 600) without a job, and
systemd then powers the instance off, which stops it. The API starts it again:
right after it queues a job, and every 15 seconds while the queue still holds
jobs (this catches a job queued while the worker was shutting down). A stopped
instance pays only for its EBS volume.

A start from stopped takes about 30-60 seconds before judging begins; setup
runs only on the first boot, so later starts do not rebuild anything. The API
finds the worker by its `Name` tag (`tag-judge-dev-worker`) and may start only
an instance with that tag. To keep the worker running, for example while
debugging over Session Manager, run `sudo systemctl stop judge-worker` (a
manual stop does not power off) or start it with `aws ec2 start-instances`.

## Deploy

### Worker recreation prerequisites

The existing RDS `judge` database must already have the application migrations
and the dedicated `judge_worker` login and grants. Recreating EC2 does not
initialize a new database or reset DB passwords.

Before planning, create a Secrets Manager secret named
`tag-judge/dev/worker-db` (or `<project_name>/<environment>/worker-db`) in the
deployment region. Its JSON value must contain the complete worker connection URL:

```json
{"JUDGE_DATABASE_URL": "postgresql://judge_worker:<URL-encoded-password>@<RDS-host>:5432/judge?sslmode=require"}
```

Use the worker password, not the RDS administrator or API password. Do not commit
the secret value or pass it through Terraform variables. Terraform reads only
the secret metadata and grants the EC2 role access to this specific secret.

During EC2 setup, cloud-init installs OpenSSL build dependencies and RDS root
certificates, fetches the secret using the instance role, then atomically creates
`/etc/tag-judge/worker.env` with mode `0600` inside a root-only directory. Only
after successful setup does it start the worker service. The secret value is not
printed to cloud-init logs or embedded in EC2 user data.

Secret changes are not fetched on every service restart. After changing the
worker DB password, update its secret and regenerate the environment file or
recreate EC2. RDS administrator password rotation is independent of this login.

### Plan and apply

```sh
cd infra/aws/dev
terraform init
terraform plan
terraform apply
```

## Verify

After `terraform apply`, open a Session Manager shell. If the worker has already
stopped itself, start it first with
`aws ec2 start-instances --instance-ids "$(terraform output -raw judge_worker_instance_id)"`.

```sh
aws ssm start-session --target "$(terraform output -raw judge_worker_instance_id)"
```

On EC2, check setup completion and service health:

```sh
sudo cloud-init status --wait
sudo systemctl is-active judge-worker
sudo stat -c '%a %U' /etc/tag-judge/worker.env
sudo journalctl -u judge-worker -n 50 --no-pager
```

The service should be active and the environment file should be owned by root
with mode `600`. Inspect file metadata rather than printing its credentials.

For end-to-end verification, create submissions through the API as described in
the [project README](../../../README.md). The API records the submission and
immutable test-case snapshot before dispatching a job. Verify an AC submission
and a WA submission using the submission-detail API, including case results and
scores. This verifies result persistence as well as code execution.
