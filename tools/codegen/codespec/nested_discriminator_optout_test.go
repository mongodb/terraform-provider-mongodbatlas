package codespec_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mongodb/terraform-provider-mongodbatlas/tools/codegen/codespec"
)

// TestSkipRootNestedDiscriminators maps the nested-discriminator fixture with the root opt-out
// enabled and asserts the resource comes out exactly as if the spec had no nested entries: the
// parent variant keeps its full required list (no pruning), no nested discriminator survives, and
// no nested prose lands in descriptions. The spec file is untouched; only a temp config enables
// the option.
func TestSkipRootNestedDiscriminators(t *testing.T) {
	rawConfig, err := os.ReadFile("testdata/config.yml")
	require.NoError(t, err)

	// Enable the opt-out for the fixture resource only.
	marker := "  test_nested_discriminator_resource:\n    schema:\n      overrides:"
	replacement := "  test_nested_discriminator_resource:\n    schema:\n      skip_root_nested_discriminators: true\n      overrides:"
	require.Contains(t, string(rawConfig), marker)
	tempConfigPath := filepath.Join(t.TempDir(), "config.yml")
	require.NoError(t, os.WriteFile(tempConfigPath, []byte(strings.ReplaceAll(string(rawConfig), marker, replacement)), 0o600))

	resourceName := "test_nested_discriminator_resource"
	model, err := codespec.ToCodeSpecModel("testdata/api-spec.yml", tempConfigPath, &resourceName, nil)
	require.NoError(t, err)
	require.Len(t, model.Resources, 1)

	disc := model.Resources[0].Schema.Discriminator
	require.NotNil(t, disc)

	otel := disc.Mapping["OTEL"]
	assert.Nil(t, otel.Discriminator, "nested discriminator is stripped from the root variants")
	assert.Equal(t, []string{"endpoint", "headers"}, attrNames(otel.Required),
		"parent variant keeps its full required list (no nested pruning)")
	assert.Equal(t, []string{"auth_type", "endpoint", "headers", "oauth_config"}, attrNames(otel.Allowed))
	assert.Equal(t, []string{"bucket"}, attrNames(disc.Mapping["S3"].Required))

	for _, attr := range model.Resources[0].Schema.Attributes {
		desc := ""
		if attr.Description != nil {
			desc = *attr.Description
		}
		assert.NotContains(t, desc, "when type is", "attribute %s gets no nested prose", attr.TFSchemaName)
	}
}

func attrNames(names []codespec.DiscriminatorAttrName) []string {
	result := make([]string, 0, len(names))
	for _, n := range names {
		result = append(result, n.TFSchemaName)
	}
	return result
}
