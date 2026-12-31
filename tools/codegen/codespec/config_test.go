package codespec_test

import (
	"bytes"
	"log"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/autogen/stringcase"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/conversion"
	"github.com/mongodb/terraform-provider-mongodbatlas/tools/codegen/codespec"
	"github.com/mongodb/terraform-provider-mongodbatlas/tools/codegen/config"
)

func TestApplyTimeoutTransformation(t *testing.T) {
	tests := map[string]struct {
		inputOperations  codespec.APIOperations
		expectedTimeouts []codespec.Operation
	}{
		"No wait blocks - no timeout attribute added": {
			inputOperations: codespec.APIOperations{
				Create: &codespec.APIOperation{},
				Read:   &codespec.APIOperation{},
				Update: &codespec.APIOperation{},
			},
			expectedTimeouts: nil,
		},
		"Create wait only": {
			inputOperations: codespec.APIOperations{
				Create: &codespec.APIOperation{
					Wait: &codespec.Wait{},
				},
				Read:   &codespec.APIOperation{},
				Update: &codespec.APIOperation{},
			},
			expectedTimeouts: []codespec.Operation{codespec.Create},
		},
		"Create, Update, Delete waits": {
			inputOperations: codespec.APIOperations{
				Create: &codespec.APIOperation{
					Wait: &codespec.Wait{},
				},
				Read: &codespec.APIOperation{},
				Update: &codespec.APIOperation{
					Wait: &codespec.Wait{},
				},
				Delete: &codespec.APIOperation{
					Wait: &codespec.Wait{},
				},
			},
			expectedTimeouts: []codespec.Operation{codespec.Create, codespec.Update, codespec.Delete},
		},
		"All operations with waits": {
			inputOperations: codespec.APIOperations{
				Create: &codespec.APIOperation{
					Wait: &codespec.Wait{},
				},
				Read: &codespec.APIOperation{
					Wait: &codespec.Wait{},
				},
				Update: &codespec.APIOperation{
					Wait: &codespec.Wait{},
				},
				Delete: &codespec.APIOperation{
					Wait: &codespec.Wait{},
				},
			},
			expectedTimeouts: []codespec.Operation{codespec.Create, codespec.Update, codespec.Read, codespec.Delete},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			resource := &codespec.Resource{
				Name: "test_resource",
				Schema: &codespec.Schema{
					Attributes: []codespec.Attribute{},
				},
				Operations: tc.inputOperations,
			}
			codespec.ApplyTimeoutTransformation(resource)
			if tc.expectedTimeouts == nil {
				assert.Empty(t, resource.Schema.Attributes)
			} else {
				assert.Len(t, resource.Schema.Attributes, 1)
				expectedAttr := codespec.Attribute{
					TFSchemaName: "timeouts",
					TFModelName:  "Timeouts",
					ReqBodyUsage: codespec.OmitAlways,
					Timeouts:     &codespec.TimeoutsAttribute{ConfigurableTimeouts: tc.expectedTimeouts},
				}
				assert.Equal(t, expectedAttr, resource.Schema.Attributes[0])
			}
		})
	}
}

func TestApplyDeleteOnCreateTimeoutTransformation(t *testing.T) {
	tests := map[string]struct {
		inputOperations                codespec.APIOperations
		shouldAddDeleteOnCreateTimeout bool
	}{
		"Create with wait and Delete operation - attribute added": {
			inputOperations: codespec.APIOperations{
				Create: &codespec.APIOperation{
					Wait: &codespec.Wait{},
				},
				Read:   &codespec.APIOperation{},
				Update: &codespec.APIOperation{},
				Delete: &codespec.APIOperation{},
			},
			shouldAddDeleteOnCreateTimeout: true,
		},
		"Create with wait but no Delete operation - attribute not added": {
			inputOperations: codespec.APIOperations{
				Create: &codespec.APIOperation{
					Wait: &codespec.Wait{},
				},
				Read:   &codespec.APIOperation{},
				Update: &codespec.APIOperation{},
			},
			shouldAddDeleteOnCreateTimeout: false,
		},
		"Create without wait but with Delete operation - attribute not added": {
			inputOperations: codespec.APIOperations{
				Create: &codespec.APIOperation{},
				Read:   &codespec.APIOperation{},
				Update: &codespec.APIOperation{},
				Delete: &codespec.APIOperation{},
			},
			shouldAddDeleteOnCreateTimeout: false,
		},
		"No Create wait and no Delete operation - attribute not added": {
			inputOperations: codespec.APIOperations{
				Create: &codespec.APIOperation{},
				Read:   &codespec.APIOperation{},
				Update: &codespec.APIOperation{},
			},
			shouldAddDeleteOnCreateTimeout: false,
		},
		"Create with wait, Update with wait, and Delete operation - attribute added": {
			inputOperations: codespec.APIOperations{
				Create: &codespec.APIOperation{
					Wait: &codespec.Wait{},
				},
				Read: &codespec.APIOperation{},
				Update: &codespec.APIOperation{
					Wait: &codespec.Wait{},
				},
				Delete: &codespec.APIOperation{
					Wait: &codespec.Wait{},
				},
			},
			shouldAddDeleteOnCreateTimeout: true,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			resource := &codespec.Resource{
				Name: "test_resource",
				Schema: &codespec.Schema{
					Attributes: []codespec.Attribute{},
				},
				Operations: tc.inputOperations,
			}
			codespec.ApplyDeleteOnCreateTimeoutTransformation(resource)
			if !tc.shouldAddDeleteOnCreateTimeout {
				assert.Empty(t, resource.Schema.Attributes)
			} else {
				assert.Len(t, resource.Schema.Attributes, 1)
				description := codespec.DeleteOnCreateTimeoutDescription
				expectedAttr := codespec.Attribute{
					TFSchemaName:             "delete_on_create_timeout",
					TFModelName:              "DeleteOnCreateTimeout",
					Bool:                     &codespec.BoolAttribute{Default: new(true)},
					Description:              &description,
					ReqBodyUsage:             codespec.OmitAlways,
					CreateOnly:               true,
					ComputedOptionalRequired: codespec.ComputedOptional,
				}
				assert.Equal(t, expectedAttr, resource.Schema.Attributes[0])
			}
		})
	}
}

func TestApplyTransformationsToResource_SpecDefaultWithOptionalOverride(t *testing.T) {
	tests := map[string]struct {
		expectOptional     bool
		expectedDefaultSet bool
		expectedCreateOnly bool
		optionalOverride   bool
	}{
		"Optional override keeps the spec default but still applies create_only": {
			optionalOverride:   true,
			expectOptional:     true,
			expectedDefaultSet: true,
			expectedCreateOnly: true,
		},
		"Without the override the spec default keeps computed optional without create only": {
			optionalOverride:   false,
			expectOptional:     false,
			expectedDefaultSet: true,
			expectedCreateOnly: false,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			attribute := codespec.Attribute{
				TFSchemaName:             "bool_with_default",
				TFModelName:              "BoolWithDefault",
				Bool:                     &codespec.BoolAttribute{Default: new(false)},
				ComputedOptionalRequired: codespec.ComputedOptional,
				ReqBodyUsage:             codespec.OmitInUpdateBody,
				PresentInAnyResponse:     false,
			}
			override := config.Override{}
			if tc.optionalOverride {
				override.Computability = &config.Computability{Optional: true}
			}
			resource := &codespec.Resource{
				Name: "test_resource",
				Schema: &codespec.Schema{
					Attributes: codespec.Attributes{attribute},
				},
				Operations: codespec.APIOperations{
					Create: &codespec.APIOperation{},
					Read:   &codespec.APIOperation{},
				},
			}
			resourceConfig := &config.Resource{
				SchemaOptions: config.SchemaOptions{
					Overrides: map[string]config.Override{"bool_with_default": override},
				},
			}
			require.NoError(t, codespec.ApplyTransformationsToResource(resourceConfig, resource))
			attr := resource.Schema.Attributes[0]
			expectedComputability := codespec.ComputedOptional
			if tc.expectOptional {
				expectedComputability = codespec.Optional
			}
			assert.Equal(t, expectedComputability, attr.ComputedOptionalRequired)
			// The spec default is retained: the schema generator ignores it for non-computed_optional
			// attributes, so it must not be stripped here.
			if tc.expectedDefaultSet {
				require.NotNil(t, attr.Bool.Default)
				assert.False(t, *attr.Bool.Default)
			} else {
				assert.Nil(t, attr.Bool.Default)
			}
			assert.Equal(t, tc.expectedCreateOnly, attr.CreateOnly)
		})
	}
}

func TestApplyTransformationsToResource_RequiresReplaceOverride(t *testing.T) {
	tests := map[string]struct {
		requiresReplace         *bool
		expectedErr             string
		computability           codespec.ComputedOptionalRequired
		reqBodyUsage            codespec.AttributeReqBodyUsage
		expectedRequiresReplace bool
		expectedCreateOnly      bool
	}{
		"Without the override a create-only attribute keeps CreateOnly": {
			computability:      codespec.Required,
			reqBodyUsage:       codespec.OmitInUpdateBody,
			expectedCreateOnly: true,
		},
		"Override set to false keeps CreateOnly": {
			requiresReplace:    new(false),
			computability:      codespec.Required,
			reqBodyUsage:       codespec.OmitInUpdateBody,
			expectedCreateOnly: true,
		},
		"Override replaces CreateOnly on a required attribute": {
			requiresReplace:         new(true),
			computability:           codespec.Required,
			reqBodyUsage:            codespec.OmitInUpdateBody,
			expectedRequiresReplace: true,
		},
		"Override applies to an updatable optional attribute": {
			requiresReplace:         new(true),
			computability:           codespec.Optional,
			reqBodyUsage:            codespec.AllRequestBodies,
			expectedRequiresReplace: true,
		},
		"Override applies to an optional computed attribute": {
			requiresReplace:         new(true),
			computability:           codespec.ComputedOptional,
			reqBodyUsage:            codespec.OmitInUpdateBody,
			expectedRequiresReplace: true,
		},
		"Override on a computed attribute fails": {
			requiresReplace: new(true),
			computability:   codespec.Computed,
			reqBodyUsage:    codespec.OmitAlways,
			expectedErr:     `requires_replace is not allowed on computed attribute "nested.attr"`,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			resource := &codespec.Resource{
				Name: "test_resource",
				Schema: &codespec.Schema{
					Attributes: codespec.Attributes{
						{
							TFSchemaName:             "nested",
							TFModelName:              "Nested",
							ComputedOptionalRequired: codespec.Required,
							SingleNested: &codespec.SingleNestedAttribute{
								NestedObject: codespec.NestedAttributeObject{
									Attributes: codespec.Attributes{
										{
											TFSchemaName:             "attr",
											TFModelName:              "Attr",
											String:                   &codespec.StringAttribute{},
											ComputedOptionalRequired: tc.computability,
											ReqBodyUsage:             tc.reqBodyUsage,
											PresentInAnyResponse:     true, // keeps RequestOnlyRequiredOnCreate out of the cases
										},
									},
								},
							},
						},
					},
				},
				Operations: codespec.APIOperations{
					Create: &codespec.APIOperation{},
					Read:   &codespec.APIOperation{},
				},
			}
			resourceConfig := &config.Resource{
				SchemaOptions: config.SchemaOptions{
					Overrides: map[string]config.Override{"nested.attr": {RequiresReplace: tc.requiresReplace}},
				},
			}
			err := codespec.ApplyTransformationsToResource(resourceConfig, resource)
			if tc.expectedErr != "" {
				require.ErrorContains(t, err, tc.expectedErr)
				return
			}
			require.NoError(t, err)
			attr := resource.Schema.Attributes[0].SingleNested.NestedObject.Attributes[0]
			assert.Equal(t, tc.expectedRequiresReplace, attr.RequiresReplace)
			assert.Equal(t, tc.expectedCreateOnly, attr.CreateOnly)
		})
	}
}

