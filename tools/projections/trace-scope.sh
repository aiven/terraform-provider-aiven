#!/usr/bin/env bash
# Inventory both revisions before testing. A missing head trace must never
# decide whether we run the corresponding test on the base.
set -euo pipefail

base=$(git merge-base "$1" HEAD)
shared=(internal/acctest/script tools/projections .github/projections
  .github/workflows/{unit-tests,terraform-script-review}.yml)
all=false
git diff --quiet "$base" HEAD -- "${shared[@]}" || all=true

out=$(mktemp -d)
mkdir "$out/base" "$out/head"

# Resource reviews also work in PRs with no Markdown tests. Only pass
# resource names to the next job step, never a path supplied by the diff.
git diff --name-only --no-renames "$base" HEAD |
  sed -nE 's#^definitions/(aiven_[a-z0-9_]+)\.yml$#\1#p
           s#^docs/resources/([a-z0-9_]+)\.md$#aiven_\1#p
           s#^examples/resources/(aiven_[a-z0-9_]+)/.*#\1#p' |
  sort -u > "$out/resources"
if [[ -s "$out/resources" ]]; then
  echo "SCRIPT_RESOURCES=$out/resources"
fi

declare -A changed=() local_tests=()
for side in base head; do
  ref=$base
  [[ $side == head ]] && ref=HEAD
  while read -r file; do
    [[ $file =~ ^(internal/plugin/([a-zA-Z0-9_-]+/)*[a-zA-Z0-9_-]+)/testdata/[a-zA-Z0-9_.-]+\.md$ ]] || continue
    pkg=${BASH_REMATCH[1]}
    if ! $all && git diff --quiet "$base" HEAD -- "$pkg"; then
      continue
    fi
    changed[$pkg]=1
    # Live acceptance scripts provide expectations only.
    if [[ ! -v local_tests[$side/$pkg] ]]; then
      local_tests[$side/$pkg]=false
      if git grep -qF '.RunUnit(' "$ref" -- ":(glob)$pkg/*_test.go"; then
        local_tests[$side/$pkg]=true
        if [[ $side == base ]]; then
          echo "$pkg" >> "$out/packages"
        fi
      fi
    fi
    if [[ ${local_tests[$side/$pkg]} == true ]]; then
      mkdir -p "$out/$side/$pkg/testdata"
      printf missing > "$out/$side/$file.status"
    fi
  done < <(git ls-tree -r --name-only "$ref" -- internal/plugin)
done
if $all || (( ${#changed[@]} )); then
  echo "SCRIPT_TRACE_DIR=$out/head"
  echo "SCRIPT_BASE_TRACE_DIR=$out/base"
fi
