#!/usr/bin/env bash
set -euo pipefail

# Accepts a URL or a local file path to an OpenAPI spec.
# If a local file is provided, it is copied directly; otherwise, it is downloaded from the given URL.
SPEC_SOURCE="${1:-https://raw.githubusercontent.com/mongodb/openapi/main/openapi/v2.yaml}"
SPEC_PATH="tools/codegen/atlasapispec/raw-multi-version-api-spec.yml"
FLATTENED_SPEC_PATH="tools/codegen/atlasapispec/multi-version-api-spec.flattened.yml"

mkdir -p "$(dirname "${SPEC_PATH}")"

if [[ -f "${SPEC_SOURCE}" ]]; then
  echo "Copying local spec from ${SPEC_SOURCE}..."
  cp "${SPEC_SOURCE}" "${SPEC_PATH}"
else
  echo "Downloading OpenAPI spec from ${SPEC_SOURCE}..."
  curl -fsSL "${SPEC_SOURCE}" -o "${SPEC_PATH}"
fi

echo "Saved spec to ${SPEC_PATH}"

mkdir -p "$(dirname "${FLATTENED_SPEC_PATH}")"

echo "Flattening OpenAPI spec:"
echo "  input : ${SPEC_PATH}"
echo "  output: ${FLATTENED_SPEC_PATH}"

# Package spec for the flattening transformer (atlas-openapi-transformer CLI).
#
# NOTE: the flatten call passes --nested-discriminators, which records variant-scoped nested
# discriminators in x-xgen-discriminator (consumed by the Terraform autogen; see
# config.SchemaOptions.SkipRootNestedDiscriminators). The default package (atlas-sdk-go main) does
# NOT support that flag yet: yargs silently ignores unknown flags, so the output is the previous
# flag-off behavior. Until a revision with the flag lands on main, override the package with a
# supporting commit or a local checkout, e.g.:
#   ATLAS_SDK_GO_TRANSFORMER_PACKAGE="github:mongodb/atlas-sdk-go#<commit-with-the-flag>"
#   ATLAS_SDK_GO_TRANSFORMER_PACKAGE="file:$HOME/path/to/atlas-sdk-go"
TRANSFORMER_PACKAGE="${ATLAS_SDK_GO_TRANSFORMER_PACKAGE:-github:mongodb/atlas-sdk-go}"

npx -y --package "$TRANSFORMER_PACKAGE" atlas-openapi-transformer flatten --nested-discriminators -i "${SPEC_PATH}" -o "${FLATTENED_SPEC_PATH}"

echo "Flattened spec saved to ${FLATTENED_SPEC_PATH}"