func TestApplyTransformationsToDataSources_RequiresReplaceOverrideIgnored(t *testing.T) {
	ds := &codespec.DataSources{
		Singular: &codespec.Schema{
			Attributes: codespec.Attributes{
				{
					TFSchemaName:             "name",
					TFModelName:              "Name",
					String:                   &codespec.StringAttribute{},
					ComputedOptionalRequired: codespec.Computed,
					ReqBodyUsage:             codespec.OmitAlways,
				},
			},
		},
	}
	dsConfig := &config.DataSources{
		SchemaOptions: config.SchemaOptions{
			Overrides: map[string]config.Override{"name": {RequiresReplace: new(true)}},
		},
	}
	require.NoError(t, codespec.ApplyTransformationsToDataSources(dsConfig, ds))
	assert.False(t, ds.Singular.Attributes[0].RequiresReplace)
}

func TestApplyTransformationsToResource_AliasAttributeTransformation(t *testing.T) {
	tests := map[string]struct {
		inputResource      *codespec.Resource
		inputConfig        *config.Resource
		expectedAttributes codespec.Attributes
	}{
		"Root-level simple alias renames attribute preserving APIName": {
			inputConfig: &config.Resource{
				SchemaOptions: config.SchemaOptions{
					Aliases: map[string]string{
						"groupId": "projectId",
					},
				},
			},
			inputResource: &codespec.Resource{
				Schema: &codespec.Schema{
					Attributes: codespec.Attributes{
						{
							TFSchemaName:             "group_id",
							TFModelName:              "GroupId",
							APIName:                  "groupId",
							ComputedOptionalRequired: codespec.Required,
							String:                   &codespec.StringAttribute{},
							ReqBodyUsage:             codespec.OmitAlways,
						},
						{
							TFSchemaName:             "name",
							TFModelName:              "Name",
							APIName:                  "name",
							ComputedOptionalRequired: codespec.Computed,
							String:                   &codespec.StringAttribute{},
							ReqBodyUsage:             codespec.OmitAlways,
						},
					},
				},
				Operations: codespec.APIOperations{
					Create: &codespec.APIOperation{},
					Read:   &codespec.APIOperation{},
				},
			},
			expectedAttributes: codespec.Attributes{
				{
					TFSchemaName:             "project_id",
					TFModelName:              "ProjectId",
					APIName:                  "groupId", // preserved for apiname tag
					ComputedOptionalRequired: codespec.Required,
					String:                   &codespec.StringAttribute{},
					ReqBodyUsage:             codespec.OmitAlways,
					CreateOnly:               true, // OmitAlways + Required triggers createOnly
				},
				{
					TFSchemaName:             "name",
					TFModelName:              "Name",
					APIName:                  "name",
					ComputedOptionalRequired: codespec.Computed,
					String:                   &codespec.StringAttribute{},
					ReqBodyUsage:             codespec.OmitAlways,
				},
			},
		},
		"Path-based nested alias only renames targeted nested attribute": {
			inputConfig: &config.Resource{
				SchemaOptions: config.SchemaOptions{
					Aliases: map[string]string{
						"nestedObjA.innerAttr": "renamedAttr",
					},
				},
			},
			inputResource: &codespec.Resource{
				Schema: &codespec.Schema{
					Attributes: codespec.Attributes{
						{
							TFSchemaName:             "nested_obj_a",
							TFModelName:              "NestedObjA",
							APIName:                  "nestedObjA",
							ComputedOptionalRequired: codespec.Computed,
							ListNested: &codespec.ListNestedAttribute{
								NestedObject: codespec.NestedAttributeObject{
									Attributes: codespec.Attributes{
										{
											TFSchemaName:             "inner_attr",
											TFModelName:              "InnerAttr",
											APIName:                  "innerAttr",
											ComputedOptionalRequired: codespec.Computed,
											String:                   &codespec.StringAttribute{},
											ReqBodyUsage:             codespec.OmitAlways,
										},
									},
								},
							},
							ReqBodyUsage: codespec.OmitAlways,
						},
						{
							TFSchemaName:             "nested_obj_b",
							TFModelName:              "NestedObjB",
							APIName:                  "nestedObjB",
							ComputedOptionalRequired: codespec.Computed,
							ListNested: &codespec.ListNestedAttribute{
								NestedObject: codespec.NestedAttributeObject{
									Attributes: codespec.Attributes{
										{
											TFSchemaName:             "inner_attr",
											TFModelName:              "InnerAttr",
											APIName:                  "innerAttr",
											ComputedOptionalRequired: codespec.Computed,
											String:                   &codespec.StringAttribute{},
											ReqBodyUsage:             codespec.OmitAlways,
										},
									},
								},
							},
							ReqBodyUsage: codespec.OmitAlways,
						},
					},
				},
				Operations: codespec.APIOperations{
					Create: &codespec.APIOperation{},
					Read:   &codespec.APIOperation{},
				},
			},
			expectedAttributes: codespec.Attributes{
				{
					TFSchemaName:             "nested_obj_a",
					TFModelName:              "NestedObjA",
					APIName:                  "nestedObjA",
					ComputedOptionalRequired: codespec.Computed,
					ListNested: &codespec.ListNestedAttribute{
						NestedObject: codespec.NestedAttributeObject{
							Attributes: codespec.Attributes{
								{
									// Renamed via path-based alias
									TFSchemaName:             "renamed_attr",
									TFModelName:              "RenamedAttr",
									APIName:                  "innerAttr", // preserved
									ComputedOptionalRequired: codespec.Computed,
									String:                   &codespec.StringAttribute{},
									ReqBodyUsage:             codespec.OmitAlways,
								},
							},
						},
					},
					ReqBodyUsage: codespec.OmitAlways,
				},
				{
					TFSchemaName:             "nested_obj_b",
					TFModelName:              "NestedObjB",
					APIName:                  "nestedObjB",
					ComputedOptionalRequired: codespec.Computed,
					ListNested: &codespec.ListNestedAttribute{
						NestedObject: codespec.NestedAttributeObject{
							Attributes: codespec.Attributes{
								{
									// NOT renamed - path-based alias is scoped to nestedObjA only
									TFSchemaName:             "inner_attr",
									TFModelName:              "InnerAttr",
									APIName:                  "innerAttr",
									ComputedOptionalRequired: codespec.Computed,
									String:                   &codespec.StringAttribute{},
									ReqBodyUsage:             codespec.OmitAlways,
								},
							},
						},
					},
					ReqBodyUsage: codespec.OmitAlways,
				},
			},
		},
		"Non-dotted alias does NOT rename same-named nested attribute": {
			inputConfig: &config.Resource{
				SchemaOptions: config.SchemaOptions{
					Aliases: map[string]string{
						"innerAttr": "renamedAttr",
					},
				},
			},
			inputResource: &codespec.Resource{
				Schema: &codespec.Schema{
					Attributes: codespec.Attributes{
						{
							TFSchemaName:             "inner_attr",
							TFModelName:              "InnerAttr",
							APIName:                  "innerAttr",
							ComputedOptionalRequired: codespec.Required,
							String:                   &codespec.StringAttribute{},
							ReqBodyUsage:             codespec.OmitAlways,
						},
						{
							TFSchemaName:             "nested_obj",
							TFModelName:              "NestedObj",
							APIName:                  "nestedObj",
							ComputedOptionalRequired: codespec.Computed,
							SingleNested: &codespec.SingleNestedAttribute{
								NestedObject: codespec.NestedAttributeObject{
									Attributes: codespec.Attributes{
										{
											TFSchemaName:             "inner_attr",
											TFModelName:              "InnerAttr",
											APIName:                  "innerAttr",
											ComputedOptionalRequired: codespec.Computed,
											String:                   &codespec.StringAttribute{},
											ReqBodyUsage:             codespec.OmitAlways,
										},
									},
								},
							},
							ReqBodyUsage: codespec.OmitAlways,
						},
					},
				},
				Operations: codespec.APIOperations{
					Create: &codespec.APIOperation{},
					Read:   &codespec.APIOperation{},
				},
			},
			expectedAttributes: codespec.Attributes{
				{
					TFSchemaName:             "renamed_attr",
					TFModelName:              "RenamedAttr",
					APIName:                  "innerAttr", // preserved
					ComputedOptionalRequired: codespec.Required,
					String:                   &codespec.StringAttribute{},
					ReqBodyUsage:             codespec.OmitAlways,
					CreateOnly:               true,
				},
				{
					TFSchemaName:             "nested_obj",
					TFModelName:              "NestedObj",
					APIName:                  "nestedObj",
					ComputedOptionalRequired: codespec.Computed,
					SingleNested: &codespec.SingleNestedAttribute{
						NestedObject: codespec.NestedAttributeObject{
							Attributes: codespec.Attributes{
								{
									// NOT renamed - non-dotted alias only applies at root level
									TFSchemaName:             "inner_attr",
									TFModelName:              "InnerAttr",
									APIName:                  "innerAttr",
									ComputedOptionalRequired: codespec.Computed,
									String:                   &codespec.StringAttribute{},
									ReqBodyUsage:             codespec.OmitAlways,
								},
							},
						},
					},
					ReqBodyUsage: codespec.OmitAlways,
				},
			},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			err := codespec.ApplyTransformationsToResource(tc.inputConfig, tc.inputResource)
			require.NoError(t, err)
			assert.Equal(t, tc.expectedAttributes, tc.inputResource.Schema.Attributes)
		})
	}
}

