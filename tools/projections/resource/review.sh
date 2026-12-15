#!/usr/bin/env bash
# Both revisions supply executable providers. Only a local review runs the
# scripts here. Unit Tests already collects their traces separately.
set -euo pipefail

schema=false
if [[ $# == 3 && $1 == --schema ]]; then
  schema=true
  shift
  : "${SCRIPT_RESOURCES:?Expected a resource inventory}" "${REVIEW_DIR:?Expected a report directory}"
elif [[ $# != 4 || ! $3 =~ ^aiven_[a-z0-9_]+$ || ! $4 =~ ^internal/plugin/([[:alnum:]_-]+/)*[[:alnum:]_-]+$ ]]; then
  echo 'usage: task review-resource -- BASE HEAD RESOURCE PACKAGE_PATH' >&2
  exit 2
fi
before=$(git rev-parse --verify --end-of-options "$1^{commit}")
after=$(git rev-parse --verify --end-of-options "$2^{commit}")
before=$(git merge-base "$before" "$after")
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
export TF_CLI_CONFIG_FILE=/dev/null TF_ACC_TERRAFORM_PATH
TF_ACC_TERRAFORM_PATH=$(command -v terraform)
export CHECKPOINT_DISABLE=1 GOWORK=off SCRIPT_UPDATE=0
unset AIVEN_TOKEN AIVEN_PROJECT_NAME TF_LOG TF_LOG_PATH TF_DATA_DIR TF_PLUGIN_CACHE_DIR SCRIPT_SUMMARY SCRIPT_REVIEW_DATA
platform=$(go env GOOS GOARCH | paste -sd _ -)

prepare() {
  local rev=$1 dir=$2 pkg=${3:-}
  local install="$dir/mirror/registry.terraform.io/aiven/aiven/0.0.1/$platform"
  mkdir -p "$dir/src" "$dir/probe" "$dir/home" "$dir/traces" "$install"
  git archive "$rev" | tar -xf - -C "$dir/src"
  echo "Building ${rev:0:8}" >&2
  if ! task --dir "$dir/src" build > "$dir/build.log" 2>&1; then
    echo "Provider build failed for ${rev:0:8}" >&2
    if ! $schema; then cat "$dir/build.log" >&2; fi
    return 1
  fi
  ln -s "$dir/src/terraform-provider-aiven" "$install/terraform-provider-aiven_v0.0.1"
  cat > "$dir/local.tfrc" <<EOF
disable_checkpoint = true
provider_installation {
  filesystem_mirror {
    path = "$dir/mirror"
  }
}
EOF
  if [[ -n $pkg && -d "$dir/src/$pkg/testdata" ]] && grep -q '^  test-script:' "$dir/src/Taskfile.dist.yml"; then
    PKG_PATH="$pkg" SCRIPT_TRACE_DIR="$dir/traces" task --dir "$dir/src" test-script >&2
  fi
}

prepare "$before" "$work/before" "${4:-}"
prepare "$after" "$work/after" "${4:-}"
if $schema; then
  go run ./tools/projections/resource "$work" "$REVIEW_DIR" "$before" "$after" --schema "$SCRIPT_RESOURCES"
  exit
fi

# Keep the existing Projections viewers for step order, individual calls and plans.
out=$(mktemp -d "${REVIEW_DIR:-${TMPDIR:-/tmp}}/resource-review.XXXXXXXX")
SCRIPT_BASE_TRACE_DIR="$work/before/traces" SCRIPT_TRACE_DIR="$work/after/traces" \
  SCRIPT_HTML_DIR="$out" task review-scripts BASE="$before...$after" > "$out/terraform-scripts.md"
go run ./tools/projections/resource "$work" "$out" "$before" "$after" "$3" "$4"
echo "$out/review.html"
