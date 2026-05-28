#!/usr/bin/env bash
# Simulate a Meta inbound "Hello" webhook against a locally running server.
# Usage: PHONE_NUMBER_ID=<your id> ./scripts/test-webhook.sh "Hello"
set -euo pipefail

URL="${URL:-http://localhost:8080/webhook}"
PHONE_NUMBER_ID="${PHONE_NUMBER_ID:-REPLACE_WITH_PHONE_NUMBER_ID}"
FROM="${FROM:-919999999999}"
TEXT="${1:-Hello}"

curl -sS -X POST "$URL" \
  -H 'Content-Type: application/json' \
  -d "{
    \"object\": \"whatsapp_business_account\",
    \"entry\": [{
      \"id\": \"WABA_ID\",
      \"changes\": [{
        \"field\": \"messages\",
        \"value\": {
          \"messaging_product\": \"whatsapp\",
          \"metadata\": { \"display_phone_number\": \"15550000000\", \"phone_number_id\": \"$PHONE_NUMBER_ID\" },
          \"contacts\": [{ \"profile\": { \"name\": \"Tester\" }, \"wa_id\": \"$FROM\" }],
          \"messages\": [{
            \"from\": \"$FROM\",
            \"id\": \"wamid.TEST\",
            \"timestamp\": \"1700000000\",
            \"type\": \"text\",
            \"text\": { \"body\": \"$TEXT\" }
          }]
        }
      }]
    }]
  }"
echo
echo "(sent. Note: actually sending the reply needs a valid WHATSAPP_GRAPH_TOKEN + a whitelisted recipient.)"