func TestApplyTransformationsToResource_AliasDiscriminatorTransformation(t *testing.T) {
	tests := map[string]struct {
		inputResource      *codespec.Resource
		inputConfig        *config.Resource
		expectedDiscrim    *codespec.Discriminator
		expectedAttributes codespec.Attributes
	}{
		"Root-level discriminator property and variant lists renamed by alias": {
			inputConfig: &config.Resource{
				SchemaOptions: config.SchemaOptions{
					Aliases: map[string]string{
						"typeField": "kind",
					},
				},
			},
			inputResource: &codespec.Resource{
				Schema: &codespec.Schema{
					Discriminator: &codespec.Discriminator{
						PropertyName: codespec.NewDiscriminatorAttrName("typeField"),
						Mapping: map[string]codespec.DiscriminatorType{
							"VariantA": {
								Allowed:  []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("typeField"), codespec.NewDiscriminatorAttrName("variantAAttr")},
								Required: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("typeField")},
							},
							"VariantB": {
								Allowed:  []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("typeField"), codespec.NewDiscriminatorAttrName("variantBAttr")},
								Required: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("typeField")},
							},
						},
					},
					Attributes: codespec.Attributes{
						{
							TFSchemaName:             "type_field",
							TFModelName:              "TypeField",
							APIName:                  "typeField",
							ComputedOptionalRequired: codespec.Required,
							String:                   &codespec.StringAttribute{},
							ReqBodyUsage:             codespec.AllRequestBodies,
						},
						{
							TFSchemaName:             "variant_a_attr",
							TFModelName:              "VariantAAttr",
							APIName:                  "variantAAttr",
							ComputedOptionalRequired: codespec.Computed,
							String:                   &codespec.StringAttribute{},
							ReqBodyUsage:             codespec.OmitAlways,
						},
					},
				},
				Operations: codespec.APIOperations{
					Create: &codespec.APIOperation{},
					Read:   &codespec.APIOperation{},
				},
			},
			expectedAttributes: codespec.Attributes{
				{
					TFSchemaName:             "kind",
					TFModelName:              "Kind",
					APIName:                  "typeField", // preserved
					ComputedOptionalRequired: codespec.Required,
					String:                   &codespec.StringAttribute{},
					ReqBodyUsage:             codespec.AllRequestBodies,
				},
				{
					TFSchemaName:             "variant_a_attr",
					TFModelName:              "VariantAAttr",
					APIName:                  "variantAAttr",
					ComputedOptionalRequired: codespec.Computed,
					String:                   &codespec.StringAttribute{},
					ReqBodyUsage:             codespec.OmitAlways,
				},
			},
			expectedDiscrim: &codespec.Discriminator{
				PropertyName: codespec.DiscriminatorAttrName{APIName: "typeField", TFSchemaName: "kind"},
				Mapping: map[string]codespec.DiscriminatorType{
					"VariantA": {
						Allowed:  []codespec.DiscriminatorAttrName{{APIName: "typeField", TFSchemaName: "kind"}, {APIName: "variantAAttr", TFSchemaName: "variant_a_attr"}},
						Required: []codespec.DiscriminatorAttrName{{APIName: "typeField", TFSchemaName: "kind"}},
					},
					"VariantB": {
						Allowed:  []codespec.DiscriminatorAttrName{{APIName: "typeField", TFSchemaName: "kind"}, {APIName: "variantBAttr", TFSchemaName: "variant_b_attr"}},
						Required: []codespec.DiscriminatorAttrName{{APIName: "typeField", TFSchemaName: "kind"}},
					},
				},
			},
		},
		"Nested discriminator with path-based alias renames variant entries": {
			inputConfig: &config.Resource{
				SchemaOptions: config.SchemaOptions{
					Aliases: map[string]string{
						"nestedObj.innerType": "innerKind",
					},
				},
			},
			inputResource: &codespec.Resource{
				Schema: &codespec.Schema{
					Attributes: codespec.Attributes{
						{
							TFSchemaName:             "nested_obj",
							TFModelName:              "NestedObj",
							APIName:                  "nestedObj",
							ComputedOptionalRequired: codespec.Computed,
							SingleNested: &codespec.SingleNestedAttribute{
								NestedObject: codespec.NestedAttributeObject{
									Discriminator: &codespec.Discriminator{
										PropertyName: codespec.NewDiscriminatorAttrName("innerType"),
										Mapping: map[string]codespec.DiscriminatorType{
											"TypeA": {
												Allowed:  []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("attrA"), codespec.NewDiscriminatorAttrName("innerType")},
												Required: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("innerType")},
											},
										},
									},
									Attributes: codespec.Attributes{
										{
											TFSchemaName:             "inner_type",
											TFModelName:              "InnerType",
											APIName:                  "innerType",
											ComputedOptionalRequired: codespec.Computed,
											String:                   &codespec.StringAttribute{},
											ReqBodyUsage:             codespec.OmitAlways,
										},
										{
											TFSchemaName:             "attr_a",
											TFModelName:              "AttrA",
											APIName:                  "attrA",
											ComputedOptionalRequired: codespec.Computed,
											String:                   &codespec.StringAttribute{},
											ReqBodyUsage:             codespec.OmitAlways,
										},
									},
								},
							},
							ReqBodyUsage: codespec.OmitAlways,
						},
					},
				},
				Operations: codespec.APIOperations{
					Create: &codespec.APIOperation{},
					Read:   &codespec.APIOperation{},
				},
			},
			expectedAttributes: codespec.Attributes{
				{
					TFSchemaName:             "nested_obj",
					TFModelName:              "NestedObj",
					APIName:                  "nestedObj",
					ComputedOptionalRequired: codespec.Computed,
					SingleNested: &codespec.SingleNestedAttribute{
						NestedObject: codespec.NestedAttributeObject{
							Discriminator: &codespec.Discriminator{
								PropertyName:   codespec.DiscriminatorAttrName{APIName: "innerType", TFSchemaName: "inner_kind"},
								SkipValidation: true,
								Mapping: map[string]codespec.DiscriminatorType{
									"TypeA": {
										Allowed:  []codespec.DiscriminatorAttrName{{APIName: "attrA", TFSchemaName: "attr_a"}, {APIName: "innerType", TFSchemaName: "inner_kind"}},
										Required: []codespec.DiscriminatorAttrName{{APIName: "innerType", TFSchemaName: "inner_kind"}},
									},
								},
							},
							Attributes: codespec.Attributes{
								{
									TFSchemaName:             "inner_kind",
									TFModelName:              "InnerKind",
									APIName:                  "innerType", // preserved
									ComputedOptionalRequired: codespec.Computed,
									String:                   &codespec.StringAttribute{},
									ReqBodyUsage:             codespec.OmitAlways,
								},
								{
									TFSchemaName:             "attr_a",
									TFModelName:              "AttrA",
									APIName:                  "attrA",
									ComputedOptionalRequired: codespec.Computed,
									String:                   &codespec.StringAttribute{},
									ReqBodyUsage:             codespec.OmitAlways,
								},
							},
						},
					},
					ReqBodyUsage: codespec.OmitAlways,
				},
			},
		},
		"Non-dotted alias does NOT rename nested discriminator property": {
			inputConfig: &config.Resource{
				SchemaOptions: config.SchemaOptions{
					Aliases: map[string]string{
						"typeField": "kind",
					},
				},
			},
			inputResource: &codespec.Resource{
				Schema: &codespec.Schema{
					Discriminator: &codespec.Discriminator{
						PropertyName: codespec.NewDiscriminatorAttrName("typeField"),
						Mapping: map[string]codespec.DiscriminatorType{
							"VariantA": {
								Allowed:  []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("rootAttr"), codespec.NewDiscriminatorAttrName("typeField")},
								Required: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("typeField")},
							},
						},
					},
					Attributes: codespec.Attributes{
						{
							TFSchemaName:             "type_field",
							TFModelName:              "TypeField",
							APIName:                  "typeField",
							ComputedOptionalRequired: codespec.Required,
							String:                   &codespec.StringAttribute{},
							ReqBodyUsage:             codespec.AllRequestBodies,
						},
						{
							TFSchemaName:             "nested_obj",
							TFModelName:              "NestedObj",
							APIName:                  "nestedObj",
							ComputedOptionalRequired: codespec.Computed,
							SingleNested: &codespec.SingleNestedAttribute{
								NestedObject: codespec.NestedAttributeObject{
									Discriminator: &codespec.Discriminator{
										PropertyName: codespec.NewDiscriminatorAttrName("typeField"),
										Mapping: map[string]codespec.DiscriminatorType{
											"InnerA": {
												Allowed:  []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("innerAttr"), codespec.NewDiscriminatorAttrName("typeField")},
												Required: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("typeField")},
											},
										},
									},
									Attributes: codespec.Attributes{
										{
											TFSchemaName:             "type_field",
											TFModelName:              "TypeField",
											APIName:                  "typeField",
											ComputedOptionalRequired: codespec.Computed,
											String:                   &codespec.StringAttribute{},
											ReqBodyUsage:             codespec.OmitAlways,
										},
										{
											TFSchemaName:             "inner_attr",
											TFModelName:              "InnerAttr",
											APIName:                  "innerAttr",
											ComputedOptionalRequired: codespec.Computed,
											String:                   &codespec.StringAttribute{},
											ReqBodyUsage:             codespec.OmitAlways,
										},
									},
								},
							},
							ReqBodyUsage: codespec.OmitAlways,
						},
					},
				},
				Operations: codespec.APIOperations{
					Create: &codespec.APIOperation{},
					Read:   &codespec.APIOperation{},
				},
			},
			expectedDiscrim: &codespec.Discriminator{
				PropertyName: codespec.DiscriminatorAttrName{APIName: "typeField", TFSchemaName: "kind"},
				Mapping: map[string]codespec.DiscriminatorType{
					"VariantA": {
						Allowed:  []codespec.DiscriminatorAttrName{{APIName: "typeField", TFSchemaName: "kind"}, {APIName: "rootAttr", TFSchemaName: "root_attr"}},
						Required: []codespec.DiscriminatorAttrName{{APIName: "typeField", TFSchemaName: "kind"}},
					},
				},
			},
			expectedAttributes: codespec.Attributes{
				{
					TFSchemaName:             "kind",
					TFModelName:              "Kind",
					APIName:                  "typeField",
					ComputedOptionalRequired: codespec.Required,
					String:                   &codespec.StringAttribute{},
					ReqBodyUsage:             codespec.AllRequestBodies,
				},
				{
					TFSchemaName:             "nested_obj",
					TFModelName:              "NestedObj",
					APIName:                  "nestedObj",
					ComputedOptionalRequired: codespec.Computed,
					SingleNested: &codespec.SingleNestedAttribute{
						NestedObject: codespec.NestedAttributeObject{
							Discriminator: &codespec.Discriminator{
								// NOT renamed - non-dotted alias only applies at root level
								PropertyName:   codespec.NewDiscriminatorAttrName("typeField"),
								SkipValidation: true,
								Mapping: map[string]codespec.DiscriminatorType{
									"InnerA": {
										Allowed:  []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("innerAttr"), codespec.NewDiscriminatorAttrName("typeField")},
										Required: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("typeField")},
									},
								},
							},
							Attributes: codespec.Attributes{
								{
									// NOT renamed - non-dotted alias only applies at root level
									TFSchemaName:             "type_field",
									TFModelName:              "TypeField",
									APIName:                  "typeField",
									ComputedOptionalRequired: codespec.Computed,
									String:                   &codespec.StringAttribute{},
									ReqBodyUsage:             codespec.OmitAlways,
								},
								{
									TFSchemaName:             "inner_attr",
									TFModelName:              "InnerAttr",
									APIName:                  "innerAttr",
									ComputedOptionalRequired: codespec.Computed,
									String:                   &codespec.StringAttribute{},
									ReqBodyUsage:             codespec.OmitAlways,
								},
							},
						},
					},
					ReqBodyUsage: codespec.OmitAlways,
				},
			},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			err := codespec.ApplyTransformationsToResource(tc.inputConfig, tc.inputResource)
			require.NoError(t, err)
			assert.Equal(t, tc.expectedAttributes, tc.inputResource.Schema.Attributes)
			if tc.expectedDiscrim != nil {
				assert.Equal(t, tc.expectedDiscrim, tc.inputResource.Schema.Discriminator)
			}
		})
	}
}

