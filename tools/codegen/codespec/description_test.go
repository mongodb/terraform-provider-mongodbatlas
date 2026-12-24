package codespec_test

import (
	"testing"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/conversion"
	"github.com/mongodb/terraform-provider-mongodbatlas/tools/codegen/codespec"
	"github.com/stretchr/testify/assert"
)

func TestEnhanceDescriptions_Resource(t *testing.T) {
	attrs := codespec.Attributes{
		{TFSchemaName: "discriminator_prop", Description: conversion.StringPtr("The type.")},
		{TFSchemaName: "base_attr", Description: conversion.StringPtr("Base attr description.")},
		{TFSchemaName: "required_in_all_types", Description: conversion.StringPtr("Required in all types description.")},
		{TFSchemaName: "mixed_required_and_optional", Description: conversion.StringPtr("Mixed required and optional description.")},
		{TFSchemaName: "required_single_type", Description: conversion.StringPtr("Required single type description.")},
		{TFSchemaName: "nil_description", Description: nil},
	}
	disc := &codespec.Discriminator{
		PropertyName: codespec.DiscriminatorAttrName{APIName: "discriminatorProp", TFSchemaName: "discriminator_prop"},
		Mapping: map[string]codespec.DiscriminatorType{
			"ALPHA": {
				Allowed:  []codespec.DiscriminatorAttrName{{APIName: "requiredInAllTypes", TFSchemaName: "required_in_all_types"}, {APIName: "mixedRequiredAndOptional", TFSchemaName: "mixed_required_and_optional"}},
				Required: []codespec.DiscriminatorAttrName{{APIName: "requiredInAllTypes", TFSchemaName: "required_in_all_types"}},
			},
			"BETA": {
				Allowed:  []codespec.DiscriminatorAttrName{{APIName: "requiredInAllTypes", TFSchemaName: "required_in_all_types"}, {APIName: "mixedRequiredAndOptional", TFSchemaName: "mixed_required_and_optional"}},
				Required: []codespec.DiscriminatorAttrName{{APIName: "requiredInAllTypes", TFSchemaName: "required_in_all_types"}, {APIName: "mixedRequiredAndOptional", TFSchemaName: "mixed_required_and_optional"}},
			},
			"GAMMA": {
				Allowed:  []codespec.DiscriminatorAttrName{{APIName: "requiredSingleType", TFSchemaName: "required_single_type"}},
				Required: []codespec.DiscriminatorAttrName{{APIName: "requiredSingleType", TFSchemaName: "required_single_type"}},
			},
		},
	}

	codespec.EnhanceDescriptionsWithDiscriminator(attrs, disc, false)

	assert.Equal(t, "The type.", *attrs[0].Description, "discriminator property itself is skipped")
	assert.Equal(t, "Base attr description.", *attrs[1].Description, "base/common attribute is untouched")
	assert.Equal(t, "Required for discriminator_prop: ALPHA, BETA. Required in all types description.", *attrs[2].Description)
	assert.Equal(t, "Required for discriminator_prop: BETA. Optional for discriminator_prop: ALPHA. Mixed required and optional description.", *attrs[3].Description)
	assert.Equal(t, "Required for discriminator_prop: GAMMA. Required single type description.", *attrs[4].Description)
	assert.Nil(t, attrs[5].Description, "nil description stays nil")
}

func TestEnhanceDescriptions_DataSource(t *testing.T) {
	attrs := codespec.Attributes{
		{TFSchemaName: "type", Description: conversion.StringPtr("The type.")},
		{TFSchemaName: "bucket_name", Description: conversion.StringPtr("Name of the bucket.")},
	}
	disc := &codespec.Discriminator{
		PropertyName: codespec.NewDiscriminatorAttrName("type"),
		Mapping: map[string]codespec.DiscriminatorType{
			"GCS_LOG_EXPORT": {
				Allowed:  []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("bucketName")},
				Required: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("bucketName")},
			},
			"S3_LOG_EXPORT": {
				Allowed:  []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("bucketName")},
				Required: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("bucketName")},
			},
		},
	}

	codespec.EnhanceDescriptionsWithDiscriminator(attrs, disc, true)

	assert.Equal(t, "Applies to type: GCS_LOG_EXPORT, S3_LOG_EXPORT. Name of the bucket.", *attrs[1].Description, "data sources always use 'Applies to'")
}

