#!/usr/bin/env bash
# Create an OpenFGA store and model for the local compose stack.
set -euo pipefail
API="${OPENFGA_API_URL:-http://localhost:8082}"
MODEL="${1:-authorization/openfga-model/model.json}"
STORE="$(curl -fsS -X POST "$API/stores" -H 'Content-Type: application/json' -d '{"name":"iam-local"}' \
  | python3 -c 'import json,sys; print(json.load(sys.stdin)["id"])')"
MODEL_ID="$(curl -fsS -X POST "$API/stores/$STORE/authorization-models" \
  -H 'Content-Type: application/json' --data-binary "@$MODEL" \
  | python3 -c 'import json,sys; print(json.load(sys.stdin)["authorization_model_id"])')"
cat <<ENV
export OPENFGA_STORE_ID=$STORE
export OPENFGA_MODEL_ID=$MODEL_ID
ENV