func TestApplyTransformationsToResource_IgnoreValidatorsTransformation(t *testing.T) {
	tests := map[string]struct {
		inputResource   *codespec.Resource
		inputConfig     *config.Resource
		expectedDiscrim *codespec.Discriminator
		expectedNested  *codespec.Discriminator
		nestedAttrName  string
	}{
		"Root discriminator SkipValidation set when override has discriminator": {
			inputConfig: &config.Resource{
				SchemaOptions: config.SchemaOptions{
					Overrides: map[string]config.Override{
						"type": {
							IgnoreValidators: []string{"discriminator"},
						},
					},
				},
			},
			inputResource: &codespec.Resource{
				Schema: &codespec.Schema{
					Discriminator: &codespec.Discriminator{
						PropertyName: codespec.DiscriminatorAttrName{APIName: "type", TFSchemaName: "type"},
						Mapping: map[string]codespec.DiscriminatorType{
							"A": {Allowed: []codespec.DiscriminatorAttrName{{APIName: "attrA", TFSchemaName: "attr_a"}}},
						},
					},
					Attributes: codespec.Attributes{
						{
							TFSchemaName:             "type",
							TFModelName:              "Type",
							APIName:                  "type",
							ComputedOptionalRequired: codespec.Required,
							String:                   &codespec.StringAttribute{},
							ReqBodyUsage:             codespec.AllRequestBodies,
						},
					},
				},
				Operations: codespec.APIOperations{
					Create: &codespec.APIOperation{},
					Read:   &codespec.APIOperation{},
				},
			},
			expectedDiscrim: &codespec.Discriminator{
				PropertyName:   codespec.DiscriminatorAttrName{APIName: "type", TFSchemaName: "type"},
				SkipValidation: true,
				Mapping: map[string]codespec.DiscriminatorType{
					"A": {Allowed: []codespec.DiscriminatorAttrName{{APIName: "attrA", TFSchemaName: "attr_a"}}},
				},
			},
		},
		"Nested discriminator SkipValidation set via dot-notation override path": {
			inputConfig: &config.Resource{
				SchemaOptions: config.SchemaOptions{
					Overrides: map[string]config.Override{
						"nested_obj.type": {
							IgnoreValidators: []string{"discriminator"},
						},
					},
				},
			},
			inputResource: &codespec.Resource{
				Schema: &codespec.Schema{
					Attributes: codespec.Attributes{
						{
							TFSchemaName:             "nested_obj",
							TFModelName:              "NestedObj",
							APIName:                  "nestedObj",
							ComputedOptionalRequired: codespec.Computed,
							SingleNested: &codespec.SingleNestedAttribute{
								NestedObject: codespec.NestedAttributeObject{
									Discriminator: &codespec.Discriminator{
										PropertyName: codespec.DiscriminatorAttrName{APIName: "type", TFSchemaName: "type"},
										Mapping: map[string]codespec.DiscriminatorType{
											"X": {Allowed: []codespec.DiscriminatorAttrName{{APIName: "xAttr", TFSchemaName: "x_attr"}}},
										},
									},
									Attributes: codespec.Attributes{
										{
											TFSchemaName:             "type",
											TFModelName:              "Type",
											APIName:                  "type",
											ComputedOptionalRequired: codespec.Computed,
											String:                   &codespec.StringAttribute{},
											ReqBodyUsage:             codespec.OmitAlways,
										},
									},
								},
							},
							ReqBodyUsage: codespec.OmitAlways,
						},
					},
				},
				Operations: codespec.APIOperations{
					Create: &codespec.APIOperation{},
					Read:   &codespec.APIOperation{},
				},
			},
			nestedAttrName: "nested_obj",
			expectedNested: &codespec.Discriminator{
				PropertyName:   codespec.DiscriminatorAttrName{APIName: "type", TFSchemaName: "type"},
				SkipValidation: true,
				Mapping: map[string]codespec.DiscriminatorType{
					"X": {Allowed: []codespec.DiscriminatorAttrName{{APIName: "xAttr", TFSchemaName: "x_attr"}}},
				},
			},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			err := codespec.ApplyTransformationsToResource(tc.inputConfig, tc.inputResource)
			require.NoError(t, err)
			if tc.expectedDiscrim != nil {
				assert.Equal(t, tc.expectedDiscrim, tc.inputResource.Schema.Discriminator)
			}
			if tc.nestedAttrName != "" {
				for _, attr := range tc.inputResource.Schema.Attributes {
					if attr.TFSchemaName == tc.nestedAttrName && attr.SingleNested != nil {
						assert.Equal(t, tc.expectedNested, attr.SingleNested.NestedObject.Discriminator)
					}
				}
			}
		})
	}
}

func TestApplyTransformationsToResource_ComputedDiscriminatorAutoSkip(t *testing.T) {
	inputResource := &codespec.Resource{
		Schema: &codespec.Schema{
			Discriminator: &codespec.Discriminator{
				PropertyName: codespec.DiscriminatorAttrName{APIName: "type", TFSchemaName: "type"},
				Mapping: map[string]codespec.DiscriminatorType{
					"A": {Allowed: []codespec.DiscriminatorAttrName{{APIName: "attrA", TFSchemaName: "attr_a"}}},
					"B": {Allowed: []codespec.DiscriminatorAttrName{{APIName: "attrB", TFSchemaName: "attr_b"}}},
				},
			},
			Attributes: codespec.Attributes{
				{
					TFSchemaName:             "type",
					TFModelName:              "Type",
					APIName:                  "type",
					ComputedOptionalRequired: codespec.Computed,
					String:                   &codespec.StringAttribute{},
					ReqBodyUsage:             codespec.OmitAlways,
				},
				{
					TFSchemaName:             "nested_obj",
					TFModelName:              "NestedObj",
					APIName:                  "nestedObj",
					ComputedOptionalRequired: codespec.Computed,
					SingleNested: &codespec.SingleNestedAttribute{
						NestedObject: codespec.NestedAttributeObject{
							Discriminator: &codespec.Discriminator{
								PropertyName: codespec.DiscriminatorAttrName{APIName: "kind", TFSchemaName: "kind"},
								Mapping: map[string]codespec.DiscriminatorType{
									"X": {Allowed: []codespec.DiscriminatorAttrName{{APIName: "xAttr", TFSchemaName: "x_attr"}}},
									"Y": {Allowed: []codespec.DiscriminatorAttrName{{APIName: "yAttr", TFSchemaName: "y_attr"}}},
								},
							},
							Attributes: codespec.Attributes{
								{
									TFSchemaName:             "kind",
									TFModelName:              "Kind",
									APIName:                  "kind",
									ComputedOptionalRequired: codespec.Computed,
									String:                   &codespec.StringAttribute{},
									ReqBodyUsage:             codespec.OmitAlways,
								},
							},
						},
					},
					ReqBodyUsage: codespec.OmitAlways,
				},
			},
		},
		Operations: codespec.APIOperations{
			Create: &codespec.APIOperation{},
			Read:   &codespec.APIOperation{},
		},
	}

	err := codespec.ApplyTransformationsToResource(&config.Resource{}, inputResource)
	require.NoError(t, err)

	assert.True(t, inputResource.Schema.Discriminator.SkipValidation, "root computed discriminator should auto-skip")

	nestedDisc := inputResource.Schema.Attributes[1].SingleNested.NestedObject.Discriminator
	assert.True(t, nestedDisc.SkipValidation, "nested computed discriminator should auto-skip")
}

func TestApplyTransformationsToDataSources_AliasTransformation(t *testing.T) {
	tests := map[string]struct {
		inputDataSources   *codespec.DataSources
		inputConfig        *config.DataSources
		expectedReadPath   string
		expectedListPath   string
		expectedAttributes codespec.Attributes
	}{
		"Alias applied to attribute and path param": {
			inputDataSources: &codespec.DataSources{
				Singular: &codespec.Schema{
					Attributes: codespec.Attributes{
						{
							TFSchemaName:             "group_id",
							TFModelName:              "GroupId",
							APIName:                  "groupId",
							ComputedOptionalRequired: codespec.Required,
							String:                   &codespec.StringAttribute{},
							ReqBodyUsage:             codespec.OmitAlways,
						},
						{
							TFSchemaName:             "name",
							TFModelName:              "Name",
							APIName:                  "name",
							ComputedOptionalRequired: codespec.Computed,
							String:                   &codespec.StringAttribute{},
							ReqBodyUsage:             codespec.OmitAlways,
						},
					},
				},
				Operations: codespec.APIOperations{
					Read: &codespec.APIOperation{
						Path:       "/api/atlas/v2/groups/{groupId}/resource",
						HTTPMethod: "GET",
					},
				},
			},
			inputConfig: &config.DataSources{
				SchemaOptions: config.SchemaOptions{
					Aliases: map[string]string{
						"groupId": "projectId",
					},
				},
			},
			// Note: attributes are NOT sorted by transformation - they keep original order with alias applied
			expectedAttributes: codespec.Attributes{
				{
					TFSchemaName:             "project_id",
					TFModelName:              "ProjectId",
					APIName:                  "groupId", // APIName preserved
					ComputedOptionalRequired: codespec.Required,
					String:                   &codespec.StringAttribute{},
					ReqBodyUsage:             codespec.OmitAlways,
				},
				{
					TFSchemaName:             "name",
					TFModelName:              "Name",
					APIName:                  "name",
					ComputedOptionalRequired: codespec.Computed,
					String:                   &codespec.StringAttribute{},
					ReqBodyUsage:             codespec.OmitAlways,
				},
			},
			expectedReadPath: "/api/atlas/v2/groups/{projectId}/resource",
		},
		"Alias applied to List operation path": {
			inputDataSources: &codespec.DataSources{
				Singular: &codespec.Schema{
					Attributes: codespec.Attributes{
						{
							TFSchemaName:             "group_id",
							TFModelName:              "GroupId",
							APIName:                  "groupId",
							ComputedOptionalRequired: codespec.Required,
							String:                   &codespec.StringAttribute{},
							ReqBodyUsage:             codespec.OmitAlways,
						},
					},
				},
				Operations: codespec.APIOperations{
					List: &codespec.APIOperation{
						Path:       "/api/atlas/v2/groups/{groupId}/resources",
						HTTPMethod: "GET",
					},
				},
			},
			inputConfig: &config.DataSources{
				SchemaOptions: config.SchemaOptions{
					Aliases: map[string]string{
						"groupId": "projectId",
					},
				},
			},
			expectedAttributes: codespec.Attributes{
				{
					TFSchemaName:             "project_id",
					TFModelName:              "ProjectId",
					APIName:                  "groupId",
					ComputedOptionalRequired: codespec.Required,
					String:                   &codespec.StringAttribute{},
					ReqBodyUsage:             codespec.OmitAlways,
				},
			},
			expectedListPath: "/api/atlas/v2/groups/{projectId}/resources",
		},
		"No aliases - attributes unchanged": {
			inputDataSources: &codespec.DataSources{
				Singular: &codespec.Schema{
					Attributes: codespec.Attributes{
						{
							TFSchemaName:             "group_id",
							TFModelName:              "GroupId",
							APIName:                  "groupId",
							ComputedOptionalRequired: codespec.Required,
							String:                   &codespec.StringAttribute{},
							ReqBodyUsage:             codespec.OmitAlways,
						},
					},
				},
				Operations: codespec.APIOperations{
					Read: &codespec.APIOperation{
						Path:       "/api/atlas/v2/groups/{groupId}/resource",
						HTTPMethod: "GET",
					},
				},
			},
			inputConfig: &config.DataSources{
				SchemaOptions: config.SchemaOptions{},
			},
			expectedAttributes: codespec.Attributes{
				{
					TFSchemaName:             "group_id",
					TFModelName:              "GroupId",
					APIName:                  "groupId",
					ComputedOptionalRequired: codespec.Required,
					String:                   &codespec.StringAttribute{},
					ReqBodyUsage:             codespec.OmitAlways,
				},
			},
			expectedReadPath: "/api/atlas/v2/groups/{groupId}/resource",
		},
		"Alias applied to plural data source attributes and List path": {
			inputDataSources: &codespec.DataSources{
				Plural: &codespec.Schema{
					Attributes: codespec.Attributes{
						{
							TFSchemaName:             "group_id",
							TFModelName:              "GroupId",
							APIName:                  "groupId",
							ComputedOptionalRequired: codespec.Required,
							String:                   &codespec.StringAttribute{},
							ReqBodyUsage:             codespec.OmitAlways,
						},
						{
							TFSchemaName:             "results",
							TFModelName:              "Results",
							APIName:                  "results",
							ComputedOptionalRequired: codespec.Computed,
							CustomType:               codespec.NewCustomNestedListType("Results"),
							ListNested: &codespec.ListNestedAttribute{
								NestedObject: codespec.NestedAttributeObject{
									Attributes: codespec.Attributes{
										{
											TFSchemaName:             "name",
											TFModelName:              "Name",
											APIName:                  "name",
											ComputedOptionalRequired: codespec.Computed,
											String:                   &codespec.StringAttribute{},
											ReqBodyUsage:             codespec.OmitAlways,
										},
									},
								},
							},
							ReqBodyUsage: codespec.OmitAlways,
						},
					},
				},
				Operations: codespec.APIOperations{
					List: &codespec.APIOperation{
						Path:       "/api/atlas/v2/groups/{groupId}/resources",
						HTTPMethod: "GET",
					},
				},
			},
			inputConfig: &config.DataSources{
				SchemaOptions: config.SchemaOptions{
					Aliases: map[string]string{
						"groupId": "projectId",
					},
				},
			},
			expectedAttributes: codespec.Attributes{
				{
					TFSchemaName:             "project_id",
					TFModelName:              "ProjectId",
					APIName:                  "groupId", // APIName preserved
					ComputedOptionalRequired: codespec.Required,
					String:                   &codespec.StringAttribute{},
					ReqBodyUsage:             codespec.OmitAlways,
				},
				{
					TFSchemaName:             "results",
					TFModelName:              "Results",
					APIName:                  "results",
					ComputedOptionalRequired: codespec.Computed,
					CustomType:               codespec.NewCustomNestedListType("Results"),
					ListNested: &codespec.ListNestedAttribute{
						NestedObject: codespec.NestedAttributeObject{
							Attributes: codespec.Attributes{
								{
									TFSchemaName:             "name",
									TFModelName:              "Name",
									APIName:                  "name",
									ComputedOptionalRequired: codespec.Computed,
									String:                   &codespec.StringAttribute{},
									ReqBodyUsage:             codespec.OmitAlways,
								},
							},
						},
					},
					ReqBodyUsage: codespec.OmitAlways,
				},
			},
			expectedListPath: "/api/atlas/v2/groups/{projectId}/resources",
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			err := codespec.ApplyTransformationsToDataSources(tc.inputConfig, tc.inputDataSources)
			require.NoError(t, err)

			// Check if test is for singular or plural data sources
			if tc.inputDataSources.Singular != nil {
				assert.Equal(t, tc.expectedAttributes, tc.inputDataSources.Singular.Attributes)
			}
			if tc.inputDataSources.Plural != nil {
				assert.Equal(t, tc.expectedAttributes, tc.inputDataSources.Plural.Attributes)
			}

			if tc.expectedReadPath != "" {
				assert.Equal(t, tc.expectedReadPath, tc.inputDataSources.Operations.Read.Path)
			}
			if tc.expectedListPath != "" {
				assert.Equal(t, tc.expectedListPath, tc.inputDataSources.Operations.List.Path)
			}
		})
	}
}