func TestEnhanceDescriptions_NestedDiscriminator(t *testing.T) {
	nestedDisc := &codespec.Discriminator{
		PropertyName: codespec.NewDiscriminatorAttrName("authType"),
		Mapping: map[string]codespec.DiscriminatorType{
			"OAUTH": {
				Allowed:  []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("clientId")},
				Required: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("clientId")},
			},
		},
	}

	attrs := codespec.Attributes{
		{
			TFSchemaName: "authentication",
			Description:  conversion.StringPtr("Auth config."),
			SingleNested: &codespec.SingleNestedAttribute{
				NestedObject: codespec.NestedAttributeObject{
					Discriminator: nestedDisc,
					Attributes: codespec.Attributes{
						{TFSchemaName: "auth_type", Description: conversion.StringPtr("The auth type.")},
						{TFSchemaName: "client_id", Description: conversion.StringPtr("OAuth client ID.")},
					},
				},
			},
		},
	}

	codespec.EnhanceDescriptionsWithDiscriminator(attrs, nil, false)

	assert.Equal(t, "Auth config.", *attrs[0].Description, "parent not modified when root disc is nil")
	nestedAttrs := attrs[0].SingleNested.NestedObject.Attributes
	assert.Equal(t, "The auth type.", *nestedAttrs[0].Description, "nested discriminator property is skipped")
	assert.Equal(t, "Required for auth_type: OAUTH. OAuth client ID.", *nestedAttrs[1].Description)
}

// nestedConditionFixture builds the LogSink-shaped discriminator: type=S3|OTEL where the OTEL
// variant carries a nested auth_type=HEADER|OAUTH2 discriminator.
func nestedConditionFixture() *codespec.Discriminator {
	return &codespec.Discriminator{
		PropertyName: codespec.NewDiscriminatorAttrName("type"),
		Mapping: map[string]codespec.DiscriminatorType{
			"S3": {
				Allowed:  []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("bucket")},
				Required: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("bucket")},
			},
			"OTEL": {
				Allowed: []codespec.DiscriminatorAttrName{
					codespec.NewDiscriminatorAttrName("authType"),
					codespec.NewDiscriminatorAttrName("endpoint"),
					codespec.NewDiscriminatorAttrName("headers"),
					codespec.NewDiscriminatorAttrName("oauthConfig"),
				},
				Required: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("endpoint")},
				Discriminator: &codespec.Discriminator{
					PropertyName: codespec.NewDiscriminatorAttrName("authType"),
					Mapping: map[string]codespec.DiscriminatorType{
						"HEADER": {
							Allowed:  []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("headers")},
							Required: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("headers")},
						},
						"OAUTH2": {
							Allowed:  []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("oauthConfig")},
							Required: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("oauthConfig")},
						},
					},
				},
			},
		},
	}
}

func TestEnhanceDescriptions_NestedCondition_Resource(t *testing.T) {
	attrs := codespec.Attributes{
		{TFSchemaName: "type"},
		{TFSchemaName: "auth_type"},
		{TFSchemaName: "bucket", Description: conversion.StringPtr("Name of the bucket.")},
		{TFSchemaName: "endpoint"},
		{TFSchemaName: "headers"},
		{TFSchemaName: "oauth_config", Description: conversion.StringPtr("OAuth configuration.")},
	}

	codespec.EnhanceDescriptionsWithDiscriminator(attrs, nestedConditionFixture(), false)

	// Non-nested attributes keep today's behavior, nil descriptions stay nil.
	assert.Nil(t, attrs[0].Description, "discriminator property untouched")
	assert.Nil(t, attrs[1].Description, "nested discriminator property gets no note")
	assert.Nil(t, attrs[3].Description, "nil description without nested prose stays nil")
	assert.Equal(t, "Required for type: S3. Name of the bucket.", *attrs[2].Description)
	// Nested-condition attributes get the root prefix (for doc grouping) followed by the
	// validator-worded condition, even when the original description is nil.
	assert.Equal(t, `Optional for type: OTEL. Must be set when type is "OTEL" and auth_type is "HEADER".`, *attrs[4].Description)
	assert.Equal(t, `Optional for type: OTEL. Must be set when type is "OTEL" and auth_type is "OAUTH2". OAuth configuration.`, *attrs[5].Description)
}

