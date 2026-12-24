package schema_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mongodb/terraform-provider-mongodbatlas/tools/codegen/codespec"
	"github.com/mongodb/terraform-provider-mongodbatlas/tools/codegen/gofilegen/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGenerateSchemaAttributes_CreateOnly(t *testing.T) {
	tests := map[string]struct {
		attribute       codespec.Attribute
		hasPlanModifier bool
	}{
		"No create_only - no plan modifiers": {
			attribute: codespec.Attribute{
				TFSchemaName:             "test_string",
				TFModelName:              "TestString",
				String:                   &codespec.StringAttribute{},
				ComputedOptionalRequired: codespec.Optional,
				CreateOnly:               false,
			},
			hasPlanModifier: false,
		},
		"String attribute with create_only - uses CreateOnly()": {
			attribute: codespec.Attribute{
				TFSchemaName:             "test_string",
				TFModelName:              "TestString",
				String:                   &codespec.StringAttribute{},
				ComputedOptionalRequired: codespec.Optional,
				CreateOnly:               true,
			},
			hasPlanModifier: true,
		},
		"Bool attribute with create_only but no default - uses CreateOnly()": {
			attribute: codespec.Attribute{
				TFSchemaName:             "test_bool",
				TFModelName:              "TestBool",
				Bool:                     &codespec.BoolAttribute{},
				ComputedOptionalRequired: codespec.Optional,
				CreateOnly:               true,
			},
			hasPlanModifier: true,
		},
		"Bool attribute with create_only and default true - uses CreateOnlyBoolWithDefault(true)": {
			attribute: codespec.Attribute{
				TFSchemaName:             "test_bool",
				TFModelName:              "TestBool",
				Bool:                     &codespec.BoolAttribute{Default: new(true)},
				ComputedOptionalRequired: codespec.ComputedOptional,
				CreateOnly:               true,
			},
			hasPlanModifier: true,
		},
		"Bool attribute with create_only and default false - uses CreateOnlyBoolWithDefault(false)": {
			attribute: codespec.Attribute{
				TFSchemaName:             "test_bool",
				TFModelName:              "TestBool",
				Bool:                     &codespec.BoolAttribute{Default: new(false)},
				ComputedOptionalRequired: codespec.ComputedOptional,
				CreateOnly:               true,
			},
			hasPlanModifier: true,
		},
		"Optional bool with create_only and a spec default - uses CreateOnly() so the default is not injected": {
			attribute: codespec.Attribute{
				TFSchemaName:             "test_optional_bool",
				TFModelName:              "TestOptionalBool",
				Bool:                     &codespec.BoolAttribute{Default: new(false)},
				ComputedOptionalRequired: codespec.Optional,
				CreateOnly:               true,
			},
			hasPlanModifier: true,
		},
		"Int64 attribute with create_only - uses CreateOnly()": {
			attribute: codespec.Attribute{
				TFSchemaName:             "test_int",
				TFModelName:              "TestInt",
				Int64:                    &codespec.Int64Attribute{},
				ComputedOptionalRequired: codespec.Optional,
				CreateOnly:               true,
			},
			hasPlanModifier: true,
		},
		"Computed attribute with create_only - uses CreateOnly() (model is enforced)": {
			attribute: codespec.Attribute{
				TFSchemaName:             "test_computed",
				TFModelName:              "TestComputed",
				String:                   &codespec.StringAttribute{},
				ComputedOptionalRequired: codespec.Computed,
				CreateOnly:               true,
			},
			hasPlanModifier: true,
		},
		"ComputedOptional attribute with create_only - uses CreateOnly()": {
			attribute: codespec.Attribute{
				TFSchemaName:             "test_computed_optional",
				TFModelName:              "TestComputedOptional",
				String:                   &codespec.StringAttribute{},
				ComputedOptionalRequired: codespec.ComputedOptional,
				CreateOnly:               true,
			},
			hasPlanModifier: true,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			result, err := schema.GenerateSchemaAttributes([]codespec.Attribute{tc.attribute}, nil)
			require.NoError(t, err)
			code := result.Code
			if !tc.hasPlanModifier {
				assert.NotContains(t, code, "PlanModifiers:")
				return
			}
			assert.Contains(t, code, "PlanModifiers:")
			if tc.attribute.Bool != nil && tc.attribute.Bool.Default != nil &&
				tc.attribute.ComputedOptionalRequired == codespec.ComputedOptional {
				expected := fmt.Sprintf("customplanmodifier.CreateOnlyBoolWithDefault(%t)", *tc.attribute.Bool.Default)
				assert.Contains(t, code, expected)
				return
			}
			if tc.attribute.CreateOnly {
				assert.Contains(t, code, "customplanmodifier.CreateOnly()")
			}
		})
	}
}