func TestApplyTransformationsToDataSources_OverrideTransformation(t *testing.T) {
	tests := map[string]struct {
		inputDataSources   *codespec.DataSources
		inputConfig        *config.DataSources
		expectedAttributes codespec.Attributes
	}{
		"Override description": {
			inputDataSources: &codespec.DataSources{
				Singular: &codespec.Schema{
					Attributes: codespec.Attributes{
						{
							TFSchemaName:             "name",
							TFModelName:              "Name",
							APIName:                  "name",
							ComputedOptionalRequired: codespec.Computed,
							String:                   &codespec.StringAttribute{},
							Description:              conversion.StringPtr("Original description"),
							ReqBodyUsage:             codespec.OmitAlways,
						},
					},
				},
				Operations: codespec.APIOperations{},
			},
			inputConfig: &config.DataSources{
				SchemaOptions: config.SchemaOptions{
					Overrides: map[string]config.Override{
						"name": {
							Description: "Overridden description",
						},
					},
				},
			},
			expectedAttributes: codespec.Attributes{
				{
					TFSchemaName:             "name",
					TFModelName:              "Name",
					APIName:                  "name",
					ComputedOptionalRequired: codespec.Computed,
					String:                   &codespec.StringAttribute{},
					Description:              conversion.StringPtr("Overridden description"),
					ReqBodyUsage:             codespec.OmitAlways,
				},
			},
		},
		"Override computability": {
			inputDataSources: &codespec.DataSources{
				Singular: &codespec.Schema{
					Attributes: codespec.Attributes{
						{
							TFSchemaName:             "optional_attr",
							TFModelName:              "OptionalAttr",
							APIName:                  "optionalAttr",
							ComputedOptionalRequired: codespec.Computed,
							String:                   &codespec.StringAttribute{},
							ReqBodyUsage:             codespec.OmitAlways,
						},
					},
				},
				Operations: codespec.APIOperations{},
			},
			inputConfig: &config.DataSources{
				SchemaOptions: config.SchemaOptions{
					Overrides: map[string]config.Override{
						"optional_attr": {
							Computability: &config.Computability{Optional: true},
						},
					},
				},
			},
			expectedAttributes: codespec.Attributes{
				{
					TFSchemaName:             "optional_attr",
					TFModelName:              "OptionalAttr",
					APIName:                  "optionalAttr",
					ComputedOptionalRequired: codespec.Optional,
					String:                   &codespec.StringAttribute{},
					ReqBodyUsage:             codespec.OmitAlways,
				},
			},
		},
		"Override description in plural data source": {
			inputDataSources: &codespec.DataSources{
				Plural: &codespec.Schema{
					Attributes: codespec.Attributes{
						{
							TFSchemaName:             "project_id",
							TFModelName:              "ProjectId",
							APIName:                  "projectId",
							ComputedOptionalRequired: codespec.Required,
							String:                   &codespec.StringAttribute{},
							Description:              conversion.StringPtr("Original description"),
							ReqBodyUsage:             codespec.OmitAlways,
						},
					},
				},
				Operations: codespec.APIOperations{},
			},
			inputConfig: &config.DataSources{
				SchemaOptions: config.SchemaOptions{
					Overrides: map[string]config.Override{
						"project_id": {
							Description: "Overridden description for plural",
						},
					},
				},
			},
			expectedAttributes: codespec.Attributes{
				{
					TFSchemaName:             "project_id",
					TFModelName:              "ProjectId",
					APIName:                  "projectId",
					ComputedOptionalRequired: codespec.Required,
					String:                   &codespec.StringAttribute{},
					Description:              conversion.StringPtr("Overridden description for plural"),
					ReqBodyUsage:             codespec.OmitAlways,
				},
			},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			err := codespec.ApplyTransformationsToDataSources(tc.inputConfig, tc.inputDataSources)
			require.NoError(t, err)

			// Check if test is for singular or plural data sources
			if tc.inputDataSources.Singular != nil {
				assert.Equal(t, tc.expectedAttributes, tc.inputDataSources.Singular.Attributes)
			}
			if tc.inputDataSources.Plural != nil {
				assert.Equal(t, tc.expectedAttributes, tc.inputDataSources.Plural.Attributes)
			}
		})
	}
}

// TestApplyTransformationsToDataSources_OverrideScoping covers how overrides resolve when the singular data source,
// the plural root (filters), and the plural `results` share attribute names.
func TestApplyTransformationsToDataSources_OverrideScoping(t *testing.T) {
	const orig = "original"
	newOAuth := func() codespec.Attribute {
		return codespec.Attribute{
			TFSchemaName: "oauth", TFModelName: "Oauth", APIName: "oauth", ComputedOptionalRequired: codespec.Computed,
			SingleNested: &codespec.SingleNestedAttribute{NestedObject: codespec.NestedAttributeObject{Attributes: codespec.Attributes{
				{TFSchemaName: "client_id", TFModelName: "ClientId", APIName: "clientId", ComputedOptionalRequired: codespec.Computed, String: &codespec.StringAttribute{}, Description: conversion.StringPtr(orig)},
			}}},
		}
	}
	newProviderType := func(computability codespec.ComputedOptionalRequired) codespec.Attribute {
		return codespec.Attribute{TFSchemaName: "provider_type", TFModelName: "ProviderType", APIName: "providerType", ComputedOptionalRequired: computability, String: &codespec.StringAttribute{}, Description: conversion.StringPtr(orig)}
	}
	newDataSources := func() *codespec.DataSources {
		return &codespec.DataSources{
			Singular: &codespec.Schema{Attributes: codespec.Attributes{newProviderType(codespec.Computed), newOAuth()}},
			Plural: &codespec.Schema{Attributes: codespec.Attributes{
				newProviderType(codespec.Optional),
				{
					TFSchemaName: "results", TFModelName: "Results", APIName: "results", ComputedOptionalRequired: codespec.Computed,
					ListNested: &codespec.ListNestedAttribute{NestedObject: codespec.NestedAttributeObject{Attributes: codespec.Attributes{newProviderType(codespec.Computed), newOAuth()}}},
				},
			}},
		}
	}
	desc := func(d string) config.Override { return config.Override{Description: d} }

	tests := map[string]struct {
		expectedSingular map[string]string // attribute path -> description
		expectedPlural   map[string]string
		inputConfig      config.DataSources
	}{
		"shared key applies to singular, plural root and plural results": {
			inputConfig: config.DataSources{SchemaOptions: config.SchemaOptions{Overrides: map[string]config.Override{
				"provider_type": desc("shared"),
			}}},
			expectedSingular: map[string]string{"provider_type": "shared"},
			expectedPlural:   map[string]string{"provider_type": "shared", "results.provider_type": "shared"},
		},
		"shared nested key applies to the same nested path under plural results": {
			inputConfig: config.DataSources{SchemaOptions: config.SchemaOptions{Overrides: map[string]config.Override{
				"oauth.client_id": desc("shared"),
			}}},
			expectedSingular: map[string]string{"oauth.client_id": "shared"},
			expectedPlural:   map[string]string{"results.oauth.client_id": "shared"},
		},
		"shared results key takes precedence over shared root key for plural results": {
			inputConfig: config.DataSources{SchemaOptions: config.SchemaOptions{Overrides: map[string]config.Override{
				"provider_type":         desc("root"),
				"results.provider_type": desc("results"),
			}}},
			expectedSingular: map[string]string{"provider_type": "root"},
			expectedPlural:   map[string]string{"provider_type": "root", "results.provider_type": "results"},
		},
		"plural override on root key applies only to the plural root attribute": {
			inputConfig: config.DataSources{
				SchemaOptions:   config.SchemaOptions{Overrides: map[string]config.Override{"provider_type": desc("shared")}},
				PluralOverrides: map[string]config.Override{"provider_type": desc("plural filter")},
			},
			expectedSingular: map[string]string{"provider_type": "shared"},
			expectedPlural:   map[string]string{"provider_type": "plural filter", "results.provider_type": "shared"},
		},
		"plural override without shared key does not reach plural results": {
			inputConfig: config.DataSources{
				PluralOverrides: map[string]config.Override{"provider_type": desc("plural filter")},
			},
			expectedSingular: map[string]string{"provider_type": orig},
			expectedPlural:   map[string]string{"provider_type": "plural filter", "results.provider_type": orig},
		},
		"plural override on results key applies only to plural results": {
			inputConfig: config.DataSources{
				SchemaOptions:   config.SchemaOptions{Overrides: map[string]config.Override{"provider_type": desc("shared")}},
				PluralOverrides: map[string]config.Override{"results.provider_type": desc("plural results")},
			},
			expectedSingular: map[string]string{"provider_type": "shared"},
			expectedPlural:   map[string]string{"provider_type": "shared", "results.provider_type": "plural results"},
		},
		"empty plural overrides opt the plural out so a shared key applies to the singular only": {
			inputConfig: config.DataSources{
				SchemaOptions:   config.SchemaOptions{Overrides: map[string]config.Override{"provider_type": desc("singular only")}},
				PluralOverrides: map[string]config.Override{"provider_type": {}, "results.provider_type": {}},
			},
			expectedSingular: map[string]string{"provider_type": "singular only"},
			expectedPlural:   map[string]string{"provider_type": orig, "results.provider_type": orig},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ds := newDataSources()
			require.NoError(t, codespec.ApplyTransformationsToDataSources(&tc.inputConfig, ds))
			for path, expected := range tc.expectedSingular {
				assert.Equal(t, expected, *findAttrByPath(t, ds.Singular.Attributes, path).Description, "singular %s", path)
			}
			for path, expected := range tc.expectedPlural {
				assert.Equal(t, expected, *findAttrByPath(t, ds.Plural.Attributes, path).Description, "plural %s", path)
			}
		})
	}

	t.Run("scoped override replaces non-description fields only on its data source", func(t *testing.T) {
		ds := newDataSources()
		dsConfig := &config.DataSources{
			SchemaOptions: config.SchemaOptions{Overrides: map[string]config.Override{
				"provider_type": {Computability: &config.Computability{Computed: true, Optional: true}},
			}},
			PluralOverrides: map[string]config.Override{"provider_type": {Sensitive: new(true)}},
		}
		require.NoError(t, codespec.ApplyTransformationsToDataSources(dsConfig, ds))

		singular := findAttrByPath(t, ds.Singular.Attributes, "provider_type")
		assert.Equal(t, codespec.ComputedOptional, singular.ComputedOptionalRequired)
		assert.False(t, singular.Sensitive)

		pluralRoot := findAttrByPath(t, ds.Plural.Attributes, "provider_type")
		assert.Equal(t, codespec.Optional, pluralRoot.ComputedOptionalRequired, "scoped entry replaces the shared one as a whole")
		assert.True(t, pluralRoot.Sensitive)

		pluralResult := findAttrByPath(t, ds.Plural.Attributes, "results.provider_type")
		assert.Equal(t, codespec.ComputedOptional, pluralResult.ComputedOptionalRequired)
		assert.False(t, pluralResult.Sensitive)
	})
}

