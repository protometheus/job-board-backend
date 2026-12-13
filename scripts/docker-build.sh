#!/bin/bash
# Build (and optionally push) the service image.
#
#   scripts/docker-build.sh [--push]
#
# Environment:
#   GCP_PROJECT_ID  required; the Artifact Registry project
#   GCP_REGION      default us-central1
#   IMAGE_TAG       default: the short git commit
# The Go version comes from go.mod, the single source of truth.
set -euo pipefail

cd "$(dirname "$0")/.."

: "${GCP_PROJECT_ID:?set GCP_PROJECT_ID}"
region="${GCP_REGION:-us-central1}"
tag="${IMAGE_TAG:-$(git rev-parse --short HEAD)}"
go_version="$(awk '/^go /{print $2}' go.mod)"
image="${region}-docker.pkg.dev/${GCP_PROJECT_ID}/job-board/backend:${tag}"

docker build --build-arg "GO_VERSION=${go_version}" -t "$image" .

if [ "${1:-}" = "--push" ]; then
  docker push "$image"
fi

echo "$image"
