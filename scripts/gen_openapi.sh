#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
svc_root="$(cd "$script_dir/.." && pwd)"

spec="${svc_root}/api/openapi.yaml"
outdir="${svc_root}/internal/infra/api/openapi"

mkdir -p "$outdir"

# The generated, compressed spec varies between Go versions.
export GOTOOLCHAIN=go1.25.14

go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.5.1 \
  -generate types,gin \
  -package openapi \
  -o "${outdir}/openapi.gen.go" \
  "${spec}"

go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.5.1 \
  -generate spec \
  -package openapi \
  -o "${outdir}/openapi.spec.go" \
  "${spec}"
