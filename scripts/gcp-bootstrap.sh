#!/bin/bash
# One-time (idempotent) GCP setup for the private Cloud Run deployment.
#
#   scripts/gcp-bootstrap.sh
#
# Needs: gcloud (logged in as a user who can create projects and link billing) and gh.
# Environment (all optional):
#   PROJECT_ID       existing or new project id (default: GCP_PROJECT_ID repo variable, else generated)
#   BILLING_ACCOUNT  required only when several open billing accounts exist
#   REGION           default us-central1
#   REPO             GitHub repo, default protometheus/job-board-backend
#   OLLAMA_MODEL     model the review sidecar serves (default: GCP_OLLAMA_MODEL repo variable, else qwen3:4b)
# Run it again after the first deploy: it then grants the invoker role on the service.
#
# Creates no keys. GitHub Actions authenticates through Workload Identity Federation,
# limited to pushes to main of $REPO. The Cloud Run service itself stays private.
# Afterwards run scripts/gcp-model-sync.sh once to put the model weights in the bucket.
set -euo pipefail

REPO="${REPO:-protometheus/job-board-backend}"
REGION="${REGION:-us-central1}"
SERVICE=job-board-backend
POOL=github
PROVIDER=github-actions
AR_REPO=job-board
DEFAULT_MODEL=qwen3:4b

PROJECT_ID="${PROJECT_ID:-$(gh variable get GCP_PROJECT_ID --repo "$REPO" 2>/dev/null || true)}"
PROJECT_ID="${PROJECT_ID:-job-board-$(openssl rand -hex 3)}"
USER_ACCOUNT="$(gcloud config get-value account 2>/dev/null)"

echo "Project: $PROJECT_ID  Region: $REGION  User: $USER_ACCOUNT"

if ! gcloud projects describe "$PROJECT_ID" >/dev/null 2>&1; then
  gcloud projects create "$PROJECT_ID" --name "job-board"
fi

if [ -z "$(gcloud billing projects describe "$PROJECT_ID" --format 'value(billingAccountName)')" ]; then
  if [ -z "${BILLING_ACCOUNT:-}" ]; then
    accounts="$(gcloud billing accounts list --filter open=true --format 'value(name)')"
    [ "$(echo "$accounts" | grep -c .)" = 1 ] || { echo "Set BILLING_ACCOUNT (open accounts: $accounts)"; exit 1; }
    BILLING_ACCOUNT="$accounts"
  fi
  gcloud billing projects link "$PROJECT_ID" --billing-account "$BILLING_ACCOUNT"
fi

gcloud config set project "$PROJECT_ID" >/dev/null
gcloud services enable run.googleapis.com artifactregistry.googleapis.com iam.googleapis.com \
  iamcredentials.googleapis.com sts.googleapis.com cloudresourcemanager.googleapis.com \
  storage.googleapis.com billingbudgets.googleapis.com

PROJECT_NUMBER="$(gcloud projects describe "$PROJECT_ID" --format 'value(projectNumber)')"

if ! gcloud artifacts repositories describe "$AR_REPO" --location "$REGION" >/dev/null 2>&1; then
  gcloud artifacts repositories create "$AR_REPO" --repository-format docker --location "$REGION" \
    --description "Job board backend images"
fi

ensure_sa() { # name display
  gcloud iam service-accounts describe "$1@$PROJECT_ID.iam.gserviceaccount.com" >/dev/null 2>&1 ||
    gcloud iam service-accounts create "$1" --display-name "$2"
}
ensure_sa job-board-deploy "Job board CI deployer"
ensure_sa job-board-runtime "Job board Cloud Run runtime (reads the model bucket only)"
ensure_sa job-board-invoker "Job board private-service caller"
DEPLOY_SA="job-board-deploy@$PROJECT_ID.iam.gserviceaccount.com"
RUNTIME_SA="job-board-runtime@$PROJECT_ID.iam.gserviceaccount.com"
INVOKER_SA="job-board-invoker@$PROJECT_ID.iam.gserviceaccount.com"

quiet() { "$@" >/dev/null; }
quiet gcloud projects add-iam-policy-binding "$PROJECT_ID" --member "serviceAccount:$DEPLOY_SA" \
  --role roles/run.developer --condition None
quiet gcloud artifacts repositories add-iam-policy-binding "$AR_REPO" --location "$REGION" \
  --member "serviceAccount:$DEPLOY_SA" --role roles/artifactregistry.writer
quiet gcloud iam service-accounts add-iam-policy-binding "$RUNTIME_SA" \
  --member "serviceAccount:$DEPLOY_SA" --role roles/iam.serviceAccountUser

