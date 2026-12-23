package schema_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/mongodb/terraform-provider-mongodbatlas/tools/codegen/codespec"
	"github.com/mongodb/terraform-provider-mongodbatlas/tools/codegen/gofilegen/schema"
)

// TestNestedDiscriminatorEndToEnd runs the fixture spec (codespec/testdata) through the same steps as the
// codegen pipeline: spec -> codespec model -> yaml model file -> parsed back -> generated schema Go code.
func TestNestedDiscriminatorEndToEnd(t *testing.T) {
	resourceName := "test_nested_discriminator_resource"
	model, err := codespec.ToCodeSpecModel("../../codespec/testdata/api-spec.yml", "../../codespec/testdata/config.yml", &resourceName, nil)
	require.NoError(t, err)
	require.Len(t, model.Resources, 1)

	// The model is persisted as yaml (tools/codegen/models/*.yaml) and read back by the generation step.
	modelYAML, err := yaml.Marshal(model.Resources[0])
	require.NoError(t, err)
	assert.Contains(t, string(modelYAML), "OTEL:")
	assert.Contains(t, string(modelYAML), "            OTEL:\n                discriminator:\n                    mapping:", "nested discriminator is nested under its parent variant")
	assert.Contains(t, string(modelYAML), "                    property_name:\n                        api_name: authType")
	assert.Contains(t, string(modelYAML), "default_mapping: HEADER", "the nested default mapping round trips through the model yaml")

	var resource codespec.Resource
	require.NoError(t, yaml.Unmarshal(modelYAML, &resource))
	assert.Equal(t, model.Resources[0].Schema.Discriminator, resource.Schema.Discriminator, "yaml round trip must preserve nested discriminators")

	code, err := schema.GenerateGoCode(&resource)
	require.NoError(t, err)
	squashed := strings.Join(strings.Fields(string(code)), "")
	assert.Contains(t, squashed, `"OTEL":{Allowed:[]string{"auth_type","endpoint","headers","oauth_config"},Required:[]string{"endpoint"},Nested:&customvalidator.NestedDiscriminator{Property:"auth_type",`)
	assert.Contains(t, squashed, `DefaultVariant:"HEADER",`, "the nested default variant is emitted for the generated validator")
	assert.Contains(t, squashed, `"HEADER":{Allowed:[]string{"headers"},Required:[]string{"headers"},}`)
	assert.Contains(t, squashed, `"OAUTH2":{Allowed:[]string{"oauth_config"},Required:[]string{"oauth_config"},}`)
	assert.Contains(t, squashed, `"S3":{Allowed:[]string{"bucket"},Required:[]string{"bucket"},}`)

	// Nested-condition attributes carry the root prefix (for doc grouping) followed by the
	// validator-worded condition, even though the fixture spec has no descriptions at all.
	// Quotes are escaped in the generated Go string literals.
	assert.Contains(t, squashed, strings.Join(strings.Fields(`Optional for type: OTEL. Must be set when type is \"OTEL\" and auth_type is \"HEADER\".`), ""))
	assert.Contains(t, squashed, strings.Join(strings.Fields(`Optional for type: OTEL. Must be set when type is \"OTEL\" and auth_type is \"OAUTH2\".`), ""))
	// Attributes without nested conditions keep no nested prose; auth_type carries the fixture's
	// omitted-selector docs override (plus the auto root prefix), and its wording describes server
	// behavior, not plan validation. bucket/endpoint are described so each doc line parses with its
	// true root prefix.
	assert.Contains(t, squashed, strings.Join(strings.Fields(`Optional for type: OTEL. For OTEL, Atlas uses HEADER when auth_type is omitted. Supply headers in that case.`), ""))
	assert.Contains(t, squashed, strings.Join(strings.Fields(`Required for type: S3. Name of the bucket to store log files.`), ""))
	assert.Contains(t, squashed, strings.Join(strings.Fields(`Required for type: OTEL. OpenTelemetry collector endpoint URL.`), ""))
	assert.Equal(t, 6, strings.Count(string(code), "MarkdownDescription:"), "group_id, auth_type, bucket, endpoint and the two nested-condition attributes carry descriptions")
}