// attrNames builds DiscriminatorAttrName values from API property names, for test fixtures.
func attrNames(names ...string) []codespec.DiscriminatorAttrName {
	result := make([]codespec.DiscriminatorAttrName, len(names))
	for i, name := range names {
		result[i] = codespec.NewDiscriminatorAttrName(name)
	}
	return result
}

func findAttrByPath(t *testing.T, attrs codespec.Attributes, path string) *codespec.Attribute {
	t.Helper()
	name, rest, nested := strings.Cut(path, ".")
	for i := range attrs {
		if attrs[i].TFSchemaName != name {
			continue
		}
		if !nested {
			return &attrs[i]
		}
		obj := attrs[i].NestedObject()
		require.NotNil(t, obj, "attribute %s has no nested object", name)
		return findAttrByPath(t, obj.Attributes, rest)
	}
	require.Failf(t, "attribute not found", "path %s", path)
	return nil
}

func TestApplyTransformationsToDataSources_IgnoreTransformation(t *testing.T) {
	inputDataSources := &codespec.DataSources{
		Singular: &codespec.Schema{
			Attributes: codespec.Attributes{
				{
					TFSchemaName:             "keep_attr",
					TFModelName:              "KeepAttr",
					APIName:                  "keepAttr",
					ComputedOptionalRequired: codespec.Computed,
					String:                   &codespec.StringAttribute{},
					ReqBodyUsage:             codespec.OmitAlways,
				},
				{
					TFSchemaName:             "ignore_attr",
					TFModelName:              "IgnoreAttr",
					APIName:                  "ignoreAttr",
					ComputedOptionalRequired: codespec.Computed,
					String:                   &codespec.StringAttribute{},
					ReqBodyUsage:             codespec.OmitAlways,
				},
			},
		},
		Operations: codespec.APIOperations{},
	}

	inputConfig := &config.DataSources{
		SchemaOptions: config.SchemaOptions{
			Ignores: []string{"ignore_attr"},
		},
	}

	err := codespec.ApplyTransformationsToDataSources(inputConfig, inputDataSources)
	require.NoError(t, err)

	// Only keep_attr should remain
	expectedAttributes := codespec.Attributes{
		{
			TFSchemaName:             "keep_attr",
			TFModelName:              "KeepAttr",
			APIName:                  "keepAttr",
			ComputedOptionalRequired: codespec.Computed,
			String:                   &codespec.StringAttribute{},
			ReqBodyUsage:             codespec.OmitAlways,
		},
	}

	assert.Equal(t, expectedAttributes, inputDataSources.Singular.Attributes)
}

func TestApplyTransformationsToDataSources_IgnorePluralDataSource(t *testing.T) {
	inputDataSources := &codespec.DataSources{
		Plural: &codespec.Schema{
			Attributes: codespec.Attributes{
				{
					TFSchemaName:             "project_id",
					TFModelName:              "ProjectId",
					APIName:                  "projectId",
					ComputedOptionalRequired: codespec.Required,
					String:                   &codespec.StringAttribute{},
					ReqBodyUsage:             codespec.OmitAlways,
				},
				{
					TFSchemaName:             "results",
					TFModelName:              "Results",
					APIName:                  "results",
					ComputedOptionalRequired: codespec.Computed,
					CustomType:               codespec.NewCustomNestedListType("Results"),
					ListNested: &codespec.ListNestedAttribute{
						NestedObject: codespec.NestedAttributeObject{
							Attributes: codespec.Attributes{
								{
									TFSchemaName:             "keep_attr",
									TFModelName:              "KeepAttr",
									APIName:                  "keepAttr",
									ComputedOptionalRequired: codespec.Computed,
									String:                   &codespec.StringAttribute{},
									ReqBodyUsage:             codespec.OmitAlways,
								},
								{
									TFSchemaName:             "ignore_attr",
									TFModelName:              "IgnoreAttr",
									APIName:                  "ignoreAttr",
									ComputedOptionalRequired: codespec.Computed,
									String:                   &codespec.StringAttribute{},
									ReqBodyUsage:             codespec.OmitAlways,
								},
							},
						},
					},
					ReqBodyUsage: codespec.OmitAlways,
				},
			},
		},
		Operations: codespec.APIOperations{},
	}

	inputConfig := &config.DataSources{
		SchemaOptions: config.SchemaOptions{
			Ignores: []string{"results.ignore_attr"},
		},
	}

	err := codespec.ApplyTransformationsToDataSources(inputConfig, inputDataSources)
	require.NoError(t, err)

	// Verify project_id is still present
	require.Len(t, inputDataSources.Plural.Attributes, 2, "Should have project_id and results")

	// Verify results array with only keep_attr
	var resultsAttr *codespec.Attribute
	for i := range inputDataSources.Plural.Attributes {
		if inputDataSources.Plural.Attributes[i].TFSchemaName == "results" {
			resultsAttr = &inputDataSources.Plural.Attributes[i]
			break
		}
	}
	require.NotNil(t, resultsAttr, "results attribute should exist")
	require.NotNil(t, resultsAttr.ListNested, "results should have ListNested")

	// Only keep_attr should remain in nested attributes
	expectedNestedAttrs := codespec.Attributes{
		{
			TFSchemaName:             "keep_attr",
			TFModelName:              "KeepAttr",
			APIName:                  "keepAttr",
			ComputedOptionalRequired: codespec.Computed,
			String:                   &codespec.StringAttribute{},
			ReqBodyUsage:             codespec.OmitAlways,
		},
	}

	assert.Equal(t, expectedNestedAttrs, resultsAttr.ListNested.NestedObject.Attributes)
}

func TestApplyTransformationsToDataSources_NilInputs(t *testing.T) {
	// Test nil DataSources
	err := codespec.ApplyTransformationsToDataSources(&config.DataSources{}, nil)
	require.NoError(t, err)

	// Test nil Singular and Plural
	err = codespec.ApplyTransformationsToDataSources(&config.DataSources{}, &codespec.DataSources{})
	require.NoError(t, err)
}

func TestApplyTransformationsToDataSources_TypeOverride(t *testing.T) {
	inputDataSources := &codespec.DataSources{
		Singular: &codespec.Schema{
			Attributes: codespec.Attributes{
				// List to Set
				{
					TFSchemaName:             "list_attr",
					TFModelName:              "ListAttr",
					APIName:                  "listAttr",
					ComputedOptionalRequired: codespec.ComputedOptional,
					CustomType:               codespec.NewCustomListType(codespec.String),
					List: &codespec.ListAttribute{
						ElementType: codespec.String,
					},
					ReqBodyUsage: codespec.AllRequestBodies,
				},
				// Set to List
				{
					TFSchemaName:             "set_attr",
					TFModelName:              "SetAttr",
					APIName:                  "setAttr",
					ComputedOptionalRequired: codespec.ComputedOptional,
					CustomType:               codespec.NewCustomSetType(codespec.String),
					Set: &codespec.SetAttribute{
						ElementType: codespec.String,
					},
					ReqBodyUsage: codespec.AllRequestBodies,
				},
				// ListNested to SetNested
				{
					TFSchemaName:             "nested_list_attr",
					TFModelName:              "NestedListAttr",
					APIName:                  "nestedListAttr",
					ComputedOptionalRequired: codespec.ComputedOptional,
					CustomType:               codespec.NewCustomNestedListType("NestedListAttr"),
					ListNested: &codespec.ListNestedAttribute{
						NestedObject: codespec.NestedAttributeObject{
							Attributes: codespec.Attributes{
								{
									TFSchemaName:             "name",
									TFModelName:              "Name",
									APIName:                  "name",
									ComputedOptionalRequired: codespec.Optional,
									String:                   &codespec.StringAttribute{},
									ReqBodyUsage:             codespec.AllRequestBodies,
								},
							},
						},
					},
					ReqBodyUsage: codespec.AllRequestBodies,
				},
				// SetNested to ListNested
				{
					TFSchemaName:             "nested_set_attr",
					TFModelName:              "NestedSetAttr",
					APIName:                  "nestedSetAttr",
					ComputedOptionalRequired: codespec.ComputedOptional,
					CustomType:               codespec.NewCustomNestedSetType("NestedSetAttr"),
					SetNested: &codespec.SetNestedAttribute{
						NestedObject: codespec.NestedAttributeObject{
							Attributes: codespec.Attributes{
								{
									TFSchemaName:             "value",
									TFModelName:              "Value",
									APIName:                  "value",
									ComputedOptionalRequired: codespec.Optional,
									String:                   &codespec.StringAttribute{},
									ReqBodyUsage:             codespec.AllRequestBodies,
								},
							},
						},
					},
					ReqBodyUsage: codespec.AllRequestBodies,
				},
			},
		},
		Operations: codespec.APIOperations{},
	}

	inputConfig := &config.DataSources{
		SchemaOptions: config.SchemaOptions{
			Overrides: map[string]config.Override{
				"list_attr":        {Type: new(config.Set)},
				"set_attr":         {Type: new(config.List)},
				"nested_list_attr": {Type: new(config.Set)},
				"nested_set_attr":  {Type: new(config.List)},
			},
		},
	}

	expectedAttributes := codespec.Attributes{
		// List to Set
		{
			TFSchemaName:             "list_attr",
			TFModelName:              "ListAttr",
			APIName:                  "listAttr",
			ComputedOptionalRequired: codespec.ComputedOptional,
			CustomType:               codespec.NewCustomSetType(codespec.String),
			Set: &codespec.SetAttribute{
				ElementType: codespec.String,
			},
			ReqBodyUsage: codespec.AllRequestBodies,
		},
		// Set to List
		{
			TFSchemaName:             "set_attr",
			TFModelName:              "SetAttr",
			APIName:                  "setAttr",
			ComputedOptionalRequired: codespec.ComputedOptional,
			CustomType:               codespec.NewCustomListType(codespec.String),
			List: &codespec.ListAttribute{
				ElementType: codespec.String,
			},
			ReqBodyUsage: codespec.AllRequestBodies,
		},
		// ListNested to SetNested
		{
			TFSchemaName:             "nested_list_attr",
			TFModelName:              "NestedListAttr",
			APIName:                  "nestedListAttr",
			ComputedOptionalRequired: codespec.ComputedOptional,
			CustomType:               codespec.NewCustomNestedSetType("NestedListAttr"),
			SetNested: &codespec.SetNestedAttribute{
				NestedObject: codespec.NestedAttributeObject{
					Attributes: codespec.Attributes{
						{
							TFSchemaName:             "name",
							TFModelName:              "Name",
							APIName:                  "name",
							ComputedOptionalRequired: codespec.Optional,
							String:                   &codespec.StringAttribute{},
							ReqBodyUsage:             codespec.AllRequestBodies,
						},
					},
				},
			},
			ReqBodyUsage: codespec.AllRequestBodies,
		},
		// SetNested to ListNested
		{
			TFSchemaName:             "nested_set_attr",
			TFModelName:              "NestedSetAttr",
			APIName:                  "nestedSetAttr",
			ComputedOptionalRequired: codespec.ComputedOptional,
			CustomType:               codespec.NewCustomNestedListType("NestedSetAttr"),
			ListNested: &codespec.ListNestedAttribute{
				NestedObject: codespec.NestedAttributeObject{
					Attributes: codespec.Attributes{
						{
							TFSchemaName:             "value",
							TFModelName:              "Value",
							APIName:                  "value",
							ComputedOptionalRequired: codespec.Optional,
							String:                   &codespec.StringAttribute{},
							ReqBodyUsage:             codespec.AllRequestBodies,
						},
					},
				},
			},
			ReqBodyUsage: codespec.AllRequestBodies,
		},
	}

	err := codespec.ApplyTransformationsToDataSources(inputConfig, inputDataSources)
	require.NoError(t, err)
	assert.Equal(t, expectedAttributes, inputDataSources.Singular.Attributes)
}

