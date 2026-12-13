#!/bin/bash
# Copy an Ollama model into the Cloud Storage bucket the Cloud Run sidecar mounts.
#
#   scripts/gcp-model-sync.sh [MODEL]
#
# MODEL defaults to the GCP_OLLAMA_MODEL repo variable, else qwen3:4b.
# Needs: ollama, gcloud (logged in) and gh.
# Environment (all optional):
#   MODEL_BUCKET  default: the GCP_MODEL_BUCKET repo variable
#   REPO          GitHub repo, default protometheus/job-board-backend
#
# Pulls the model into a temporary models folder (not ~/.ollama), so only that model
# is uploaded. Run it again whenever the model changes.
set -euo pipefail

REPO="${REPO:-protometheus/job-board-backend}"
var() { gh variable get "$1" --repo "$REPO" 2>/dev/null || true; }

MODEL="${1:-$(var GCP_OLLAMA_MODEL)}"
MODEL="${MODEL:-qwen3:4b}"
MODEL_BUCKET="${MODEL_BUCKET:-$(var GCP_MODEL_BUCKET)}"
: "${MODEL_BUCKET:?run scripts/gcp-bootstrap.sh first, or set MODEL_BUCKET}"

work="$(mktemp -d)"
port=11500
server=""
cleanup() { [ -z "$server" ] || kill "$server" 2>/dev/null || true; rm -rf "$work"; }
trap cleanup EXIT

echo "Pulling $MODEL into a temporary folder"
OLLAMA_MODELS="$work/ollama" OLLAMA_HOST="127.0.0.1:$port" ollama serve >"$work/serve.log" 2>&1 &
server=$!
for _ in $(seq 1 30); do
  curl -sf "http://127.0.0.1:$port/api/version" >/dev/null 2>&1 && break
  sleep 1
done
OLLAMA_HOST="127.0.0.1:$port" ollama pull "$MODEL"

echo "Uploading to gs://$MODEL_BUCKET/ollama"
gcloud storage rsync --recursive --delete-unmatched-destination-objects \
  "$work/ollama" "gs://$MODEL_BUCKET/ollama"

echo "Done. Deploy (push to main) so the sidecar serves $MODEL."
