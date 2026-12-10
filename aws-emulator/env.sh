# Source from the repository root after `docker compose up -d`:
#   . ./aws-emulator/env.sh
# Points the AWS SDKs and CLI at the CA and per-run credentials that AWS Emulator
# wrote to ./.aws-emulator. Source it again after the emulator restarts.

AWS_EMULATOR_DIR="$PWD/.aws-emulator/9297"

if [ ! -f "$AWS_EMULATOR_DIR/emulator_credentials" ]; then
  echo "aws-emulator/env.sh: $AWS_EMULATOR_DIR not found; run 'docker compose up -d' from the repository root first" >&2
  unset AWS_EMULATOR_DIR
  return 1 2>/dev/null || exit 1
fi

export AWS_CA_BUNDLE="$AWS_EMULATOR_DIR/ca.pem"
export AWS_SHARED_CREDENTIALS_FILE="$AWS_EMULATOR_DIR/emulator_credentials"
export AWS_EC2_METADATA_DISABLED=true
unset AWS_ACCESS_KEY_ID AWS_SECRET_ACCESS_KEY AWS_SESSION_TOKEN AWS_PROFILE AWS_EMULATOR_DIR