func TestEnhanceDescriptions_NestedCondition_DataSource(t *testing.T) {
	disc := nestedConditionFixture()
	attrs := codespec.Attributes{
		{TFSchemaName: "type"},
		{TFSchemaName: "bucket", Description: conversion.StringPtr("Name of the bucket.")},
		{TFSchemaName: "headers"},
		{TFSchemaName: "oauth_config", Description: conversion.StringPtr("OAuth configuration.")},
	}

	codespec.EnhanceDescriptionsWithDiscriminator(attrs, disc, true)

	// Data sources are read-only: every nested case uses "Applies when".
	assert.Equal(t, "Applies to type: S3. Name of the bucket.", *attrs[1].Description)
	assert.Equal(t, `Applies to type: OTEL. Applies when type is "OTEL" and auth_type is "HEADER".`, *attrs[2].Description)
	assert.Equal(t, `Applies to type: OTEL. Applies when type is "OTEL" and auth_type is "OAUTH2". OAuth configuration.`, *attrs[3].Description)
}

func TestEnhanceDescriptions_NestedCondition_AllowedOnlyAndMultipleVariants(t *testing.T) {
	// auth_type=HEADER requires headers; auth_type=API_KEY only allows headers, and two parent
	// variants (OTEL, OTEL_GRPC) both carry the nested discriminator.
	disc := &codespec.Discriminator{
		PropertyName: codespec.NewDiscriminatorAttrName("type"),
		Mapping: map[string]codespec.DiscriminatorType{
			"OTEL_GRPC": {
				Allowed: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("headers")},
				Discriminator: &codespec.Discriminator{
					PropertyName: codespec.NewDiscriminatorAttrName("authType"),
					Mapping: map[string]codespec.DiscriminatorType{
						"API_KEY": {Allowed: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("headers")}},
					},
				},
			},
			"OTEL": {
				Allowed: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("headers")},
				Discriminator: &codespec.Discriminator{
					PropertyName: codespec.NewDiscriminatorAttrName("authType"),
					Mapping: map[string]codespec.DiscriminatorType{
						"HEADER": {
							Allowed:  []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("headers")},
							Required: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("headers")},
						},
					},
				},
			},
		},
	}
	attrs := codespec.Attributes{{TFSchemaName: "headers"}}

	codespec.EnhanceDescriptionsWithDiscriminator(attrs, disc, false)

	// One sentence per condition path, sorted; allowed-only paths use "Optional when".
	assert.Equal(t, `Optional for type: OTEL, OTEL_GRPC. Must be set when type is "OTEL" and auth_type is "HEADER". Optional when type is "OTEL_GRPC" and auth_type is "API_KEY".`, *attrs[0].Description)
}

