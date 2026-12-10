#!/usr/bin/env bash
set -euo pipefail

project_root="${1:-.}"

if [[ ! -d "$project_root" ]]; then
  echo "project_root not found: $project_root" >&2
  exit 2
fi

if ! command -v rg >/dev/null 2>&1; then
  echo "ripgrep (rg) is required" >&2
  exit 2
fi

fail=0

module_path=""
if [[ -f "$project_root/go.mod" ]]; then
  module_path="$(awk '$1=="module"{print $2; exit}' "$project_root/go.mod" 2>/dev/null || true)"
fi

check() {
  local glob="$1"
  local pattern="$2"
  local message="$3"

  if (cd "$project_root" && rg -n --glob "$glob" "$pattern" . >/dev/null); then
    echo "FAIL: $message" >&2
    (cd "$project_root" && rg -n --glob "$glob" "$pattern" . >&2) || true
    fail=1
  fi
}

check "internal/domain/**/*.go" "internal/application" "domain importing application"
check "internal/domain/**/*.go" "internal/infra" "domain importing infra"
check "internal/application/**/*.go" "internal/infra" "application importing infra"

domain_external="$(
  (cd "$project_root" && rg -n --glob "internal/domain/**/*.go" --glob "!**/*_test.go" "\"github.com/" .) \
    | rg -v "github.com/asaskevich/govalidator" \
    | { if [[ -n "$module_path" ]]; then rg -v "\"${module_path}/" || true; else cat; fi; } \
    || true
)"
if [[ -n "$domain_external" ]]; then
  echo "FAIL: domain production code importing external packages (allowed: github.com/asaskevich/govalidator)" >&2
  echo "$domain_external" >&2
  fail=1
fi

if [[ "$fail" -ne 0 ]]; then
  exit 1
fi

echo "OK: layer dependency rule satisfied"
