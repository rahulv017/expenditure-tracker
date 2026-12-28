#!/usr/bin/env bash
set -euo pipefail

fail() {
  printf '::error::%s\n' "$*" >&2
  exit 1
}

labels_json="${PR_LABELS_JSON:-[]}"
pr_number="${PR_NUMBER:-}"
head_sha="${PR_HEAD_SHA:-}"

if [[ ! "$pr_number" =~ ^[1-9][0-9]*$ ]]; then
  fail "PR_NUMBER must be a positive pull request number."
fi

sha_length="${#head_sha}"
if [[ ! "$head_sha" =~ ^[0-9a-f]+$ ]] || [[ "$sha_length" -ne 40 && "$sha_length" -ne 64 ]]; then
  fail "PR_HEAD_SHA must be a full lowercase 40-character (SHA-1) or 64-character (SHA-256) Git commit SHA."
fi

if ! jq -e 'type == "array" and all(type == "string")' >/dev/null 2>&1 <<<"$labels_json"; then
  fail "PR_LABELS_JSON must be a JSON array of label names."
fi

release_labels='["Patch Release","Minor Release","Major Release"]'
matched_labels="$(jq -r --argjson allowed "$release_labels" '.[] | select(. as $label | $allowed | index($label))' <<<"$labels_json")"
matched_count="$(printf '%s\n' "$matched_labels" | awk 'NF { count++ } END { print count + 0 }')"

if (( matched_count == 0 )); then
  fail "Pull request #${pr_number} must have exactly one release label: Patch Release, Minor Release, or Major Release. Found none."
fi

if (( matched_count > 1 )); then
  found_labels="$(printf '%s\n' "$matched_labels" | awk 'NF { printf "%s%s", separator, $0; separator = ", " }')"
  fail "Pull request #${pr_number} must have exactly one release label, but found: ${found_labels}."
fi

release_label="$matched_labels"

if ! git rev-parse --is-inside-work-tree >/dev/null 2>&1; then
  fail "This script must run inside a Git working tree with tags fetched."
fi

stable_tag_regex='^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$'
latest_tag="$(
  git tag --list --sort=-v:refname \
    | grep -E "$stable_tag_regex" \
    | awk 'NR == 1 { print }' \
    || true
)"

base_version="0.0.0"
if [[ -n "$latest_tag" ]]; then
  base_version="${latest_tag#v}"
fi

IFS='.' read -r major minor patch <<<"$base_version"

case "$release_label" in
  "Patch Release")
    patch=$((patch + 1))
    ;;
  "Minor Release")
    minor=$((minor + 1))
    patch=0
    ;;
  "Major Release")
    major=$((major + 1))
    minor=0
    patch=0
    ;;
  *)
    fail "Unsupported release label: ${release_label}"
    ;;
esac

next_version="v${major}.${minor}.${patch}"
short_sha="${head_sha:0:7}"
intermediate_tag="${next_version}-pr.${pr_number}+${short_sha}"

printf 'Release label: %s\n' "$release_label"
printf 'Base version: v%s\n' "$base_version"
printf 'Next release version: %s\n' "$next_version"
printf 'Intermediate tag: %s\n' "$intermediate_tag"

{
  printf 'release_label=%s\n' "$release_label"
  printf 'base_version=v%s\n' "$base_version"
  printf 'next_version=%s\n' "$next_version"
  printf 'intermediate_tag=%s\n' "$intermediate_tag"
  printf 'short_sha=%s\n' "$short_sha"
} >>"${GITHUB_OUTPUT:-/dev/stdout}"