func TestEnhanceDescriptions_NestedCondition_DeeperLevel(t *testing.T) {
	// headers is governed by the deeper mode discriminator nested under auth_type=HEADER, so the
	// intermediate auth_type level stays silent and the deepest level carries the full condition.
	disc := &codespec.Discriminator{
		PropertyName: codespec.NewDiscriminatorAttrName("type"),
		Mapping: map[string]codespec.DiscriminatorType{
			"OTEL": {
				Allowed: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("headers")},
				Discriminator: &codespec.Discriminator{
					PropertyName: codespec.NewDiscriminatorAttrName("authType"),
					Mapping: map[string]codespec.DiscriminatorType{
						"HEADER": {
							Allowed: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("headers")},
							Discriminator: &codespec.Discriminator{
								PropertyName: codespec.NewDiscriminatorAttrName("mode"),
								Mapping: map[string]codespec.DiscriminatorType{
									"FAST": {
										Allowed:  []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("headers")},
										Required: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("headers")},
									},
								},
							},
						},
					},
				},
			},
		},
	}
	attrs := codespec.Attributes{{TFSchemaName: "headers"}}

	codespec.EnhanceDescriptionsWithDiscriminator(attrs, disc, false)

	assert.Equal(t, `Optional for type: OTEL. Must be set when type is "OTEL" and auth_type is "HEADER" and mode is "FAST".`, *attrs[0].Description)
}

// defaultVariantFixture is the shared nested fixture with the nested discriminator declaring
// defaultMapping: HEADER.
func defaultVariantFixture() *codespec.Discriminator {
	disc := nestedConditionFixture()
	otel := disc.Mapping["OTEL"]
	otel.Discriminator.DefaultMapping = "HEADER"
	disc.Mapping["OTEL"] = otel
	return disc
}

// TestEnhanceDescriptions_DefaultVariant_Nested checks the omission-aware wording: only the default
// variant's condition gains `(or omitted)`, and the nested selector itself states the default while
// keeping its parent prefix and original description.
func TestEnhanceDescriptions_DefaultVariant_Nested(t *testing.T) {
	attrs := codespec.Attributes{
		{TFSchemaName: "type"},
		{TFSchemaName: "auth_type", Description: conversion.StringPtr("Authentication method.")},
		{TFSchemaName: "bucket", Description: conversion.StringPtr("Name of the bucket.")},
		{TFSchemaName: "endpoint"},
		{TFSchemaName: "headers"},
		{TFSchemaName: "oauth_config", Description: conversion.StringPtr("OAuth configuration.")},
	}

	codespec.EnhanceDescriptionsWithDiscriminator(attrs, defaultVariantFixture(), false)

	assert.Nil(t, attrs[0].Description, "root selector without a default stays untouched")
	assert.Equal(t, `Optional for type: OTEL. Defaults to "HEADER" when omitted. Authentication method.`, *attrs[1].Description)
	assert.Equal(t, "Required for type: S3. Name of the bucket.", *attrs[2].Description)
	assert.Nil(t, attrs[3].Description)
	assert.Equal(t, `Optional for type: OTEL. Must be set when type is "OTEL" and auth_type is "HEADER" (or omitted).`, *attrs[4].Description)
	assert.Equal(t, `Optional for type: OTEL. Must be set when type is "OTEL" and auth_type is "OAUTH2". OAuth configuration.`, *attrs[5].Description)
}

// TestEnhanceDescriptions_DefaultVariant_BothLevels checks a chain where both the root and the
// nested discriminator declare defaults: each clause carries its own `(or omitted)`, matching the
// validator's accumulated condition wording.
func TestEnhanceDescriptions_DefaultVariant_BothLevels(t *testing.T) {
	disc := defaultVariantFixture()
	disc.DefaultMapping = "OTEL"
	attrs := codespec.Attributes{
		{TFSchemaName: "type"},
		{TFSchemaName: "auth_type"},
		{TFSchemaName: "endpoint"},
		{TFSchemaName: "headers"},
	}

	codespec.EnhanceDescriptionsWithDiscriminator(attrs, disc, false)

	assert.Equal(t, `Defaults to "OTEL" when omitted.`, *attrs[0].Description)
	assert.Equal(t, `Optional for type: OTEL. Defaults to "HEADER" when omitted.`, *attrs[1].Description)
	assert.Nil(t, attrs[2].Description)
	assert.Equal(t, `Optional for type: OTEL. Must be set when type is "OTEL" (or omitted) and auth_type is "HEADER" (or omitted).`, *attrs[3].Description)
}

