# Usage: bash run_step.sh <step>
# Prerequisites in the calling shell:
#   - Atlas credentials (MONGODB_ATLAS_PUBLIC_KEY, MONGODB_ATLAS_PRIVATE_KEY, MONGODB_ATLAS_BASE_URL).
#   - TF_VAR_org_id.
#   - TF_CLI_CONFIG_FILE with dev_overrides pointing at this repo's bin/ (run `make build` first).
# Applies one scenario, prints the otelSuppliedHeaders sent in POST/PUT bodies, then checks drift and state for secrets.
# The header values in main.tf are dummy values; the debug logs and state stay local (see .gitignore).
set -euo pipefail
step="$1"
cd "$(dirname "$0")"
rm -f "step${step}.log"
TF_LOG=DEBUG TF_LOG_PATH="step${step}.log" terraform apply -auto-approve -input=false -no-color -var "step=${step}" | grep -E "Apply complete|Error|No changes|must be replaced|will be updated|to add|to change" || true
echo "--- header values sent (POST/PUT bodies):"
sed 's/^.*provider.terraform-provider-mongodbatlas: //' "step${step}.log" \
  | awk '/^(POST|PUT) \/api\/atlas\/v2\/groups\/[^ ]*\/logIntegrations/ {on=1; print; next} on && /^-----/ {on=0} on && /"(name|value)": "/ {print}' \
  | grep . || echo "(no POST/PUT)"
echo "--- drift after apply:"
set +e
terraform plan -input=false -no-color -var "step=${step}" -detailed-exitcode > "plan${step}.txt" 2>&1
echo "plan exit $? (0 = no changes, 2 = drift)"
set -e
grep -E "No changes|to add|to change" "plan${step}.txt" || true
echo "--- secrets in state: $(grep -c 'poc-' terraform.tfstate || true)"
