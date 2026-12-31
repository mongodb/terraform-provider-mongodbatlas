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

func TestMergeAttributes_DiscriminatorDefaultProvenance(t *testing.T) {
	// A nested object present in createRequest and readResponse (absent from createResponse): the
	// merge stage is a response merge, but the existing attribute has request provenance, so the
	// request-vs-response rules (E4/E5) must apply instead of the response-vs-response ones.
	discWithDefault := func(def string) codespec.NestedAttributeObject {
		return codespec.NestedAttributeObject{
			Discriminator: &codespec.Discriminator{
				PropertyName:   codespec.NewDiscriminatorAttrName("authType"),
				DefaultMapping: def,
				Mapping: map[string]codespec.DiscriminatorType{
					"HEADER": {Allowed: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("headers")}},
					"OAUTH2": {Allowed: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("tokenUrl")}},
				},
			},
			Attributes: codespec.Attributes{{TFSchemaName: "auth_type", TFModelName: "AuthType", APIName: "authType", ComputedOptionalRequired: codespec.Optional, String: &codespec.StringAttribute{}}},
		}
	}
	attr := func(def string) codespec.Attribute {
		return codespec.Attribute{
			TFSchemaName: "config", TFModelName: "Config", APIName: "config", ComputedOptionalRequired: codespec.Optional,
			SingleNested: &codespec.SingleNestedAttribute{NestedObject: discWithDefault(def)},
		}
	}

	t.Run("request + read response: a response-only default fails generation (E4)", func(t *testing.T) {
		sources := &codespec.AttributeDefinitionSourcesForTest{CreateRequest: codespec.Attributes{attr("")}, ReadResponse: codespec.Attributes{attr("HEADER")}}
		_, err := codespec.MergeAttributesForTest(sources, "test_resource")

		require.Error(t, err)
		require.ErrorIs(t, err, codespec.ErrInvalidDiscriminator)
		assert.Contains(t, err.Error(), `resource "test_resource", schema path "config" declares defaultMapping "HEADER" on the selector "auth_type" only in the response schema; declare the same default in the request schema or remove it from the response`)
	})

	t.Run("request + read response: differing defaults get the request/response wording (E5)", func(t *testing.T) {
		sources := &codespec.AttributeDefinitionSourcesForTest{CreateRequest: codespec.Attributes{attr("OAUTH2")}, ReadResponse: codespec.Attributes{attr("HEADER")}}
		_, err := codespec.MergeAttributesForTest(sources, "test_resource")

		require.Error(t, err)
		require.ErrorIs(t, err, codespec.ErrInvalidDiscriminator)
		assert.Contains(t, err.Error(), `resource "test_resource", schema path "config": discriminator defaultMapping differs between request ("OAUTH2") and response ("HEADER") on the selector "auth_type"`)
	})

	t.Run("object in the request without a discriminator: response defaults merge as response vs response", func(t *testing.T) {
		noDisc := attr("")
		noDisc.SingleNested.NestedObject.Discriminator = nil
		sources := &codespec.AttributeDefinitionSourcesForTest{CreateRequest: codespec.Attributes{noDisc}, CreateResponse: codespec.Attributes{attr("")}, ReadResponse: codespec.Attributes{attr("HEADER")}}
		attrs, err := codespec.MergeAttributesForTest(sources, "test_resource")

		require.NoError(t, err)
		assert.Equal(t, "HEADER", attrs[0].SingleNested.NestedObject.Discriminator.DefaultMapping)
	})
}

func TestMergeAttributes_DiscriminatorDefaultProvenanceDepth2(t *testing.T) {
	// Depth 2: createRequest adds config -> log_integration (single-nested object holding a
	// discriminator). The read response merges the same shape, possibly with a declared default.
	disc := func(def string) codespec.NestedAttributeObject {
		return codespec.NestedAttributeObject{
			Discriminator: &codespec.Discriminator{
				PropertyName:   codespec.NewDiscriminatorAttrName("authType"),
				DefaultMapping: def,
				Mapping: map[string]codespec.DiscriminatorType{
					"HEADER": {Allowed: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("headers")}},
					"OAUTH2": {Allowed: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("tokenUrl")}},
				},
			},
			Attributes: codespec.Attributes{{TFSchemaName: "auth_type", TFModelName: "AuthType", APIName: "authType", ComputedOptionalRequired: codespec.Optional, String: &codespec.StringAttribute{}}},
		}
	}
	source := func(def string) codespec.Attributes {
		return codespec.Attributes{
			{
				TFSchemaName: "config", TFModelName: "Config", APIName: "config", ComputedOptionalRequired: codespec.Optional,
				SingleNested: &codespec.SingleNestedAttribute{
					NestedObject: codespec.NestedAttributeObject{
						Attributes: codespec.Attributes{
							{
								TFSchemaName: "log_integration", TFModelName: "LogIntegration", APIName: "logIntegration", ComputedOptionalRequired: codespec.Optional,
								SingleNested: &codespec.SingleNestedAttribute{NestedObject: disc(def)},
							},
						},
					},
				},
			},
		}
	}

	t.Run("depth-2 request + read response: a response-only default fails generation (E4), path not doubled", func(t *testing.T) {
		sources := &codespec.AttributeDefinitionSourcesForTest{CreateRequest: source(""), ReadResponse: source("HEADER")}
		_, err := codespec.MergeAttributesForTest(sources, "test_resource")

		require.Error(t, err)
		require.ErrorIs(t, err, codespec.ErrInvalidDiscriminator)
		assert.Contains(t, err.Error(), `resource "test_resource", schema path "config.log_integration" declares defaultMapping "HEADER" on the selector "auth_type" only in the response schema`)
	})

	t.Run("depth-2 request + read response: differing defaults get the request/response wording (E5)", func(t *testing.T) {
		sources := &codespec.AttributeDefinitionSourcesForTest{CreateRequest: source("OAUTH2"), ReadResponse: source("HEADER")}
		_, err := codespec.MergeAttributesForTest(sources, "test_resource")

		require.Error(t, err)
		require.ErrorIs(t, err, codespec.ErrInvalidDiscriminator)
		assert.Contains(t, err.Error(), `resource "test_resource", schema path "config.log_integration": discriminator defaultMapping differs between request ("OAUTH2") and response ("HEADER") on the selector "auth_type"`)
	})

	t.Run("depth-2 response vs response: a one-sided default is kept", func(t *testing.T) {
		sources := &codespec.AttributeDefinitionSourcesForTest{CreateResponse: source(""), ReadResponse: source("HEADER")}
		attrs, err := codespec.MergeAttributesForTest(sources, "test_resource")

		require.NoError(t, err)
		config := attrs[0]
		logIntegration := config.SingleNested.NestedObject.Attributes[0]
		assert.Equal(t, "HEADER", logIntegration.SingleNested.NestedObject.Discriminator.DefaultMapping)
	})
}