// TestEnhanceDescriptions_DefaultVariant_UngovernedSiblingUse verifies that a selector allowed
// under a parent variant that declares no default forces the default claim to be qualified by its
// parent instead of advertising it unconditionally for both parents.
func TestEnhanceDescriptions_DefaultVariant_UngovernedSiblingUse(t *testing.T) {
	disc := defaultVariantFixture()
	disc.Mapping["OTEL_GRPC"] = codespec.DiscriminatorType{
		Allowed: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("authType")},
	}
	attrs := codespec.Attributes{{TFSchemaName: "auth_type"}, {TFSchemaName: "headers"}}

	codespec.EnhanceDescriptionsWithDiscriminator(attrs, disc, false)

	assert.Equal(t, `Optional for type: OTEL, OTEL_GRPC. When type is "OTEL", defaults to "HEADER" when omitted.`, *attrs[0].Description)
	assert.Equal(t, `Optional for type: OTEL. Must be set when type is "OTEL" and auth_type is "HEADER" (or omitted).`, *attrs[1].Description)
}

// TestEnhanceDescriptions_DefaultVariant_SelectorRequiredByParent verifies that a selector required
// by its parent variant cannot be omitted, so neither the `(or omitted)` condition suffix nor the
// default sentence is claimed for that parent — while the required path still forces the default
// claims of the other paths to be qualified (with and without a nested disc on the required path).
func TestEnhanceDescriptions_DefaultVariant_SelectorRequiredByParent(t *testing.T) {
	t.Run("required sibling without nested disc", func(t *testing.T) {
		disc := defaultVariantFixture()
		disc.Mapping["OTEL_GRPC"] = codespec.DiscriminatorType{
			Allowed:  []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("authType")},
			Required: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("authType")},
		}
		attrs := codespec.Attributes{{TFSchemaName: "auth_type"}, {TFSchemaName: "headers"}}

		codespec.EnhanceDescriptionsWithDiscriminator(attrs, disc, false)

		assert.Equal(t, `Required for type: OTEL_GRPC. Optional for type: OTEL. When type is "OTEL", defaults to "HEADER" when omitted.`, *attrs[0].Description)
		assert.Equal(t, `Optional for type: OTEL. Must be set when type is "OTEL" and auth_type is "HEADER" (or omitted).`, *attrs[1].Description)
	})

	t.Run("required sibling with nested disc", func(t *testing.T) {
		disc := defaultVariantFixture()
		disc.Mapping["OTEL_GRPC"] = codespec.DiscriminatorType{
			Allowed:  []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("authType"), codespec.NewDiscriminatorAttrName("headers")},
			Required: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("authType")},
			Discriminator: &codespec.Discriminator{
				PropertyName:   codespec.NewDiscriminatorAttrName("authType"),
				DefaultMapping: "API_KEY",
				Mapping: map[string]codespec.DiscriminatorType{
					"API_KEY": {
						Allowed:  []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("headers")},
						Required: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("headers")},
					},
				},
			},
		}
		attrs := codespec.Attributes{{TFSchemaName: "auth_type"}, {TFSchemaName: "headers"}}

		codespec.EnhanceDescriptionsWithDiscriminator(attrs, disc, false)

		assert.Equal(t, `Required for type: OTEL_GRPC. Optional for type: OTEL. When type is "OTEL", defaults to "HEADER" when omitted.`, *attrs[0].Description)
		assert.Equal(t, `Optional for type: OTEL, OTEL_GRPC. Must be set when type is "OTEL" and auth_type is "HEADER" (or omitted). Must be set when type is "OTEL_GRPC" and auth_type is "API_KEY".`, *attrs[1].Description)
	})
}

