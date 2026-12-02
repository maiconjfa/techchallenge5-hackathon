#!/usr/bin/env bash
# Provisiona SQS (fila + DLQ) e DynamoDB no LocalStack para desenvolvimento local.
# Executado pelo LocalStack no stage READY (precisa do bit de execucao).
set -euo pipefail

REGION="${AWS_DEFAULT_REGION:-us-east-1}"
ACCOUNT_ID="000000000000"
ENDPOINT="http://localhost:4566"

# ---------------------------------------------------------------------------
# SQS: DLQ + fila principal com redrive policy
# ---------------------------------------------------------------------------
awslocal sqs create-queue \
  --queue-name solidarytech-donations-dlq \
  --region "$REGION" >/dev/null

DLQ_ARN="$(awslocal sqs get-queue-attributes \
  --queue-url "$ENDPOINT/$ACCOUNT_ID/solidarytech-donations-dlq" \
  --attribute-names QueueArn \
  --query 'Attributes.QueueArn' \
  --output text)"

# create-queue e idempotente: retorna a URL se a fila ja existir.
awslocal sqs create-queue \
  --queue-name solidarytech-donations \
  --attributes "VisibilityTimeout=30,ReceiveMessageWaitTimeSeconds=20" \
  --region "$REGION" >/dev/null

# A RedrivePolicy e um JSON aninhado; usar set-queue-attributes evita o
# parser de shorthand do AWS CLI, que quebra com chaves e aspas.
awslocal sqs set-queue-attributes \
  --queue-url "$ENDPOINT/$ACCOUNT_ID/solidarytech-donations" \
  --attributes "{\"RedrivePolicy\":\"{\\\"deadLetterTargetArn\\\":\\\"$DLQ_ARN\\\",\\\"maxReceiveCount\\\":\\\"5\\\"}\"}" \
  --region "$REGION"

# ---------------------------------------------------------------------------
# DynamoDB: tabela + GSI por ngo_id
# ---------------------------------------------------------------------------
if ! awslocal dynamodb describe-table \
  --table-name SolidaryTechVolunteers \
  --region "$REGION" >/dev/null 2>&1; then
  awslocal dynamodb create-table \
    --cli-input-json '{
      "TableName": "SolidaryTechVolunteers",
      "AttributeDefinitions": [
        {"AttributeName": "volunteer_id", "AttributeType": "S"},
        {"AttributeName": "ngo_id", "AttributeType": "N"}
      ],
      "KeySchema": [
        {"AttributeName": "volunteer_id", "KeyType": "HASH"}
      ],
      "GlobalSecondaryIndexes": [
        {
          "IndexName": "ngo_id-index",
          "KeySchema": [
            {"AttributeName": "ngo_id", "KeyType": "HASH"}
          ],
          "Projection": {"ProjectionType": "ALL"}
        }
      ],
      "BillingMode": "PAY_PER_REQUEST"
    }' \
    --region "$REGION" >/dev/null
fi

echo "LocalStack inicializado: SQS solidarytech-donations (+DLQ) e DynamoDB SolidaryTechVolunteers."