func TestGenerateSchemaAttributes_ImmutableComputed(t *testing.T) {
	tests := map[string]struct {
		expectedPlanModifierFn string
		attribute              codespec.Attribute
		hasPlanModifier        bool
	}{
		"No ImmutableComputed - no plan modifiers": {
			attribute: codespec.Attribute{
				TFSchemaName:             "test_string",
				TFModelName:              "TestString",
				String:                   &codespec.StringAttribute{},
				ComputedOptionalRequired: codespec.Computed,
				ImmutableComputed:        false,
			},
			hasPlanModifier: false,
		},
		"String attribute with ImmutableComputed": {
			attribute: codespec.Attribute{
				TFSchemaName:             "test_string",
				TFModelName:              "TestString",
				String:                   &codespec.StringAttribute{},
				ComputedOptionalRequired: codespec.Computed,
				ImmutableComputed:        true,
			},
			hasPlanModifier:        true,
			expectedPlanModifierFn: "stringplanmodifier.UseStateForUnknown()",
		},
		"Sensitive string attribute with ImmutableComputed": {
			attribute: codespec.Attribute{
				TFSchemaName:             "secret",
				TFModelName:              "Secret",
				String:                   &codespec.StringAttribute{},
				ComputedOptionalRequired: codespec.Computed,
				Sensitive:                true,
				ImmutableComputed:        true,
			},
			hasPlanModifier:        true,
			expectedPlanModifierFn: "stringplanmodifier.UseStateForUnknown()",
		},
		"Bool attribute with ImmutableComputed": {
			attribute: codespec.Attribute{
				TFSchemaName:             "test_bool",
				TFModelName:              "TestBool",
				Bool:                     &codespec.BoolAttribute{},
				ComputedOptionalRequired: codespec.Computed,
				ImmutableComputed:        true,
			},
			hasPlanModifier:        true,
			expectedPlanModifierFn: "boolplanmodifier.UseStateForUnknown()",
		},
		"Int64 attribute with ImmutableComputed": {
			attribute: codespec.Attribute{
				TFSchemaName:             "test_int",
				TFModelName:              "TestInt",
				Int64:                    &codespec.Int64Attribute{},
				ComputedOptionalRequired: codespec.Computed,
				ImmutableComputed:        true,
			},
			hasPlanModifier:        true,
			expectedPlanModifierFn: "int64planmodifier.UseStateForUnknown()",
		},
		"Float64 attribute with ImmutableComputed": {
			attribute: codespec.Attribute{
				TFSchemaName:             "test_float",
				TFModelName:              "TestFloat",
				Float64:                  &codespec.Float64Attribute{},
				ComputedOptionalRequired: codespec.Computed,
				ImmutableComputed:        true,
			},
			hasPlanModifier:        true,
			expectedPlanModifierFn: "float64planmodifier.UseStateForUnknown()",
		},
		"Number attribute with ImmutableComputed": {
			attribute: codespec.Attribute{
				TFSchemaName:             "test_number",
				TFModelName:              "TestNumber",
				Number:                   &codespec.NumberAttribute{},
				ComputedOptionalRequired: codespec.Computed,
				ImmutableComputed:        true,
			},
			hasPlanModifier:        true,
			expectedPlanModifierFn: "numberplanmodifier.UseStateForUnknown()",
		},
		"List attribute with ImmutableComputed": {
			attribute: codespec.Attribute{
				TFSchemaName:             "test_list",
				TFModelName:              "TestList",
				List:                     &codespec.ListAttribute{ElementType: codespec.String},
				ComputedOptionalRequired: codespec.Computed,
				ImmutableComputed:        true,
			},
			hasPlanModifier:        true,
			expectedPlanModifierFn: "listplanmodifier.UseStateForUnknown()",
		},
		"Map attribute with ImmutableComputed": {
			attribute: codespec.Attribute{
				TFSchemaName:             "test_map",
				TFModelName:              "TestMap",
				Map:                      &codespec.MapAttribute{ElementType: codespec.String},
				ComputedOptionalRequired: codespec.Computed,
				ImmutableComputed:        true,
			},
			hasPlanModifier:        true,
			expectedPlanModifierFn: "mapplanmodifier.UseStateForUnknown()",
		},
		"Set attribute with ImmutableComputed": {
			attribute: codespec.Attribute{
				TFSchemaName:             "test_set",
				TFModelName:              "TestSet",
				Set:                      &codespec.SetAttribute{ElementType: codespec.String},
				ComputedOptionalRequired: codespec.Computed,
				ImmutableComputed:        true,
			},
			hasPlanModifier:        true,
			expectedPlanModifierFn: "setplanmodifier.UseStateForUnknown()",
		},
		"ListNested attribute with ImmutableComputed": {
			attribute: codespec.Attribute{
				TFSchemaName: "test_list_nested",
				TFModelName:  "TestListNested",
				ListNested: &codespec.ListNestedAttribute{
					NestedObject: codespec.NestedAttributeObject{
						Attributes: codespec.Attributes{
							{TFSchemaName: "inner", TFModelName: "Inner", String: &codespec.StringAttribute{}, ComputedOptionalRequired: codespec.Computed},
						},
					},
				},
				ComputedOptionalRequired: codespec.Computed,
				ImmutableComputed:        true,
			},
			hasPlanModifier:        true,
			expectedPlanModifierFn: "listplanmodifier.UseStateForUnknown()",
		},
		"SetNested attribute with ImmutableComputed": {
			attribute: codespec.Attribute{
				TFSchemaName: "test_set_nested",
				TFModelName:  "TestSetNested",
				SetNested: &codespec.SetNestedAttribute{
					NestedObject: codespec.NestedAttributeObject{
						Attributes: codespec.Attributes{
							{TFSchemaName: "inner", TFModelName: "Inner", String: &codespec.StringAttribute{}, ComputedOptionalRequired: codespec.Computed},
						},
					},
				},
				ComputedOptionalRequired: codespec.Computed,
				ImmutableComputed:        true,
			},
			hasPlanModifier:        true,
			expectedPlanModifierFn: "setplanmodifier.UseStateForUnknown()",
		},
		"MapNested attribute with ImmutableComputed": {
			attribute: codespec.Attribute{
				TFSchemaName: "test_map_nested",
				TFModelName:  "TestMapNested",
				MapNested: &codespec.MapNestedAttribute{
					NestedObject: codespec.NestedAttributeObject{
						Attributes: codespec.Attributes{
							{TFSchemaName: "inner", TFModelName: "Inner", String: &codespec.StringAttribute{}, ComputedOptionalRequired: codespec.Computed},
						},
					},
				},
				ComputedOptionalRequired: codespec.Computed,
				ImmutableComputed:        true,
			},
			hasPlanModifier:        true,
			expectedPlanModifierFn: "mapplanmodifier.UseStateForUnknown()",
		},
		"SingleNested attribute with ImmutableComputed": {
			attribute: codespec.Attribute{
				TFSchemaName: "test_single_nested",
				TFModelName:  "TestSingleNested",
				SingleNested: &codespec.SingleNestedAttribute{
					NestedObject: codespec.NestedAttributeObject{
						Attributes: codespec.Attributes{
							{TFSchemaName: "inner", TFModelName: "Inner", String: &codespec.StringAttribute{}, ComputedOptionalRequired: codespec.Computed},
						},
					},
				},
				ComputedOptionalRequired: codespec.Computed,
				ImmutableComputed:        true,
			},
			hasPlanModifier:        true,
			expectedPlanModifierFn: "objectplanmodifier.UseStateForUnknown()",
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			result, err := schema.GenerateSchemaAttributes([]codespec.Attribute{tc.attribute}, nil)
			require.NoError(t, err)
			code := result.Code
			if !tc.hasPlanModifier {
				assert.NotContains(t, code, "PlanModifiers:")
				return
			}
			assert.Contains(t, code, "PlanModifiers:")
			assert.Contains(t, code, tc.expectedPlanModifierFn)
		})
	}
}