// TestEnhanceDescriptions_DefaultVariant_ReadOnlyAndRequiredSelectors verifies that no omission is
// claimed for read-only (computed) or required selectors: no default sentence on the selector and
// no `(or omitted)` in the conditions.
func TestEnhanceDescriptions_DefaultVariant_ReadOnlyAndRequiredSelectors(t *testing.T) {
	for name, computability := range map[string]codespec.ComputedOptionalRequired{
		"read-only": codespec.Computed,
		"required":  codespec.Required,
	} {
		t.Run(name, func(t *testing.T) {
			attrs := codespec.Attributes{
				{TFSchemaName: "auth_type", ComputedOptionalRequired: computability},
				{TFSchemaName: "headers"},
			}
			disc := defaultVariantFixture()

			codespec.EnhanceDescriptionsWithDiscriminator(attrs, disc, false)

			assert.Nil(t, attrs[0].Description, "selector gets no default sentence")
			assert.Equal(t, `Optional for type: OTEL. Must be set when type is "OTEL" and auth_type is "HEADER".`, *attrs[1].Description)
		})
	}
}

// TestEnhanceDescriptions_DefaultVariant_DataSource verifies data source wording carries no
// omission claims.
func TestEnhanceDescriptions_DefaultVariant_DataSource(t *testing.T) {
	attrs := codespec.Attributes{
		{TFSchemaName: "auth_type", Description: conversion.StringPtr("Authentication method.")},
		{TFSchemaName: "headers"},
	}

	codespec.EnhanceDescriptionsWithDiscriminator(attrs, defaultVariantFixture(), true)

	assert.Equal(t, `Applies to type: OTEL. Authentication method.`, *attrs[0].Description)
	assert.Equal(t, `Applies to type: OTEL. Applies when type is "OTEL" and auth_type is "HEADER".`, *attrs[1].Description)
}

// TestEnhanceDescriptions_DefaultVariant_QualifiedByParent verifies that one selector reused across
// parent variants with differing defaults gets per-parent qualified sentences, while agreeing
// sources produce a single unconditional sentence.
func TestEnhanceDescriptions_DefaultVariant_QualifiedByParent(t *testing.T) {
	nested := func(def string) *codespec.Discriminator {
		return &codespec.Discriminator{
			PropertyName:   codespec.NewDiscriminatorAttrName("authType"),
			DefaultMapping: def,
			Mapping: map[string]codespec.DiscriminatorType{
				"HEADER": {
					Allowed:  []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("headers")},
					Required: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("headers")},
				},
				"API_KEY": {
					Allowed: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("headers")},
				},
			},
		}
	}
	differing := &codespec.Discriminator{
		PropertyName: codespec.NewDiscriminatorAttrName("type"),
		Mapping: map[string]codespec.DiscriminatorType{
			"OTEL": {
				Allowed:       []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("authType"), codespec.NewDiscriminatorAttrName("headers")},
				Discriminator: nested("HEADER"),
			},
			"OTEL_GRPC": {
				Allowed:       []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("authType"), codespec.NewDiscriminatorAttrName("headers")},
				Discriminator: nested("API_KEY"),
			},
		},
	}
	agreeing := &codespec.Discriminator{
		PropertyName: codespec.NewDiscriminatorAttrName("type"),
		Mapping: map[string]codespec.DiscriminatorType{
			"OTEL": {
				Allowed:       []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("authType"), codespec.NewDiscriminatorAttrName("headers")},
				Discriminator: nested("HEADER"),
			},
			"OTEL_GRPC": {
				Allowed:       []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("authType"), codespec.NewDiscriminatorAttrName("headers")},
				Discriminator: nested("HEADER"),
			},
		},
	}

	attrs := codespec.Attributes{{TFSchemaName: "auth_type"}, {TFSchemaName: "headers"}}
	codespec.EnhanceDescriptionsWithDiscriminator(attrs, differing, false)
	assert.Equal(t, `Optional for type: OTEL, OTEL_GRPC. When type is "OTEL", defaults to "HEADER" when omitted. When type is "OTEL_GRPC", defaults to "API_KEY" when omitted.`, *attrs[0].Description)
	assert.Equal(t, `Optional for type: OTEL, OTEL_GRPC. Optional when type is "OTEL" and auth_type is "API_KEY". Must be set when type is "OTEL" and auth_type is "HEADER" (or omitted). Optional when type is "OTEL_GRPC" and auth_type is "API_KEY" (or omitted). Must be set when type is "OTEL_GRPC" and auth_type is "HEADER".`, *attrs[1].Description)

	attrs = codespec.Attributes{{TFSchemaName: "auth_type"}}
	codespec.EnhanceDescriptionsWithDiscriminator(attrs, agreeing, false)
	assert.Equal(t, `Optional for type: OTEL, OTEL_GRPC. Defaults to "HEADER" when omitted.`, *attrs[0].Description)
}

