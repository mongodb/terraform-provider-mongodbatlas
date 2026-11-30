# AWS Emulator

[AWS Emulator](https://docs.aws.amazon.com/emulator/latest/userguide/what-is-service.html) is a local emulator of the AWS APIs. We use it to cover the provider's `assume_role` credentials flow without an AWS account.

It only fits tests where the provider itself calls AWS. Acceptance and migration tests that declare `aws_*` resources do not qualify: those resources exist for Atlas to consume, and Atlas cannot reach an emulator running on your machine.

## What is covered

`TestAccAWSCredentials_AWSEmulator` in `internal/provider/aws_credentials_emulator_test.go` exercises `getAWSCredentials`, which is STS `AssumeRole` followed by Secrets Manager `GetSecretValue`. The emulator enforces IAM policies, so the role needs `secretsmanager:GetSecretValue` the same way it does in AWS.

## Prerequisites

- Docker.
- AWS CLI v2.
- About 2 GiB of memory for the container. The image build downloads the emulator package, roughly 200 MB.

## Run the emulator

```bash
./scripts/start-aws-emulator.sh
```

The script builds the image from `scripts/aws-emulator.Dockerfile` the first time, starts the container on port 9297, creates the IAM role and the secret, and prints the environment variables export block to copy.

The emulator keeps resources in memory. Rerun the script after restarting the container to recreate the role and secret.

## Run the test

The test is skipped unless `AWS_EMULATOR_ENDPOINT` is set, and it also requires `TF_ACC=1` like other acceptance tests.

```bash
export AWS_ACCESS_KEY_ID=...
export AWS_SECRET_ACCESS_KEY=...
export AWS_CA_BUNDLE="$HOME/.aws/emulator/9297/ca.pem"
export AWS_EMULATOR_ENDPOINT=https://127.0.0.1:9297
export AWS_EMULATOR_CA_BUNDLE="$AWS_CA_BUNDLE"
export AWS_EMULATOR_ROLE_ARN=arn:aws:iam::000000000000:role/atlas-test
export AWS_EMULATOR_SECRET_NAME=atlas/creds

TF_ACC=1 env -u TF_CLI_CONFIG_FILE go test ./internal/provider/ -run TestAccAWSCredentials_AWSEmulator -v -count=1
```

The credentials and CA bundle come from the script output, not from AWS.

## Stop the emulator

```bash
docker rm --force aws-emulator
```

## Limits

- Resources are lost on restart, so the script must recreate them.
- The emulated account is `000000000000`. Values returned by the emulator must never be used outside tests.
- The test is not wired into CI yet. Adding a job means building the image and starting the container before the test step.
- Emulator fidelity varies per service. Check the fidelity scores on the [releases page](https://github.com/aws/aws-emulator/releases) before extending this to other AWS calls.