func TestGenerateSchemaAttributes_RequiresReplace(t *testing.T) {
	tests := map[string]struct {
		expectedPlanModifier string
		attribute            codespec.Attribute
	}{
		"Required string uses RequiresReplace": {
			attribute: codespec.Attribute{
				TFSchemaName:             "test_string",
				TFModelName:              "TestString",
				String:                   &codespec.StringAttribute{},
				ComputedOptionalRequired: codespec.Required,
				RequiresReplace:          true,
			},
			expectedPlanModifier: "PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()}",
		},
		"Optional bool uses RequiresReplace": {
			attribute: codespec.Attribute{
				TFSchemaName:             "test_bool",
				TFModelName:              "TestBool",
				Bool:                     &codespec.BoolAttribute{},
				ComputedOptionalRequired: codespec.Optional,
				RequiresReplace:          true,
			},
			expectedPlanModifier: "PlanModifiers: []planmodifier.Bool{boolplanmodifier.RequiresReplace()}",
		},
		"Optional+Computed string uses RequiresReplaceIfConfigured": {
			attribute: codespec.Attribute{
				TFSchemaName:             "test_string",
				TFModelName:              "TestString",
				String:                   &codespec.StringAttribute{},
				ComputedOptionalRequired: codespec.ComputedOptional,
				RequiresReplace:          true,
			},
			expectedPlanModifier: "PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplaceIfConfigured()}",
		},
		"Optional+Computed with ImmutableComputed keeps both modifiers": {
			attribute: codespec.Attribute{
				TFSchemaName:             "test_int",
				TFModelName:              "TestInt",
				Int64:                    &codespec.Int64Attribute{},
				ComputedOptionalRequired: codespec.ComputedOptional,
				RequiresReplace:          true,
				ImmutableComputed:        true,
			},
			expectedPlanModifier: "PlanModifiers: []planmodifier.Int64{int64planmodifier.RequiresReplaceIfConfigured(), int64planmodifier.UseStateForUnknown()}",
		},
		"Required set uses RequiresReplace": {
			attribute: codespec.Attribute{
				TFSchemaName:             "test_set",
				TFModelName:              "TestSet",
				Set:                      &codespec.SetAttribute{ElementType: codespec.String},
				ComputedOptionalRequired: codespec.Required,
				RequiresReplace:          true,
			},
			expectedPlanModifier: "PlanModifiers: []planmodifier.Set{setplanmodifier.RequiresReplace()}",
		},
		"SingleNested attribute uses RequiresReplace": {
			attribute: codespec.Attribute{
				TFSchemaName: "test_single_nested",
				TFModelName:  "TestSingleNested",
				SingleNested: &codespec.SingleNestedAttribute{
					NestedObject: codespec.NestedAttributeObject{
						Attributes: codespec.Attributes{
							{TFSchemaName: "inner", TFModelName: "Inner", String: &codespec.StringAttribute{}, ComputedOptionalRequired: codespec.Required},
						},
					},
				},
				ComputedOptionalRequired: codespec.Required,
				RequiresReplace:          true,
			},
			expectedPlanModifier: "PlanModifiers: []planmodifier.Object{objectplanmodifier.RequiresReplace()}",
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			result, err := schema.GenerateSchemaAttributes([]codespec.Attribute{tc.attribute}, nil)
			require.NoError(t, err)
			assert.Contains(t, result.Code, tc.expectedPlanModifier)
			assert.NotContains(t, result.Code, "customplanmodifier.CreateOnly()")
		})
	}
}