// TestEnhanceDescriptions_NestedCondition_ReadOnlyLeaf checks that computed-only nested leaves are
// not configurable, so their conditions use "Applies when" instead of "Must be set when", while
// optional+computed leaves stay writable ("Must be set when").
func TestEnhanceDescriptions_NestedCondition_ReadOnlyLeaf(t *testing.T) {
	disc := &codespec.Discriminator{
		PropertyName: codespec.NewDiscriminatorAttrName("type"),
		Mapping: map[string]codespec.DiscriminatorType{
			"DataCatalog": {
				Allowed: []codespec.DiscriminatorAttrName{
					codespec.NewDiscriminatorAttrName("catalogProvider"),
					codespec.NewDiscriminatorAttrName("databricks"),
					codespec.NewDiscriminatorAttrName("snowflake"),
				},
				Discriminator: &codespec.Discriminator{
					PropertyName: codespec.NewDiscriminatorAttrName("catalogProvider"),
					Mapping: map[string]codespec.DiscriminatorType{
						"DATABRICKS_UNITY": {
							Allowed:  []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("databricks")},
							Required: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("databricks")},
						},
						"SNOWFLAKE_HORIZON": {
							Allowed:  []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("snowflake")},
							Required: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("snowflake")},
						},
					},
				},
			},
		},
	}
	attrs := codespec.Attributes{
		{TFSchemaName: "databricks", ComputedOptionalRequired: codespec.Computed},
		{TFSchemaName: "snowflake", ComputedOptionalRequired: codespec.ComputedOptional},
	}

	codespec.EnhanceDescriptionsWithDiscriminator(attrs, disc, false)

	assert.Equal(t, `Optional for type: DataCatalog. Applies when type is "DataCatalog" and catalog_provider is "DATABRICKS_UNITY".`, *attrs[0].Description)
	assert.Equal(t, `Optional for type: DataCatalog. Must be set when type is "DataCatalog" and catalog_provider is "SNOWFLAKE_HORIZON".`, *attrs[1].Description)
}

// TestEnhanceDescriptions_NestedCondition_RequiredByAncestor checks that a deeper level stays
// silent about attributes an ancestor variant already requires: the ancestor emits the covering
// `Must be set when` sentence, and a deeper `Optional when` would contradict the validator, which
// rejects omission there.
func TestEnhanceDescriptions_NestedCondition_RequiredByAncestor(t *testing.T) {
	// type=OTEL → auth_type=HEADER (requires headers) → mode=FAST (allows headers).
	disc := &codespec.Discriminator{
		PropertyName: codespec.NewDiscriminatorAttrName("type"),
		Mapping: map[string]codespec.DiscriminatorType{
			"OTEL": {
				Allowed: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("headers")},
				Discriminator: &codespec.Discriminator{
					PropertyName: codespec.NewDiscriminatorAttrName("authType"),
					Mapping: map[string]codespec.DiscriminatorType{
						"HEADER": {
							Allowed:  []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("headers")},
							Required: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("headers")},
							Discriminator: &codespec.Discriminator{
								PropertyName: codespec.NewDiscriminatorAttrName("mode"),
								Mapping: map[string]codespec.DiscriminatorType{
									"FAST": {Allowed: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("headers")}},
								},
							},
						},
					},
				},
			},
		},
	}
	attrs := codespec.Attributes{{TFSchemaName: "headers"}}

	codespec.EnhanceDescriptionsWithDiscriminator(attrs, disc, false)

	assert.Equal(t, `Optional for type: OTEL. Must be set when type is "OTEL" and auth_type is "HEADER".`, *attrs[0].Description)
}

