package codespec_test

import (
	"testing"

	"github.com/mongodb/terraform-provider-mongodbatlas/tools/codegen/codespec"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func discExtension(propertyName, defaultMapping string, mapping map[string]codespec.DiscriminatorExtensionType) *codespec.DiscriminatorExtension {
	return &codespec.DiscriminatorExtension{
		PropertyName:   propertyName,
		DefaultMapping: defaultMapping,
		Mapping:        mapping,
	}
}

func TestBuildDiscriminator_DefaultMapping(t *testing.T) {
	mapping := map[string]codespec.DiscriminatorExtensionType{
		"HEADER": {Properties: []string{"headers"}},
		"OAUTH2": {Properties: []string{"tokenUrl"}},
	}

	t.Run("valid default is kept", func(t *testing.T) {
		disc, err := codespec.BuildDiscriminatorForTest(nil, discExtension("authType", "HEADER", mapping), "test_resource", "")
		require.NoError(t, err)
		assert.Equal(t, "HEADER", disc.DefaultMapping)
	})

	t.Run("default naming no mapping key fails generation", func(t *testing.T) {
		disc, err := codespec.BuildDiscriminatorForTest(nil, discExtension("authType", "MISSING", mapping), "test_resource", "")

		assert.Nil(t, disc)
		require.Error(t, err)
		assert.Contains(t, err.Error(), `resource "test_resource", schema path "", x-xgen-discriminator declares defaultMapping "MISSING" on the selector "auth_type", which is not a mapping key (known: HEADER, OAUTH2)`)
	})

	t.Run("default naming no mapping key fails even when the discriminator is skipped", func(t *testing.T) {
		single := map[string]codespec.DiscriminatorExtensionType{"HEADER": {Properties: []string{"headers"}}}
		disc, err := codespec.BuildDiscriminatorForTest(nil, discExtension("authType", "MISSING", single), "test_resource", "")

		assert.Nil(t, disc)
		require.ErrorIs(t, err, codespec.ErrInvalidDiscriminator)
		assert.Contains(t, err.Error(), `which is not a mapping key (known: HEADER)`)
	})

	t.Run("no default stays empty", func(t *testing.T) {
		disc, err := codespec.BuildDiscriminatorForTest(nil, discExtension("authType", "", mapping), "test_resource", "")
		require.NoError(t, err)
		assert.Empty(t, disc.DefaultMapping)
	})

	t.Run("nested discriminator default is parsed", func(t *testing.T) {
		parent := discExtension("type", "", map[string]codespec.DiscriminatorExtensionType{
			"OTEL": {
				Properties: []string{"endpoint", "authType", "headers", "tokenUrl", "type"},
				Required:   []string{"endpoint"},
				Discriminator: discExtension("authType", "HEADER", map[string]codespec.DiscriminatorExtensionType{
					"HEADER": {Properties: []string{"headers", "authType"}, Required: []string{"headers"}},
					"OAUTH2": {Properties: []string{"tokenUrl", "authType"}, Required: []string{"tokenUrl"}},
				}),
			},
			"S3": {Properties: []string{"bucket", "type"}, Required: []string{"bucket"}},
		})
		disc, err := codespec.BuildDiscriminatorForTest(nil, parent, "test_resource", "")
		require.NoError(t, err)
		assert.Empty(t, disc.DefaultMapping, "root has no default")
		nested := disc.Mapping["OTEL"].Discriminator
		assert.NotNil(t, nested)
		assert.Equal(t, "HEADER", nested.DefaultMapping)
	})
}

func TestDiscriminator_DefaultMappingYamlRoundTrip(t *testing.T) {
	disc := codespec.Discriminator{
		PropertyName:   codespec.NewDiscriminatorAttrName("authType"),
		Mapping:        map[string]codespec.DiscriminatorType{"HEADER": {Allowed: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("headers")}}},
		DefaultMapping: "HEADER",
	}
	data, err := yaml.Marshal(disc)
	require.NoError(t, err)
	assert.Contains(t, string(data), "default_mapping: HEADER")

	var parsed codespec.Discriminator
	require.NoError(t, yaml.Unmarshal(data, &parsed))
	assert.Equal(t, "HEADER", parsed.DefaultMapping)
}

func TestCloneDiscriminator_DefaultMappingDeepCopy(t *testing.T) {
	disc := &codespec.Discriminator{
		PropertyName:   codespec.NewDiscriminatorAttrName("authType"),
		DefaultMapping: "HEADER",
		SkipValidation: true,
		Mapping: map[string]codespec.DiscriminatorType{
			"HEADER": {Allowed: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("headers")}},
		},
	}

	got := codespec.CloneDiscriminatorForTest(disc)
	assert.Equal(t, *disc, *got, "clone must copy every field at every level")
	got.DefaultMapping = "OAUTH2"
	assert.Equal(t, "HEADER", disc.DefaultMapping, "the default must not be shared")
}