func TestGenerateSchemaAttributes_RequestOnlyRequiredOnCreate(t *testing.T) {
	tests := map[string]struct {
		attribute       codespec.Attribute
		hasPlanModifier bool
	}{
		"No RequestOnlyRequiredOnCreate - no plan modifiers": {
			attribute: codespec.Attribute{
				TFSchemaName:                "test_string",
				TFModelName:                 "TestString",
				String:                      &codespec.StringAttribute{},
				ComputedOptionalRequired:    codespec.Optional,
				RequestOnlyRequiredOnCreate: false,
			},
			hasPlanModifier: false,
		},
		"RequestOnlyRequiredOnCreate - uses RequestOnlyRequiredOnCreate()": {
			attribute: codespec.Attribute{
				TFSchemaName:                "test_string",
				TFModelName:                 "TestString",
				String:                      &codespec.StringAttribute{},
				ComputedOptionalRequired:    codespec.Optional,
				RequestOnlyRequiredOnCreate: true,
			},
			hasPlanModifier: true,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			result, err := schema.GenerateSchemaAttributes([]codespec.Attribute{tc.attribute}, nil)
			require.NoError(t, err)
			code := result.Code
			if !tc.hasPlanModifier {
				assert.NotContains(t, code, "PlanModifiers:")
				return
			}
			assert.Contains(t, code, "PlanModifiers:")
			if tc.attribute.RequestOnlyRequiredOnCreate {
				assert.Contains(t, code, "customplanmodifier.RequestOnlyRequiredOnCreate()")
			}
		})
	}
}

