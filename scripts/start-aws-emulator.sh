#!/bin/bash

set -Eeou pipefail

# Starts a local AWS Emulator container and seeds the IAM role and secret used by
# TestAccAWSCredentials_AWSEmulator, then prints the environment variables needed to run it.
# The emulator keeps resources in memory, so rerun this script after restarting the container.
# See contributing/aws-emulator.md and https://docs.aws.amazon.com/emulator/latest/userguide/what-is-service.html

script_dir=$(dirname "${BASH_SOURCE[0]}")
port=${AWS_EMULATOR_PORT:-9297}
endpoint="https://127.0.0.1:${port}"
shared_dir="${HOME}/.aws/emulator"
role_name=${AWS_EMULATOR_ROLE_NAME:-atlas-test}
policy_name=atlas-secret-read
secret_name=${AWS_EMULATOR_SECRET_NAME:-atlas/creds}
container_name=aws-emulator
image_name=aws-emulator

if [[ $(uname -m) == "arm64" || $(uname -m) == "aarch64" ]]; then
  rpm=aws-emulator-aarch64.rpm
else
  rpm=aws-emulator-x86_64.rpm
fi

if ! docker image inspect "${image_name}" >/dev/null 2>&1; then
  echo "building ${image_name} image with ${rpm}"
  docker build --build-arg "AWS_EMULATOR_RPM=${rpm}" -t "${image_name}" -f "${script_dir}/aws-emulator.Dockerfile" "${script_dir}"
fi

mkdir -p "${shared_dir}"
docker rm --force "${container_name}" >/dev/null 2>&1 || true
docker run --detach --rm --name "${container_name}" --memory=2g --memory-swap=2g \
  -p "127.0.0.1:${port}:${port}" \
  -e HOME="${HOME}" -v "${shared_dir}:${shared_dir}" \
  "${image_name}" -p "${port}" >/dev/null

for _ in $(seq 1 60); do
  if curl --silent --fail --insecure "${endpoint}/__admin/health" >/dev/null 2>&1; then
    break
  fi
  sleep 1
done

credentials_file="${shared_dir}/${port}/emulator_credentials"
if [[ ! -f ${credentials_file} ]]; then
  echo "the emulator did not create ${credentials_file}" >&2
  exit 1
fi
export AWS_ACCESS_KEY_ID
export AWS_SECRET_ACCESS_KEY
AWS_ACCESS_KEY_ID=$(awk -F' = ' '/aws_access_key_id/ {print $2}' "${credentials_file}")
AWS_SECRET_ACCESS_KEY=$(awk -F' = ' '/aws_secret_access_key/ {print $2}' "${credentials_file}")
export AWS_ENDPOINT_URL="${endpoint}"
export AWS_CA_BUNDLE="${shared_dir}/${port}/ca.pem"
export AWS_REGION=us-east-1
export AWS_DEFAULT_REGION=us-east-1

if ! aws iam get-role --role-name "${role_name}" >/dev/null 2>&1; then
  aws iam create-role --role-name "${role_name}" --assume-role-policy-document '{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Principal":{"AWS":"*"},"Action":"sts:AssumeRole"}]}' >/dev/null
fi
aws iam put-role-policy --role-name "${role_name}" --policy-name "${policy_name}" \
  --policy-document '{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Action":"secretsmanager:GetSecretValue","Resource":"*"}]}' >/dev/null

if ! aws secretsmanager describe-secret --secret-id "${secret_name}" >/dev/null 2>&1; then
  aws secretsmanager create-secret --name "${secret_name}" \
    --secret-string '{"public_key":"emulator-public-key","private_key":"emulator-private-key"}' >/dev/null
fi

cat <<EOF
AWS Emulator is running at ${endpoint}. Export the following variables to run the test:

export AWS_ACCESS_KEY_ID=${AWS_ACCESS_KEY_ID}
export AWS_SECRET_ACCESS_KEY=${AWS_SECRET_ACCESS_KEY}
export AWS_CA_BUNDLE=${AWS_CA_BUNDLE}
export AWS_EMULATOR_ENDPOINT=${endpoint}
export AWS_EMULATOR_CA_BUNDLE=${AWS_CA_BUNDLE}
export AWS_EMULATOR_ROLE_ARN=arn:aws:iam::000000000000:role/${role_name}
export AWS_EMULATOR_SECRET_NAME=${secret_name}
EOF
