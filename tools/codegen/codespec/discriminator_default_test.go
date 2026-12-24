//nolint:testpackage // tests the unexported buildDiscriminator
package codespec

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func discExtension(propertyName, defaultMapping string, mapping map[string]DiscriminatorExtensionType) *DiscriminatorExtension {
	return &DiscriminatorExtension{
		PropertyName:   propertyName,
		DefaultMapping: defaultMapping,
		Mapping:        mapping,
	}
}

func TestBuildDiscriminator_DefaultMapping(t *testing.T) {
	mapping := map[string]DiscriminatorExtensionType{
		"HEADER": {Properties: []string{"headers"}},
		"OAUTH2": {Properties: []string{"tokenUrl"}},
	}

	t.Run("valid default is kept", func(t *testing.T) {
		disc := buildDiscriminator(testConversionOpts(), nil, discExtension("authType", "HEADER", mapping))
		assert.Equal(t, "HEADER", disc.DefaultMapping)
	})

	t.Run("default naming no mapping key is dropped", func(t *testing.T) {
		disc := buildDiscriminator(testConversionOpts(), nil, discExtension("authType", "MISSING", mapping))
		assert.Empty(t, disc.DefaultMapping)
		assert.Len(t, disc.Mapping, 2, "the mapping itself is unaffected")
	})

	t.Run("no default stays empty", func(t *testing.T) {
		disc := buildDiscriminator(testConversionOpts(), nil, discExtension("authType", "", mapping))
		assert.Empty(t, disc.DefaultMapping)
	})

	t.Run("nested discriminator default is parsed", func(t *testing.T) {
		parent := discExtension("type", "", map[string]DiscriminatorExtensionType{
			"OTEL": {
				Properties: []string{"endpoint", "authType", "headers", "tokenUrl", "type"},
				Required:   []string{"endpoint"},
				Discriminator: discExtension("authType", "HEADER", map[string]DiscriminatorExtensionType{
					"HEADER": {Properties: []string{"headers", "authType"}, Required: []string{"headers"}},
					"OAUTH2": {Properties: []string{"tokenUrl", "authType"}, Required: []string{"tokenUrl"}},
				}),
			},
			"S3": {Properties: []string{"bucket", "type"}, Required: []string{"bucket"}},
		})
		disc := buildDiscriminator(testConversionOpts(), nil, parent)
		assert.Empty(t, disc.DefaultMapping, "root has no default")
		nested := disc.Mapping["OTEL"].Discriminator
		assert.NotNil(t, nested)
		assert.Equal(t, "HEADER", nested.DefaultMapping)
	})
}

func TestDiscriminator_DefaultMappingYamlRoundTrip(t *testing.T) {
	disc := Discriminator{
		PropertyName:   NewDiscriminatorAttrName("authType"),
		Mapping:        map[string]DiscriminatorType{"HEADER": {Allowed: []DiscriminatorAttrName{NewDiscriminatorAttrName("headers")}}},
		DefaultMapping: "HEADER",
	}
	data, err := yaml.Marshal(disc)
	require.NoError(t, err)
	assert.Contains(t, string(data), "default_mapping: HEADER")

	var parsed Discriminator
	require.NoError(t, yaml.Unmarshal(data, &parsed))
	assert.Equal(t, "HEADER", parsed.DefaultMapping)
}

func TestCloneDiscriminator_DefaultMappingDeepCopy(t *testing.T) {
	disc := &Discriminator{
		PropertyName:   NewDiscriminatorAttrName("authType"),
		DefaultMapping: "HEADER",
		SkipValidation: true,
		Mapping: map[string]DiscriminatorType{
			"HEADER": {Allowed: []DiscriminatorAttrName{NewDiscriminatorAttrName("headers")}},
		},
	}

	got := cloneDiscriminator(disc)
	assert.Equal(t, *disc, *got, "clone must copy every field at every level")
	got.DefaultMapping = "OAUTH2"
	assert.Equal(t, "HEADER", disc.DefaultMapping, "the default must not be shared")
}