func TestGenerateSchemaAttributes_DiscriminatorValidator(t *testing.T) {
	disc := &codespec.Discriminator{
		PropertyName: codespec.DiscriminatorAttrName{APIName: "type", TFSchemaName: "type"},
		Mapping: map[string]codespec.DiscriminatorType{
			"Cluster": {
				Allowed:  []codespec.DiscriminatorAttrName{{TFSchemaName: "cluster_name"}, {TFSchemaName: "db_role"}},
				Required: []codespec.DiscriminatorAttrName{{TFSchemaName: "cluster_name"}},
			},
			"Https": {
				Allowed: []codespec.DiscriminatorAttrName{{TFSchemaName: "url"}, {TFSchemaName: "headers"}},
			},
			"Sample": {
				Allowed: []codespec.DiscriminatorAttrName{},
			},
		},
	}

	attr := codespec.Attribute{
		TFSchemaName:             "type",
		TFModelName:              "Type",
		String:                   &codespec.StringAttribute{},
		ComputedOptionalRequired: codespec.Required,
	}

	result, err := schema.GenerateSchemaAttributes([]codespec.Attribute{attr}, disc)
	require.NoError(t, err)
	code := result.Code

	assert.Contains(t, code, "Validators:")
	assert.Contains(t, code, "customvalidator.ValidateDiscriminator")
	assert.Contains(t, code, "customvalidator.DiscriminatorDefinition")
	assert.Contains(t, code, "customvalidator.VariantDefinition")

	assert.Contains(t, code, `"Cluster"`)
	assert.Contains(t, code, `"Https"`)
	assert.Contains(t, code, `"Sample"`)
	assert.Contains(t, code, `"cluster_name"`)
	assert.Contains(t, code, `"db_role"`)
	assert.Contains(t, code, `"url"`)
	assert.Contains(t, code, `"headers"`)

	// Verify sorted order: Cluster before Https before Sample
	clusterIdx := strings.Index(code, `"Cluster"`)
	httpsIdx := strings.Index(code, `"Https"`)
	sampleIdx := strings.Index(code, `"Sample"`)
	assert.Greater(t, httpsIdx, clusterIdx, "Cluster should come before Https")
	assert.Greater(t, sampleIdx, httpsIdx, "Https should come before Sample")

	// Verify Required is emitted for Cluster
	assert.Contains(t, code, "Required: []string{")

	// Verify imports
	assert.Contains(t, result.Imports, "github.com/hashicorp/terraform-plugin-framework/schema/validator")
	assert.Contains(t, result.Imports, "github.com/mongodb/terraform-provider-mongodbatlas/internal/common/autogen/customvalidator")
}

