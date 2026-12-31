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
				Allowed:  attrNames("bucket"),
				Required: attrNames("bucket"),
			},
			"OTEL": {
				Allowed: []codespec.DiscriminatorAttrName{
					codespec.NewDiscriminatorAttrName("authType"),
					codespec.NewDiscriminatorAttrName("endpoint"),
					codespec.NewDiscriminatorAttrName("headers"),
					codespec.NewDiscriminatorAttrName("oauthConfig"),
				},
				Required: attrNames("endpoint"),
				Discriminator: &codespec.Discriminator{
					PropertyName: codespec.NewDiscriminatorAttrName("authType"),
					Mapping: map[string]codespec.DiscriminatorType{
						"HEADER": {
							Allowed:  attrNames("headers"),
							Required: attrNames("headers"),
						},
						"OAUTH2": {
							Allowed:  attrNames("oauthConfig"),
							Required: attrNames("oauthConfig"),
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
				Allowed: attrNames("headers"),
				Discriminator: &codespec.Discriminator{
					PropertyName: codespec.NewDiscriminatorAttrName("authType"),
					Mapping: map[string]codespec.DiscriminatorType{
						"API_KEY": {Allowed: attrNames("headers")},
					},
				},
			},
			"OTEL": {
				Allowed: attrNames("headers"),
				Discriminator: &codespec.Discriminator{
					PropertyName: codespec.NewDiscriminatorAttrName("authType"),
					Mapping: map[string]codespec.DiscriminatorType{
						"HEADER": {
							Allowed:  attrNames("headers"),
							Required: attrNames("headers"),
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
				Allowed: attrNames("headers"),
				Discriminator: &codespec.Discriminator{
					PropertyName: codespec.NewDiscriminatorAttrName("authType"),
					Mapping: map[string]codespec.DiscriminatorType{
						"HEADER": {
							Allowed: attrNames("headers"),
							Discriminator: &codespec.Discriminator{
								PropertyName: codespec.NewDiscriminatorAttrName("mode"),
								Mapping: map[string]codespec.DiscriminatorType{
									"FAST": {
										Allowed:  attrNames("headers"),
										Required: attrNames("headers"),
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
							Allowed:  attrNames("databricks"),
							Required: attrNames("databricks"),
						},
						"SNOWFLAKE_HORIZON": {
							Allowed:  attrNames("snowflake"),
							Required: attrNames("snowflake"),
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

func TestEnhanceDescriptions_AncestorRequiredStaysRequired(t *testing.T) {
	// token is required by the type=OTEL variant, by the nested auth_type=HEADER variant and merely
	// allowed by the deeper mode=FAST variant: the parent-wide requirement covers both deeper levels,
	// so neither a redundant "Must be set when" nor a contradictory "Optional when" is added.
	modeDisc := &codespec.Discriminator{
		PropertyName: codespec.NewDiscriminatorAttrName("mode"),
		Mapping: map[string]codespec.DiscriminatorType{
			"FAST": {Allowed: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("token")}},
		},
	}
	authTypeDisc := &codespec.Discriminator{
		PropertyName: codespec.NewDiscriminatorAttrName("authType"),
		Mapping: map[string]codespec.DiscriminatorType{
			"HEADER": {
				Allowed:       []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("token"), codespec.NewDiscriminatorAttrName("mode")},
				Required:      []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("token")},
				Discriminator: modeDisc,
			},
		},
	}
	rootDisc := &codespec.Discriminator{
		PropertyName: codespec.NewDiscriminatorAttrName("type"),
		Mapping: map[string]codespec.DiscriminatorType{
			"OTEL": {
				Allowed:       []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("authType"), codespec.NewDiscriminatorAttrName("token")},
				Required:      []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("token")},
				Discriminator: authTypeDisc,
			},
		},
	}
	attrs := codespec.Attributes{{TFSchemaName: "token", Description: conversion.StringPtr("Auth token.")}}

	codespec.EnhanceDescriptionsWithDiscriminator(attrs, rootDisc, false)

	assert.Equal(t, `Required for type: OTEL. Auth token.`, *attrs[0].Description)
}