// modeDiscUnder builds the mode=FAST|SAFE discriminator nested under the auth_type=HEADER variant.
func modeDiscUnder() *codespec.Discriminator {
	return &codespec.Discriminator{
		PropertyName:   codespec.NewDiscriminatorAttrName("mode"),
		DefaultMapping: "FAST",
		Mapping: map[string]codespec.DiscriminatorType{
			"FAST": {Allowed: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("latency")}},
			"SAFE": {Allowed: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("latency")}},
		},
	}
}

// TestEnhanceDescriptions_DefaultVariant_UngovernedAncestorUse verifies that a nested selector also
// allowed by a grandparent variant (without governing it there) forces the default claim to be
// qualified by its governing parent instead of advertising it unconditionally.
func TestEnhanceDescriptions_DefaultVariant_UngovernedAncestorUse(t *testing.T) {
	disc := defaultVariantFixture()
	otel := disc.Mapping["OTEL"]
	otel.Allowed = append(otel.Allowed, codespec.NewDiscriminatorAttrName("mode"))
	header := otel.Discriminator.Mapping["HEADER"]
	header.Discriminator = modeDiscUnder()
	otel.Discriminator.Mapping["HEADER"] = header
	disc.Mapping["OTEL"] = otel
	attrs := codespec.Attributes{{TFSchemaName: "auth_type"}, {TFSchemaName: "mode"}, {TFSchemaName: "headers"}}

	codespec.EnhanceDescriptionsWithDiscriminator(attrs, disc, false)

	assert.Equal(t, `Optional for type: OTEL. Defaults to "HEADER" when omitted.`, *attrs[0].Description)
	assert.Equal(t, `Optional for type: OTEL. When type is "OTEL" and auth_type is "HEADER", defaults to "FAST" when omitted.`, *attrs[1].Description)
	assert.Equal(t, `Optional for type: OTEL. Must be set when type is "OTEL" and auth_type is "HEADER" (or omitted).`, *attrs[2].Description)
}

// TestEnhanceDescriptions_DefaultVariant_SelectorRequiredByAncestor verifies that a selector an
// ancestor variant requires gets no default sentence (omission is impossible on that path) and no
// `(or omitted)` suffix on the deeper conditions.
func TestEnhanceDescriptions_DefaultVariant_SelectorRequiredByAncestor(t *testing.T) {
	disc := defaultVariantFixture()
	otel := disc.Mapping["OTEL"]
	otel.Allowed = append(otel.Allowed, codespec.NewDiscriminatorAttrName("mode"))
	otel.Required = append(otel.Required, codespec.NewDiscriminatorAttrName("mode"))
	header := otel.Discriminator.Mapping["HEADER"]
	header.Discriminator = modeDiscUnder()
	otel.Discriminator.Mapping["HEADER"] = header
	disc.Mapping["OTEL"] = otel
	attrs := codespec.Attributes{{TFSchemaName: "auth_type"}, {TFSchemaName: "mode"}, {TFSchemaName: "latency"}}

	codespec.EnhanceDescriptionsWithDiscriminator(attrs, disc, false)

	assert.Equal(t, `Optional for type: OTEL. Defaults to "HEADER" when omitted.`, *attrs[0].Description)
	assert.Nil(t, attrs[1].Description, "no default sentence for a selector an ancestor requires: omission is impossible on that path")
	assert.Equal(t, `Optional when type is "OTEL" and auth_type is "HEADER" (or omitted) and mode is "FAST". Optional when type is "OTEL" and auth_type is "HEADER" (or omitted) and mode is "SAFE".`, *attrs[2].Description, "the mode clause claims no `(or omitted)` for a selector an ancestor requires")
}