func TestGenerateSchemaAttributes_DiscriminatorSkipValidation(t *testing.T) {
	disc := &codespec.Discriminator{
		PropertyName:   codespec.DiscriminatorAttrName{APIName: "type", TFSchemaName: "type"},
		SkipValidation: true,
		Mapping: map[string]codespec.DiscriminatorType{
			"AWS": {Allowed: []codespec.DiscriminatorAttrName{{TFSchemaName: "aws_field"}}},
		},
	}

	attr := codespec.Attribute{
		TFSchemaName:             "type",
		TFModelName:              "Type",
		String:                   &codespec.StringAttribute{},
		ComputedOptionalRequired: codespec.Required,
	}

	result, err := schema.GenerateSchemaAttributes([]codespec.Attribute{attr}, disc)
	require.NoError(t, err)
	assert.NotContains(t, result.Code, "Validators:")
	assert.NotContains(t, result.Code, "customvalidator")
}

func TestGenerateSchemaAttributes_NestedDiscriminatorValidator(t *testing.T) {
	n := func(name string) codespec.DiscriminatorAttrName {
		return codespec.DiscriminatorAttrName{TFSchemaName: name}
	}
	newDisc := func(skipNested bool) *codespec.Discriminator {
		return &codespec.Discriminator{
			PropertyName: codespec.DiscriminatorAttrName{APIName: "type", TFSchemaName: "type"},
			Mapping: map[string]codespec.DiscriminatorType{
				"S3": {Allowed: []codespec.DiscriminatorAttrName{n("bucket")}},
				"OTEL": {
					Allowed:  []codespec.DiscriminatorAttrName{n("auth_type"), n("endpoint"), n("headers"), n("oauth_config")},
					Required: []codespec.DiscriminatorAttrName{n("endpoint")},
					Discriminator: &codespec.Discriminator{
						PropertyName:   n("auth_type"),
						SkipValidation: skipNested,
						Mapping: map[string]codespec.DiscriminatorType{
							"HEADER": {Allowed: []codespec.DiscriminatorAttrName{n("headers")}, Required: []codespec.DiscriminatorAttrName{n("headers")}},
							"OAUTH2": {Allowed: []codespec.DiscriminatorAttrName{n("oauth_config")}, Required: []codespec.DiscriminatorAttrName{n("oauth_config")}},
						},
					},
				},
			},
		}
	}
	attr := codespec.Attribute{
		TFSchemaName: "type", TFModelName: "Type", String: &codespec.StringAttribute{}, ComputedOptionalRequired: codespec.Required,
	}
	squash := func(s string) string { return strings.Join(strings.Fields(s), "") }

	t.Run("nested discriminator is emitted inside the parent variant", func(t *testing.T) {
		result, err := schema.GenerateSchemaAttributes([]codespec.Attribute{attr}, newDisc(false))
		require.NoError(t, err)
		expected := `"OTEL":{Allowed:[]string{"auth_type","endpoint","headers","oauth_config"},Required:[]string{"endpoint"},` +
			`Nested:&customvalidator.NestedDiscriminator{Property:"auth_type",Definition:customvalidator.DiscriminatorDefinition{` +
			`Mapping:map[string]customvalidator.VariantDefinition{` +
			`"HEADER":{Allowed:[]string{"headers"},Required:[]string{"headers"},},` +
			`"OAUTH2":{Allowed:[]string{"oauth_config"},Required:[]string{"oauth_config"},},},},},},`
		assert.Contains(t, squash(result.Code), expected)
		assert.Contains(t, result.Code, `"S3": {`)
	})

	t.Run("nested discriminator with SkipValidation is not emitted", func(t *testing.T) {
		result, err := schema.GenerateSchemaAttributes([]codespec.Attribute{attr}, newDisc(true))
		require.NoError(t, err)
		assert.NotContains(t, result.Code, "NestedDiscriminator")
		assert.Contains(t, result.Code, `"OTEL"`)
	})
}