func TestApplyTransformationsToResource_DiscriminatorTypesPrune(t *testing.T) {
	newDisc := func() *codespec.Discriminator {
		return &codespec.Discriminator{
			PropertyName: codespec.NewDiscriminatorAttrName("type"),
			Mapping: map[string]codespec.DiscriminatorType{
				"Kafka":   {Allowed: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("config")}},
				"Cluster": {Allowed: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("clusterName")}},
				"S3":      {Allowed: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("networking")}},
			},
		}
	}
	// An unrelated nested discriminator whose type universe does not overlap the allow-list.
	newUnrelatedNestedAttr := func() codespec.Attribute {
		return codespec.Attribute{
			TFSchemaName: "authentication",
			SingleNested: &codespec.SingleNestedAttribute{
				NestedObject: codespec.NestedAttributeObject{
					Discriminator: &codespec.Discriminator{
						PropertyName: codespec.NewDiscriminatorAttrName("auth_type"),
						Mapping: map[string]codespec.DiscriminatorType{
							"OAUTH":     {Allowed: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("client_id")}},
							"USER_INFO": {Allowed: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("username")}},
						},
					},
					Attributes: codespec.Attributes{{TFSchemaName: "auth_type"}, {TFSchemaName: "client_id"}, {TFSchemaName: "username"}},
				},
			},
		}
	}
	newResource := func() *codespec.Resource {
		return &codespec.Resource{
			Schema:     &codespec.Schema{Discriminator: newDisc(), Attributes: codespec.Attributes{newUnrelatedNestedAttr()}},
			Operations: codespec.APIOperations{Create: &codespec.APIOperation{}, Read: &codespec.APIOperation{}},
		}
	}

	t.Run("prunes to allow-listed types", func(t *testing.T) {
		resource := newResource()
		cfg := &config.Resource{SchemaOptions: config.SchemaOptions{DiscriminatorTypes: []string{"Kafka", "Cluster"}}}
		require.NoError(t, codespec.ApplyTransformationsToResource(cfg, resource))
		mapping := resource.Schema.Discriminator.Mapping
		assert.Len(t, mapping, 2)
		assert.Contains(t, mapping, "Kafka")
		assert.Contains(t, mapping, "Cluster")
		assert.NotContains(t, mapping, "S3")
	})

	t.Run("empty allow-list keeps every type", func(t *testing.T) {
		resource := newResource()
		cfg := &config.Resource{SchemaOptions: config.SchemaOptions{}}
		require.NoError(t, codespec.ApplyTransformationsToResource(cfg, resource))
		assert.Len(t, resource.Schema.Discriminator.Mapping, 3)
	})

	t.Run("unrelated nested discriminator left untouched", func(t *testing.T) {
		resource := newResource()
		cfg := &config.Resource{SchemaOptions: config.SchemaOptions{DiscriminatorTypes: []string{"Kafka", "Cluster"}}}
		require.NoError(t, codespec.ApplyTransformationsToResource(cfg, resource))
		// Target discriminator pruned...
		assert.Len(t, resource.Schema.Discriminator.Mapping, 2)
		// ...but the unrelated auth discriminator (no Kafka/Cluster) keeps all its variants.
		nested := resource.Schema.Attributes[0].SingleNested.NestedObject.Discriminator.Mapping
		assert.Len(t, nested, 2)
		assert.Contains(t, nested, "OAUTH")
		assert.Contains(t, nested, "USER_INFO")
	})

	t.Run("typo (no discriminator matches) errors", func(t *testing.T) {
		resource := newResource()
		cfg := &config.Resource{SchemaOptions: config.SchemaOptions{DiscriminatorTypes: []string{"Kafka", "Nope"}}}
		err := codespec.ApplyTransformationsToResource(cfg, resource)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "Nope")
	})
}

func TestApplyTransformationsToResource_IgnoresPruneDiscriminator(t *testing.T) {
	names := func(attrNames []codespec.DiscriminatorAttrName) []string {
		result := make([]string, 0, len(attrNames))
		for _, n := range attrNames {
			result = append(result, n.TFSchemaName)
		}
		return result
	}
	newResource := func() *codespec.Resource {
		return &codespec.Resource{
			Schema: &codespec.Schema{
				Discriminator: &codespec.Discriminator{
					PropertyName: codespec.NewDiscriminatorAttrName("type"),
					Mapping: map[string]codespec.DiscriminatorType{
						"S3": {
							Allowed:  []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("bucketName"), codespec.NewDiscriminatorAttrName("eventBackfill")},
							Required: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("bucketName"), codespec.NewDiscriminatorAttrName("eventBackfill")},
						},
						"OTEL": {
							Allowed:  attrNames("headers", "authType"),
							Required: attrNames("headers"),
							// variant-scoped nested discriminator over the same object's attributes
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
				},
				Attributes: codespec.Attributes{
					{TFSchemaName: "type", APIName: "type"},
					{TFSchemaName: "bucket_name", APIName: "bucketName"},
					{TFSchemaName: "event_backfill", APIName: "eventBackfill"},
					{TFSchemaName: "headers", APIName: "headers"},
					{
						TFSchemaName: "authentication",
						APIName:      "authentication",
						SingleNested: &codespec.SingleNestedAttribute{
							NestedObject: codespec.NestedAttributeObject{
								Discriminator: &codespec.Discriminator{
									PropertyName: codespec.NewDiscriminatorAttrName("authType"),
									Mapping: map[string]codespec.DiscriminatorType{
										"OAUTH": {Allowed: []codespec.DiscriminatorAttrName{codespec.NewDiscriminatorAttrName("clientId"), codespec.NewDiscriminatorAttrName("clientSecret")}},
									},
								},
								Attributes: codespec.Attributes{{TFSchemaName: "auth_type", APIName: "authType"}, {TFSchemaName: "client_id", APIName: "clientId"}, {TFSchemaName: "client_secret", APIName: "clientSecret"}},
							},
						},
					},
				},
			},
			Operations: codespec.APIOperations{Create: &codespec.APIOperation{}, Read: &codespec.APIOperation{}},
		}
	}

	tests := map[string]struct {
		aliases                       map[string]string
		ignores                       []string
		expectedRootAllowed           []string
		expectedRootRequired          []string
		expectedNestedAllowed         []string
		expectedNestedVariantRequired []string
	}{
		"root ignore pruned from allowed and required": {
			ignores:                       []string{"event_backfill"},
			expectedRootAllowed:           []string{"bucket_name"},
			expectedRootRequired:          []string{"bucket_name"},
			expectedNestedAllowed:         []string{"client_id", "client_secret"},
			expectedNestedVariantRequired: []string{"headers"},
		},
		"nested ignore pruned from nested discriminator": {
			ignores:                       []string{"authentication.client_secret"},
			expectedRootAllowed:           []string{"bucket_name", "event_backfill"},
			expectedRootRequired:          []string{"bucket_name", "event_backfill"},
			expectedNestedAllowed:         []string{"client_id"},
			expectedNestedVariantRequired: []string{"headers"},
		},
		"nested name at root path is not pruned": {
			ignores:                       []string{"client_secret"},
			expectedRootAllowed:           []string{"bucket_name", "event_backfill"},
			expectedRootRequired:          []string{"bucket_name", "event_backfill"},
			expectedNestedAllowed:         []string{"client_id", "client_secret"},
			expectedNestedVariantRequired: []string{"headers"},
		},
		"aliased attribute that is removed loses its variant entries": {
			aliases:                       map[string]string{"bucketName": "destination"},
			ignores:                       []string{"bucket_name"},
			expectedRootAllowed:           []string{"event_backfill"},
			expectedRootRequired:          []string{"event_backfill"},
			expectedNestedAllowed:         []string{"client_id", "client_secret"},
			expectedNestedVariantRequired: []string{"headers"},
		},
		"aliased attribute that survives keeps its variant entries": {
			aliases:                       map[string]string{"bucketName": "destination"},
			ignores:                       []string{"destination"},
			expectedRootAllowed:           []string{"destination", "event_backfill"},
			expectedRootRequired:          []string{"destination", "event_backfill"},
			expectedNestedAllowed:         []string{"client_id", "client_secret"},
			expectedNestedVariantRequired: []string{"headers"},
		},
		"variant-scoped nested discriminator is pruned with its parent variant": {
			ignores:                       []string{"headers"},
			expectedRootAllowed:           []string{"bucket_name", "event_backfill"},
			expectedRootRequired:          []string{"bucket_name", "event_backfill"},
			expectedNestedAllowed:         []string{"client_id", "client_secret"},
			expectedNestedVariantRequired: []string{},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			resource := newResource()
			cfg := &config.Resource{SchemaOptions: config.SchemaOptions{Aliases: tc.aliases, Ignores: tc.ignores}}
			require.NoError(t, codespec.ApplyTransformationsToResource(cfg, resource))
			s3 := resource.Schema.Discriminator.Mapping["S3"]
			assert.Equal(t, tc.expectedRootAllowed, names(s3.Allowed))
			assert.Equal(t, tc.expectedRootRequired, names(s3.Required))
			var nested *codespec.SingleNestedAttribute
			for i := range resource.Schema.Attributes {
				if resource.Schema.Attributes[i].TFSchemaName == "authentication" {
					nested = resource.Schema.Attributes[i].SingleNested
				}
			}
			require.NotNil(t, nested)
			assert.Equal(t, tc.expectedNestedAllowed, names(nested.NestedObject.Discriminator.Mapping["OAUTH"].Allowed))
			// the variant-scoped nested discriminator under the OTEL variant must lose ignored attributes too
			nestedVariant := resource.Schema.Discriminator.Mapping["OTEL"].Discriminator.Mapping["HEADER"]
			assert.Equal(t, tc.expectedNestedVariantRequired, names(nestedVariant.Allowed))
			assert.Equal(t, tc.expectedNestedVariantRequired, names(nestedVariant.Required))
		})
	}
}

