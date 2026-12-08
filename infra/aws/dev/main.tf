terraform {
  required_version = ">= 1.6.0"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 5.0"
    }
  }
}

provider "aws" {
  region = var.aws_region
}

data "aws_caller_identity" "current" {}

data "aws_vpc" "default" {
  default = true
}

data "aws_subnets" "default" {
  filter {
    name   = "vpc-id"
    values = [data.aws_vpc.default.id]
  }

  filter {
    name   = "default-for-az"
    values = ["true"]
  }
}

data "aws_ami" "ubuntu" {
  most_recent = true
  owners      = ["099720109477"]

  filter {
    name   = "name"
    values = ["ubuntu/images/hvm-ssd-gp3/ubuntu-noble-24.04-amd64-server-*"]
  }

  filter {
    name   = "virtualization-type"
    values = ["hvm"]
  }

  filter {
    name   = "architecture"
    values = ["x86_64"]
  }
}

data "aws_secretsmanager_secret" "worker_db" {
  name = "${var.project_name}/${var.environment}/worker-db"
}

locals {
  name_prefix        = "${var.project_name}-${var.environment}"
  worker_name        = "${local.name_prefix}-worker"
  bucket_name        = "${var.project_name}-${var.environment}-artifacts-${data.aws_caller_identity.current.account_id}-${var.aws_region}"
  subnet_id          = coalesce(var.subnet_id, sort(data.aws_subnets.default.ids)[0])
  public_api_enabled = trimspace(var.api_domain_name == null ? "" : var.api_domain_name) != ""
  # The frontend shares the API instance's Cloudflare Tunnel; aws_instance.api
  # rejects a frontend domain without an API domain.
  frontend_requested = trimspace(var.frontend_domain_name == null ? "" : var.frontend_domain_name) != ""
  frontend_enabled   = local.public_api_enabled && local.frontend_requested
  alarm_actions      = var.alarm_sns_topic_arn == null || var.alarm_sns_topic_arn == "" ? [] : [var.alarm_sns_topic_arn]
}

resource "aws_s3_bucket" "artifacts" {
  bucket        = local.bucket_name
  force_destroy = var.force_destroy_artifacts_bucket

  tags = {
    Name        = "${local.name_prefix}-artifacts"
    Project     = var.project_name
    Environment = var.environment
  }
}

resource "aws_s3_bucket_public_access_block" "artifacts" {
  bucket = aws_s3_bucket.artifacts.id

  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

resource "aws_sqs_queue" "submissions_dlq" {
  name                      = "${local.name_prefix}-submissions-dlq"
  message_retention_seconds = 1209600

  tags = {
    Project     = var.project_name
    Environment = var.environment
  }
}

resource "aws_sqs_queue" "submissions" {
  name                       = "${local.name_prefix}-submissions"
  visibility_timeout_seconds = 30
  message_retention_seconds  = 345600
  receive_wait_time_seconds  = 20

  redrive_policy = jsonencode({
    deadLetterTargetArn = aws_sqs_queue.submissions_dlq.arn
    maxReceiveCount     = 3
  })

  tags = {
    Project     = var.project_name
    Environment = var.environment
  }
}

resource "aws_iam_role" "judge_worker" {
  name = "${local.name_prefix}-worker-role"

  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Effect = "Allow"
        Principal = {
          Service = "ec2.amazonaws.com"
        }
        Action = "sts:AssumeRole"
      }
    ]
  })

  tags = {
    Project     = var.project_name
    Environment = var.environment
  }
}

resource "aws_iam_role_policy" "judge_worker" {
  name = "${local.name_prefix}-worker-policy"
  role = aws_iam_role.judge_worker.id

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Sid    = "ReadArtifacts"
        Effect = "Allow"
        Action = [
          "s3:GetObject"
        ]
        Resource = "${aws_s3_bucket.artifacts.arn}/*"
      },
      {
        Sid    = "ConsumeSubmissionJobs"
        Effect = "Allow"
        Action = [
          "sqs:GetQueueUrl",
          "sqs:GetQueueAttributes",
          "sqs:ReceiveMessage",
          "sqs:ChangeMessageVisibility",
          "sqs:DeleteMessage"
        ]
        Resource = aws_sqs_queue.submissions.arn
      },
      {
        Sid      = "ReadWorkerDBCredentials"
        Effect   = "Allow"
        Action   = ["secretsmanager:GetSecretValue"]
        Resource = data.aws_secretsmanager_secret.worker_db.arn
      },
      {
        Sid      = "WriteWorkerLogs"
        Effect   = "Allow"
        Action   = ["logs:CreateLogStream", "logs:DescribeLogStreams", "logs:PutLogEvents"]
        Resource = "${aws_cloudwatch_log_group.worker.arn}:*"
      }
    ]
  })
}