# The review model's weights live in a private bucket the sidecar mounts read-only.
# Standard storage in us-central1, us-east1 or us-west1 stays inside the 5 GB free tier.
MODEL_BUCKET="$PROJECT_ID-models"
if ! gcloud storage buckets describe "gs://$MODEL_BUCKET" >/dev/null 2>&1; then
  gcloud storage buckets create "gs://$MODEL_BUCKET" --location "$REGION" \
    --default-storage-class standard --uniform-bucket-level-access --public-access-prevention
fi
quiet gcloud storage buckets add-iam-policy-binding "gs://$MODEL_BUCKET" \
  --member "serviceAccount:$RUNTIME_SA" --role roles/storage.objectViewer

# A $1 budget alert on the project: free, and warns before the free tier is exceeded.
BILLING_ID="$(gcloud billing projects describe "$PROJECT_ID" --format 'value(billingAccountName)')"
BILLING_ID="${BILLING_ID#billingAccounts/}"
if [ -z "$(gcloud billing budgets list --billing-account "$BILLING_ID" \
  --filter 'displayName=job-board-free-tier' --format 'value(name)' 2>/dev/null)" ]; then
  gcloud billing budgets create --billing-account "$BILLING_ID" --display-name job-board-free-tier \
    --budget-amount 1USD --filter-projects "projects/$PROJECT_ID" --threshold-rule percent=1.0 >/dev/null ||
    echo "Could not create the budget alert (needs billing admin); create a \$1 budget by hand."
fi

# Workload Identity Federation: only pushes to main of $REPO may act as the deploy account.
gcloud iam workload-identity-pools describe "$POOL" --location global >/dev/null 2>&1 ||
  gcloud iam workload-identity-pools create "$POOL" --location global --display-name "GitHub"
gcloud iam workload-identity-pools providers describe "$PROVIDER" --location global \
  --workload-identity-pool "$POOL" >/dev/null 2>&1 ||
  gcloud iam workload-identity-pools providers create-oidc "$PROVIDER" --location global \
    --workload-identity-pool "$POOL" --issuer-uri https://token.actions.githubusercontent.com \
    --attribute-mapping "google.subject=assertion.sub,attribute.repository=assertion.repository,attribute.ref=assertion.ref" \
    --attribute-condition "assertion.repository=='$REPO' && assertion.ref=='refs/heads/main'"
POOL_NAME="projects/$PROJECT_NUMBER/locations/global/workloadIdentityPools/$POOL"
quiet gcloud iam service-accounts add-iam-policy-binding "$DEPLOY_SA" \
  --member "principalSet://iam.googleapis.com/$POOL_NAME/attribute.repository/$REPO" \
  --role roles/iam.workloadIdentityUser

# The user may mint tokens for the invoker account (no keys); nothing broader.
quiet gcloud iam service-accounts add-iam-policy-binding "$INVOKER_SA" \
  --member "user:$USER_ACCOUNT" --role roles/iam.serviceAccountTokenCreator

# The deploy account mints the invoker's token for the post-deploy live tests (scripts/live-test.sh).
quiet gcloud iam service-accounts add-iam-policy-binding "$INVOKER_SA" \
  --member "serviceAccount:$DEPLOY_SA" --role roles/iam.serviceAccountTokenCreator

# The service exists only after the first deploy; then the invoker account may call it.
if gcloud run services describe "$SERVICE" --region "$REGION" >/dev/null 2>&1; then
  quiet gcloud run services add-iam-policy-binding "$SERVICE" --region "$REGION" \
    --member "serviceAccount:$INVOKER_SA" --role roles/run.invoker
else
  echo "Service not deployed yet: run this script again after the first deploy to grant run.invoker."
fi

set_var() { gh variable set "$1" --repo "$REPO" --body "$2"; }
set_var GCP_PROJECT_ID "$PROJECT_ID"
set_var GCP_REGION "$REGION"
set_var GCP_WIF_PROVIDER "$POOL_NAME/providers/$PROVIDER"
set_var GCP_DEPLOY_SA "$DEPLOY_SA"
set_var GCP_RUNTIME_SA "$RUNTIME_SA"
set_var GCP_INVOKER_SA "$INVOKER_SA"
set_var GCP_LIVE_TESTS 1
set_var GCP_MODEL_BUCKET "$MODEL_BUCKET"
set_var GCP_OLLAMA_MODEL "${OLLAMA_MODEL:-$(gh variable get GCP_OLLAMA_MODEL --repo "$REPO" 2>/dev/null || echo "$DEFAULT_MODEL")}"
set_var GCP_SERVICE_HOST "$SERVICE-$PROJECT_NUMBER.$REGION.run.app"

echo "Done. Service URL will be https://$SERVICE-$PROJECT_NUMBER.$REGION.run.app"