// nestedDiscriminatorResource builds a resource where type=OTEL has a nested discriminator on auth_type.
func nestedDiscriminatorResource(authTypeComputability codespec.ComputedOptionalRequired) *codespec.Resource {
	n := codespec.NewDiscriminatorAttrName
	strAttr := func(api string, cor codespec.ComputedOptionalRequired) codespec.Attribute {
		return codespec.Attribute{
			TFSchemaName: stringcase.ToSnakeCase(api), TFModelName: stringcase.Capitalize(api), APIName: api,
			ComputedOptionalRequired: cor, String: &codespec.StringAttribute{},
		}
	}
	return &codespec.Resource{
		Schema: &codespec.Schema{
			Discriminator: &codespec.Discriminator{
				PropertyName: n("type"),
				Mapping: map[string]codespec.DiscriminatorType{
					"S3": {Allowed: []codespec.DiscriminatorAttrName{n("bucket")}},
					"OTEL": {
						Allowed: []codespec.DiscriminatorAttrName{n("authType"), n("headers"), n("tokenUrl")},
						Discriminator: &codespec.Discriminator{
							PropertyName: n("authType"),
							Mapping: map[string]codespec.DiscriminatorType{
								"HEADER": {Allowed: []codespec.DiscriminatorAttrName{n("headers")}, Required: []codespec.DiscriminatorAttrName{n("headers")}},
								"OAUTH2": {Allowed: []codespec.DiscriminatorAttrName{n("tokenUrl")}},
							},
						},
					},
				},
			},
			Attributes: codespec.Attributes{
				strAttr("type", codespec.Required),
				strAttr("bucket", codespec.Optional),
				strAttr("authType", authTypeComputability),
				strAttr("headers", codespec.Optional),
				strAttr("tokenUrl", codespec.Optional),
			},
		},
		Operations: codespec.APIOperations{Create: &codespec.APIOperation{}, Read: &codespec.APIOperation{}},
	}
}

func TestApplyTransformationsToResource_NestedDiscriminator(t *testing.T) {
	nested := func(r *codespec.Resource) *codespec.Discriminator {
		return r.Schema.Discriminator.Mapping["OTEL"].Discriminator
	}
	tfNames := func(in []codespec.DiscriminatorAttrName) []string {
		out := make([]string, len(in))
		for i, a := range in {
			out[i] = a.TFSchemaName
		}
		return out
	}

	t.Run("aliases apply to nested property and nested variant attributes", func(t *testing.T) {
		res := nestedDiscriminatorResource(codespec.Optional)
		cfg := &config.Resource{SchemaOptions: config.SchemaOptions{Aliases: map[string]string{"authType": "auth_method", "tokenUrl": "token_endpoint"}}}
		require.NoError(t, codespec.ApplyTransformationsToResource(cfg, res))

		assert.Equal(t, "auth_method", nested(res).PropertyName.TFSchemaName)
		assert.Equal(t, []string{"token_endpoint"}, tfNames(nested(res).Mapping["OAUTH2"].Allowed))
		assert.Equal(t, []string{"auth_method", "headers", "token_endpoint"}, tfNames(res.Schema.Discriminator.Mapping["OTEL"].Allowed))
		assert.False(t, nested(res).SkipValidation)
	})

	t.Run("computed nested property skips nested validation only", func(t *testing.T) {
		res := nestedDiscriminatorResource(codespec.Computed)
		require.NoError(t, codespec.ApplyTransformationsToResource(&config.Resource{}, res))

		assert.True(t, nested(res).SkipValidation)
		assert.False(t, res.Schema.Discriminator.SkipValidation)
	})

	t.Run("ignore_validators discriminator on nested property skips nested validation only", func(t *testing.T) {
		res := nestedDiscriminatorResource(codespec.Optional)
		cfg := &config.Resource{SchemaOptions: config.SchemaOptions{Overrides: map[string]config.Override{
			"auth_type": {IgnoreValidators: []string{"discriminator"}},
		}}}
		require.NoError(t, codespec.ApplyTransformationsToResource(cfg, res))

		assert.True(t, nested(res).SkipValidation)
		assert.False(t, res.Schema.Discriminator.SkipValidation)
	})

	t.Run("data source skips every level", func(t *testing.T) {
		res := nestedDiscriminatorResource(codespec.Optional)
		ds := &codespec.DataSources{Singular: res.Schema}
		require.NoError(t, codespec.ApplyTransformationsToDataSources(&config.DataSources{}, ds))

		assert.True(t, ds.Singular.Discriminator.SkipValidation)
		assert.True(t, ds.Singular.Discriminator.Mapping["OTEL"].Discriminator.SkipValidation)
	})
}

func TestApplyTransformationsToResource_DiscriminatorDefault(t *testing.T) {
	nested := func(r *codespec.Resource) *codespec.Discriminator {
		return r.Schema.Discriminator.Mapping["OTEL"].Discriminator
	}

	t.Run("config fallback applies when the spec declares no default", func(t *testing.T) {
		res := nestedDiscriminatorResource(codespec.Optional)
		cfg := &config.Resource{SchemaOptions: config.SchemaOptions{Overrides: map[string]config.Override{
			"auth_type": {DiscriminatorDefault: "HEADER"},
		}}}
		require.NoError(t, codespec.ApplyTransformationsToResource(cfg, res))

		assert.Equal(t, "HEADER", nested(res).DefaultMapping)
		assert.Empty(t, res.Schema.Discriminator.DefaultMapping, "root discriminator is untouched")
	})

	t.Run("config fallback matching the spec default is a no-op", func(t *testing.T) {
		res := nestedDiscriminatorResource(codespec.Optional)
		res.Schema.Discriminator.Mapping["OTEL"].Discriminator.DefaultMapping = "HEADER"
		cfg := &config.Resource{SchemaOptions: config.SchemaOptions{Overrides: map[string]config.Override{
			"auth_type": {DiscriminatorDefault: "HEADER"},
		}}}
		require.NoError(t, codespec.ApplyTransformationsToResource(cfg, res))

		assert.Equal(t, "HEADER", nested(res).DefaultMapping)
	})

	t.Run("config default overrides a differing spec default with a warning naming the resource and selector", func(t *testing.T) {
		res := nestedDiscriminatorResource(codespec.Optional)
		res.Name = "nested_default_test"
		res.Schema.Discriminator.Mapping["OTEL"].Discriminator.DefaultMapping = "HEADER"
		cfg := &config.Resource{SchemaOptions: config.SchemaOptions{Overrides: map[string]config.Override{
			"auth_type": {DiscriminatorDefault: "OAUTH2"},
		}}}

		var buf bytes.Buffer
		log.SetOutput(&buf)
		log.SetFlags(0)
		t.Cleanup(func() { log.SetOutput(os.Stderr); log.SetFlags(log.LstdFlags) })

		require.NoError(t, codespec.ApplyTransformationsToResource(cfg, res))

		assert.Equal(t, "OAUTH2", nested(res).DefaultMapping, "the config value wins over the spec default")
		assert.Contains(t, buf.String(), `discriminator_default "OAUTH2" on "nested_default_test: auth_type" overrides the defaultMapping "HEADER" declared in the spec`)
	})

	t.Run("config fallback naming a missing mapping key fails generation", func(t *testing.T) {
		res := nestedDiscriminatorResource(codespec.Optional)
		res.Name = "nested_default_test"
		cfg := &config.Resource{SchemaOptions: config.SchemaOptions{Overrides: map[string]config.Override{
			"auth_type": {DiscriminatorDefault: "MISSING"},
		}}}
		err := codespec.ApplyTransformationsToResource(cfg, res)

		require.Error(t, err)
		assert.Contains(t, err.Error(), `discriminator_default "MISSING" on "nested_default_test: auth_type" is not a mapping key (known: HEADER, OAUTH2)`)
	})

	t.Run("pruning the default variant on a resource fails generation", func(t *testing.T) {
		res := nestedDiscriminatorResource(codespec.Optional)
		res.Name = "nested_default_test"
		res.Schema.Discriminator.DefaultMapping = "OTEL"
		cfg := &config.Resource{SchemaOptions: config.SchemaOptions{DiscriminatorTypes: []string{"S3"}}}
		err := codespec.ApplyTransformationsToResource(cfg, res)

		require.Error(t, err)
		assert.Contains(t, err.Error(), `resource "nested_default_test", schema path "": discriminator_types [S3] removed the default variant "OTEL" of discriminator "type"; include that variant in discriminator_types`)
	})

	t.Run("pruning the default variant on a data source drops it silently", func(t *testing.T) {
		res := nestedDiscriminatorResource(codespec.Optional)
		ds := &codespec.DataSources{Singular: res.Schema}
		ds.Singular.Discriminator.DefaultMapping = "OTEL"
		cfg := &config.DataSources{SchemaOptions: config.SchemaOptions{DiscriminatorTypes: []string{"S3"}}}
		require.NoError(t, codespec.ApplyTransformationsToDataSources(cfg, ds))

		assert.Empty(t, ds.Singular.Discriminator.DefaultMapping, "data sources do not validate or use defaults, so the stale default is dropped silently")
		assert.NotContains(t, ds.Singular.Discriminator.Mapping, "OTEL")
	})

	t.Run("data sources fail generation on discriminator_default", func(t *testing.T) {
		res := nestedDiscriminatorResource(codespec.Optional)
		ds := &codespec.DataSources{Singular: res.Schema}
		cfg := &config.DataSources{SchemaOptions: config.SchemaOptions{Overrides: map[string]config.Override{
			"auth_type": {DiscriminatorDefault: "HEADER"},
		}}}
		err := codespec.ApplyTransformationsToDataSources(cfg, ds)

		require.Error(t, err)
		assert.Contains(t, err.Error(), `discriminator_default set on "auth_type" in the singular data source overrides`)
		assert.Contains(t, err.Error(), "applies to resources only")
	})

	t.Run("override on a path that is no discriminator selector fails generation", func(t *testing.T) {
		res := nestedDiscriminatorResource(codespec.Optional)
		res.Name = "nested_default_test"
		cfg := &config.Resource{SchemaOptions: config.SchemaOptions{Overrides: map[string]config.Override{
			"typo_type": {DiscriminatorDefault: "HEADER"},
		}}}
		err := codespec.ApplyTransformationsToResource(cfg, res)

		require.Error(t, err)
		assert.Contains(t, err.Error(), `nested_default_test: discriminator_default set on "typo_type", which is not a discriminator selector`)
	})

	t.Run("override on a valid selector does not fail generation", func(t *testing.T) {
		res := nestedDiscriminatorResource(codespec.Optional)
		cfg := &config.Resource{SchemaOptions: config.SchemaOptions{Overrides: map[string]config.Override{
			"auth_type": {DiscriminatorDefault: "HEADER"},
		}}}
		require.NoError(t, codespec.ApplyTransformationsToResource(cfg, res))
	})

	t.Run("override on a nested-object selector matches by its full path", func(t *testing.T) {
		strAttr := func(api string) codespec.Attribute {
			return codespec.Attribute{
				TFSchemaName: stringcase.ToSnakeCase(api), TFModelName: stringcase.Capitalize(api), APIName: api,
				ComputedOptionalRequired: codespec.Optional, String: &codespec.StringAttribute{},
			}
		}
		res := &codespec.Resource{
			Schema: &codespec.Schema{
				Attributes: codespec.Attributes{
					{
						TFSchemaName: "config", TFModelName: "Config", APIName: "config",
						ComputedOptionalRequired: codespec.Optional,
						SingleNested: &codespec.SingleNestedAttribute{
							NestedObject: codespec.NestedAttributeObject{
								Discriminator: &codespec.Discriminator{
									PropertyName: codespec.NewDiscriminatorAttrName("authType"),
									Mapping: map[string]codespec.DiscriminatorType{
										"HEADER": {Allowed: attrNames("headers")},
										"OAUTH2": {Allowed: attrNames("tokenUrl")},
									},
								},
								Attributes: codespec.Attributes{strAttr("authType"), strAttr("headers")},
							},
						},
					},
				},
			},
			Operations: codespec.APIOperations{Create: &codespec.APIOperation{}, Read: &codespec.APIOperation{}},
		}
		cfg := &config.Resource{SchemaOptions: config.SchemaOptions{Overrides: map[string]config.Override{
			"config.auth_type": {DiscriminatorDefault: "HEADER"},
		}}}
		require.NoError(t, codespec.ApplyTransformationsToResource(cfg, res))

		assert.Equal(t, "HEADER", res.Schema.Attributes[0].SingleNested.NestedObject.Discriminator.DefaultMapping)
	})
}