resource "aws_iam_role_policy_attachment" "ssm_managed_instance_core" {
  role       = aws_iam_role.judge_worker.name
  policy_arn = "arn:aws:iam::aws:policy/AmazonSSMManagedInstanceCore"
}

resource "aws_iam_instance_profile" "judge_worker" {
  name = "${local.name_prefix}-worker-profile"
  role = aws_iam_role.judge_worker.name
}

resource "aws_security_group" "judge_worker" {
  name        = "${local.name_prefix}-worker-sg"
  description = "Security group for the judge worker EC2 instance"
  vpc_id      = data.aws_vpc.default.id

  egress {
    description = "Allow outbound access for package install, GitHub, AWS APIs, and SSM"
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
  }

  tags = {
    Name        = "${local.name_prefix}-worker-sg"
    Project     = var.project_name
    Environment = var.environment
  }
}

resource "aws_instance" "judge_worker" {
  depends_on = [
    aws_iam_role_policy.judge_worker,
    aws_iam_role_policy_attachment.ssm_managed_instance_core,
    aws_db_instance.default,
  ]

  ami                         = data.aws_ami.ubuntu.id
  instance_type               = var.instance_type
  subnet_id                   = local.subnet_id
  vpc_security_group_ids      = [aws_security_group.judge_worker.id]
  iam_instance_profile        = aws_iam_instance_profile.judge_worker.name
  associate_public_ip_address = true
  # The worker powers itself off when idle; the API starts it on demand.
  instance_initiated_shutdown_behavior = "stop"

  user_data = templatefile("${path.module}/user_data.sh.tftpl", {
    aws_region         = var.aws_region
    queue_name         = aws_sqs_queue.submissions.name
    bucket_name        = aws_s3_bucket.artifacts.bucket
    repository_url     = var.repository_url
    repository_ref     = var.repository_ref
    worker_user        = var.worker_user
    rust_toolchain     = var.rust_toolchain
    isolate_git_ref    = var.isolate_git_ref
    ac_library_git_ref = var.ac_library_git_ref
    db_secret_arn      = data.aws_secretsmanager_secret.worker_db.arn
    service_env_script = file("${path.module}/scripts/configure_service_env.py")
    log_group_name     = aws_cloudwatch_log_group.worker.name
    idle_seconds       = var.worker_idle_shutdown_seconds
  })

  user_data_replace_on_change = true

  root_block_device {
    volume_size = 20
    volume_type = "gp3"
    encrypted   = true
  }

  tags = {
    Name        = local.worker_name
    Project     = var.project_name
    Environment = var.environment
  }
}

resource "aws_security_group" "db" {
  name        = "${local.name_prefix}-db-sg"
  description = "Security group for DB"
  vpc_id      = data.aws_vpc.default.id

  ingress {
    description     = "Allow inbound access from judge_worker"
    from_port       = 5432
    to_port         = 5432
    protocol        = "tcp"
    security_groups = [aws_security_group.judge_worker.id]
  }

  ingress {
    description     = "Allow PostgreSQL from the API server"
    from_port       = 5432
    to_port         = 5432
    protocol        = "tcp"
    security_groups = [aws_security_group.api.id]
  }

  tags = {
    Name        = "${local.name_prefix}-db-sg"
    Project     = var.project_name
    Environment = var.environment
  }
}

resource "aws_db_subnet_group" "db" {
  name       = "${local.name_prefix}-db-subnet"
  subnet_ids = data.aws_subnets.default.ids
  tags = {
    Name        = "${local.name_prefix}-db-subnet"
    Project     = var.project_name
    Environment = var.environment
  }
}

resource "aws_db_instance" "default" {
  identifier                  = "${local.name_prefix}-db"
  db_name                     = "judge"
  manage_master_user_password = true
  storage_encrypted           = true
  instance_class              = "db.t4g.micro"
  allocated_storage           = 20
  storage_type                = "gp3"
  db_subnet_group_name        = aws_db_subnet_group.db.name
  vpc_security_group_ids      = [aws_security_group.db.id]
  engine                      = "postgres"
  engine_version              = "16"
  backup_retention_period     = 1
  skip_final_snapshot         = false
  final_snapshot_identifier   = "tag-judge-dev-db-final"
  publicly_accessible         = false
  multi_az                    = false
  username                    = "judge_admin"
}
