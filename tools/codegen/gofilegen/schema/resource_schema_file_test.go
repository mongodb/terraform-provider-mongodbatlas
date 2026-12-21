package schema_test

import (
	"testing"

	"github.com/mongodb/terraform-provider-mongodbatlas/tools/codegen/codespec"
	"github.com/mongodb/terraform-provider-mongodbatlas/tools/codegen/gofilegen/schema"
	"github.com/sebdah/goldie/v2"
)

var stringAttr = codespec.Attribute{
	TFSchemaName:             "string_attr",
	TFModelName:              "StringAttr",
	String:                   &codespec.StringAttribute{},
	Description:              new("string attribute"),
	ComputedOptionalRequired: codespec.Optional,
}

var intAttr = codespec.Attribute{
	TFSchemaName:             "int_attr",
	TFModelName:              "IntAttr",
	Int64:                    &codespec.Int64Attribute{},
	Description:              new("int attribute"),
	ComputedOptionalRequired: codespec.Required,
}

func doubleCustomNestedListAttr(ancestorName string) codespec.Attribute {
	return codespec.Attribute{
		TFSchemaName:             "double_nested_list_attr",
		TFModelName:              "DoubleNestedListAttr",
		Description:              new("double nested list attribute"),
		ComputedOptionalRequired: codespec.Optional,
		CustomType:               codespec.NewCustomNestedListType(ancestorName + "DoubleNestedListAttr"),
		ListNested: &codespec.ListNestedAttribute{
			NestedObject: codespec.NestedAttributeObject{
				Attributes: []codespec.Attribute{
					stringAttr,
				},
			},
		},
	}
}

type schemaGenerationTestCase struct {
	goldenFileName string
	inputModel     codespec.Resource
}

//nolint:funlen // Long test data
func TestSchemaGenerationFromCodeSpec(t *testing.T) {
	schemaGenFromCodeSpecTestCases := map[string]schemaGenerationTestCase{
		"Primitive attributes": {
			inputModel: codespec.Resource{
				Name:        "test_name",
				PackageName: "testname",
				Schema: &codespec.Schema{
					Attributes: []codespec.Attribute{
						{
							TFSchemaName:             "string_attr",
							TFModelName:              "StringAttr",
							String:                   &codespec.StringAttribute{},
							Description:              new("string description"),
							ComputedOptionalRequired: codespec.Required,
						},
						{
							TFSchemaName:             "bool_attr",
							TFModelName:              "BoolAttr",
							Bool:                     &codespec.BoolAttribute{},
							Description:              new("bool description"),
							ComputedOptionalRequired: codespec.Optional,
						},
						{
							TFSchemaName:             "int_attr",
							TFModelName:              "IntAttr",
							Int64:                    &codespec.Int64Attribute{},
							Description:              new("int description"),
							ComputedOptionalRequired: codespec.ComputedOptional,
						},
						{
							TFSchemaName:             "float_attr",
							TFModelName:              "FloatAttr",
							Float64:                  &codespec.Float64Attribute{},
							Description:              new("float description"),
							ComputedOptionalRequired: codespec.Optional,
						},
						{
							TFSchemaName:             "number_attr",
							TFModelName:              "NumberAttr",
							Number:                   &codespec.NumberAttribute{},
							Description:              new("number description"),
							ComputedOptionalRequired: codespec.Optional,
						},
						{
							TFSchemaName:             "attr_not_included_in_req_bodies",
							TFModelName:              "AttrNotIncludedInReqBodies",
							String:                   &codespec.StringAttribute{},
							Description:              new("string description"),
							ComputedOptionalRequired: codespec.Required,
							ReqBodyUsage:             codespec.OmitAlways,
						},
						{
							TFSchemaName:             "attr_only_in_post_req_bodies",
							TFModelName:              "AttrOnlyInPostReqBodies",
							String:                   &codespec.StringAttribute{},
							Description:              new("string description"),
							ComputedOptionalRequired: codespec.Required,
							ReqBodyUsage:             codespec.OmitInUpdateBody,
						},
						{
							TFSchemaName:             "json_attr",
							TFModelName:              "JsonAttr",
							String:                   &codespec.StringAttribute{},
							CustomType:               &codespec.CustomTypeJSONVar,
							Description:              new("json description"),
							ComputedOptionalRequired: codespec.Required,
						},
						{
							TFSchemaName:             "sensitive_string_attr",
							TFModelName:              "SensitiveStringAttr",
							String:                   &codespec.StringAttribute{},
							Description:              new("sensitive string description"),
							ComputedOptionalRequired: codespec.Required,
							ReqBodyUsage:             codespec.OmitInUpdateBody,
							Sensitive:                true,
						},
					},
				},
			},
			goldenFileName: "primitive-attributes",
		},
		"Expanded model root embed": {
			inputModel: codespec.Resource{
				Name:        "test_name",
				PackageName: "testname",
				Schema: &codespec.Schema{
					ExpandedModel: true,
					Attributes: []codespec.Attribute{
						{
							TFSchemaName:             "project_id",
							TFModelName:              "ProjectId",
							String:                   &codespec.StringAttribute{},
							Description:              new("project id"),
							ComputedOptionalRequired: codespec.Required,
						},
						{
							TFSchemaName:             "connection_name",
							TFModelName:              "ConnectionName",
							String:                   &codespec.StringAttribute{},
							Description:              new("connection name"),
							ComputedOptionalRequired: codespec.Required,
						},
					},
				},
			},
			goldenFileName: "expanded-model",
		},
		"Custom type attributes": {
			inputModel: codespec.Resource{
				Name:        "test_name",
				PackageName: "testname",
				Schema: &codespec.Schema{
					Attributes: []codespec.Attribute{
						{
							TFSchemaName:             "nested_object_attr",
							TFModelName:              "NestedObjectAttr",
							Description:              new("nested object attribute"),
							ComputedOptionalRequired: codespec.Required,
							CustomType:               codespec.NewCustomObjectType("NestedObjectAttr"),
							SingleNested: &codespec.SingleNestedAttribute{
								NestedObject: codespec.NestedAttributeObject{
									Attributes: []codespec.Attribute{
										stringAttr,
										{
											TFSchemaName: "sub_nested_object_attr",
											TFModelName:  "SubNestedObjectAttr",
											CustomType:   codespec.NewCustomObjectType("NestedObjectAttrSubNestedObjectAttr"),
											SingleNested: &codespec.SingleNestedAttribute{
												NestedObject: codespec.NestedAttributeObject{
													Attributes: []codespec.Attribute{
														intAttr,
													},
												},
											},
											ComputedOptionalRequired: codespec.Required,
										},
									},
								},
							},
						},
						{
							TFSchemaName:             "string_list_attr",
							TFModelName:              "StringListAttr",
							Description:              new("string list attribute"),
							ComputedOptionalRequired: codespec.Optional,
							CustomType:               codespec.NewCustomListType(codespec.String),
							List:                     &codespec.ListAttribute{ElementType: codespec.String},
						},
						{
							TFSchemaName:             "nested_list_attr",
							TFModelName:              "NestedListAttr",
							Description:              new("nested list attribute"),
							ComputedOptionalRequired: codespec.Optional,
							CustomType:               codespec.NewCustomNestedListType("NestedListAttr"),
							ListNested: &codespec.ListNestedAttribute{
								NestedObject: codespec.NestedAttributeObject{
									Attributes: []codespec.Attribute{stringAttr, intAttr, doubleCustomNestedListAttr("NestedListAttr")},
								},
							},
						},
						{
							TFSchemaName:             "string_set_attr",
							TFModelName:              "StringSetAttr",
							Description:              new("string set attribute"),
							ComputedOptionalRequired: codespec.Optional,
							CustomType:               codespec.NewCustomSetType(codespec.String),
							Set:                      &codespec.SetAttribute{ElementType: codespec.String},
						},
						{
							TFSchemaName:             "nested_set_attr",
							TFModelName:              "NestedSetAttr",
							Description:              new("nested set attribute"),
							ComputedOptionalRequired: codespec.Optional,
							CustomType:               codespec.NewCustomNestedSetType("NestedSetAttr"),
							SetNested: &codespec.SetNestedAttribute{
								NestedObject: codespec.NestedAttributeObject{
									Attributes: []codespec.Attribute{intAttr},
								},
							},
						},
						{
							TFSchemaName:             "string_map_attr",
							TFModelName:              "StringMapAttr",
							Description:              new("string map attribute"),
							ComputedOptionalRequired: codespec.Optional,
							CustomType:               codespec.NewCustomMapType(codespec.String),
							Map:                      &codespec.MapAttribute{ElementType: codespec.String},
						},
						{
							TFSchemaName:             "map_nested_attribute",
							TFModelName:              "MapNestedAttribute",
							Description:              new("nested map attribute"),
							ComputedOptionalRequired: codespec.Optional,
							CustomType:               codespec.NewCustomNestedMapType("MapNestedAttribute"),
							MapNested: &codespec.MapNestedAttribute{
								NestedObject: codespec.NestedAttributeObject{
									Attributes: []codespec.Attribute{stringAttr},
								},
							},
						},
					},
				},
			},
			goldenFileName: "custom-types-attributes",
		},
		"Timeout attribute": {
			inputModel: codespec.Resource{
				Name:        "test_name",
				PackageName: "testname",
				Schema: &codespec.Schema{
					Attributes: []codespec.Attribute{
						{
							TFSchemaName:             "string_attr",
							TFModelName:              "StringAttr",
							String:                   &codespec.StringAttribute{},
							Description:              new("string description"),
							ComputedOptionalRequired: codespec.Required,
						},
						{
							TFSchemaName: "timeouts",
							TFModelName:  "Timeouts",
							Timeouts: &codespec.TimeoutsAttribute{
								ConfigurableTimeouts: []codespec.Operation{codespec.Create, codespec.Update, codespec.Delete},
							},
							ReqBodyUsage: codespec.OmitAlways,
						},
					},
				},
			},
			goldenFileName: "timeouts",
		},
		"Multiple nested models with same parent attribute name": {
			inputModel: codespec.Resource{
				Name:        "test_name",
				PackageName: "testname",
				Schema: &codespec.Schema{
					Attributes: []codespec.Attribute{
						{
							TFSchemaName:             "first_nested_attr",
							TFModelName:              "FirstNestedAttr",
							Description:              new("first nested attribute"),
							ComputedOptionalRequired: codespec.Optional,
							CustomType:               codespec.NewCustomNestedListType("FirstNestedAttr"),
							ListNested: &codespec.ListNestedAttribute{
								NestedObject: codespec.NestedAttributeObject{
									Attributes: []codespec.Attribute{doubleCustomNestedListAttr("FirstNestedAttr")},
								},
							},
						},
						{
							TFSchemaName:             "second_nested_attr",
							TFModelName:              "SecondNestedAttr",
							Description:              new("second nested attribute"),
							ComputedOptionalRequired: codespec.Optional,
							CustomType:               codespec.NewCustomNestedListType("SecondNestedAttr"),
							ListNested: &codespec.ListNestedAttribute{
								NestedObject: codespec.NestedAttributeObject{
									Attributes: []codespec.Attribute{doubleCustomNestedListAttr("SecondNestedAttr")},
								},
							},
						},
					},
				},
			},
			goldenFileName: "multiple-nested-models-same-parent-attr-name",
		},
		"Deprecation message": {
			inputModel: codespec.Resource{
				Name:        "test_name",
				PackageName: "testname",
				Schema: &codespec.Schema{
					DeprecationMessage: new("This resource is deprecated. Please use the test_name_new resource instead."),
					Attributes: []codespec.Attribute{
						{
							TFSchemaName:             "string_attr",
							TFModelName:              "StringAttr",
							String:                   &codespec.StringAttribute{},
							Description:              new("string description"),
							ComputedOptionalRequired: codespec.Required,
						},
					},
				},
			},
			goldenFileName: "deprecation-message",
		},
		"Apiname tag generation": {
			inputModel: codespec.Resource{
				Name:        "test_name",
				PackageName: "testname",
				Schema: &codespec.Schema{
					Attributes: []codespec.Attribute{
						{
							// APIName matches Uncapitalize(TFModelName) - no apiname tag needed
							TFSchemaName:             "project_id",
							TFModelName:              "GroupId",
							APIName:                  "groupId",
							String:                   &codespec.StringAttribute{},
							Description:              new("project identifier (aliased from groupId)"),
							ComputedOptionalRequired: codespec.Required,
							ReqBodyUsage:             codespec.OmitAlways,
						},
						{
							// APIName differs from Uncapitalize(TFModelName) - apiname tag needed
							TFSchemaName:             "project_id_with_tag",
							TFModelName:              "ProjectIdWithTag",
							APIName:                  "groupId",
							String:                   &codespec.StringAttribute{},
							Description:              new("project identifier with explicit apiname tag"),
							ComputedOptionalRequired: codespec.Required,
							ReqBodyUsage:             codespec.OmitAlways,
						},
						{
							// Empty APIName - no apiname tag (backwards compatible)
							TFSchemaName:             "normal_attr",
							TFModelName:              "NormalAttr",
							String:                   &codespec.StringAttribute{},
							Description:              new("normal attribute without APIName"),
							ComputedOptionalRequired: codespec.Optional,
						},
					},
				},
			},
			goldenFileName: "apiname-tag",
		},
		"Skipstatelistmerge tag generation": {
			inputModel: codespec.Resource{
				Name:        "test_name",
				PackageName: "testname",
				Schema: &codespec.Schema{
					Attributes: []codespec.Attribute{
						{
							TFSchemaName:             "string_attr",
							TFModelName:              "StringAttr",
							String:                   &codespec.StringAttribute{},
							Description:              new("string description"),
							ComputedOptionalRequired: codespec.Required,
						},
						{
							TFSchemaName:             "nested_list_attr",
							TFModelName:              "NestedListAttr",
							Description:              new("nested list attribute"),
							ComputedOptionalRequired: codespec.Computed,
							CustomType:               codespec.NewCustomNestedListType("NestedListAttr"),
							ListNested: &codespec.ListNestedAttribute{
								NestedObject: codespec.NestedAttributeObject{
									Attributes: []codespec.Attribute{stringAttr},
								},
							},
							SkipStateListMerge: true,
						},
					},
				},
			},
			goldenFileName: "skip-state-list-merge-tag",
		},
		"Plan modifiers using immutable computed": {
			inputModel: codespec.Resource{
				Name:        "test_name",
				PackageName: "testname",
				Schema: &codespec.Schema{
					Attributes: []codespec.Attribute{
						{
							TFSchemaName:             "secret",
							TFModelName:              "Secret",
							String:                   &codespec.StringAttribute{},
							Description:              new("The secret for the service account"),
							ComputedOptionalRequired: codespec.Computed,
							Sensitive:                true,
							ImmutableComputed:        true,
						},
						{
							TFSchemaName:             "name",
							TFModelName:              "Name",
							String:                   &codespec.StringAttribute{},
							Description:              new("Name of the service account"),
							ComputedOptionalRequired: codespec.Optional,
						},
						{
							TFSchemaName:             "count",
							TFModelName:              "Count",
							Int64:                    &codespec.Int64Attribute{},
							Description:              new("The count value"),
							ComputedOptionalRequired: codespec.Computed,
							ImmutableComputed:        true,
						},
						{
							TFSchemaName:             "enabled",
							TFModelName:              "Enabled",
							Bool:                     &codespec.BoolAttribute{},
							Description:              new("Whether feature is enabled"),
							ComputedOptionalRequired: codespec.Computed,
							ImmutableComputed:        true,
						},
					},
				},
			},
			goldenFileName: "plan-modifiers-immutable-computed",
		},
		"Plan modifiers using requires replace": {
			inputModel: codespec.Resource{
				Name:        "test_name",
				PackageName: "testname",
				Schema: &codespec.Schema{
					Attributes: []codespec.Attribute{
						{
							TFSchemaName:             "region",
							TFModelName:              "Region",
							String:                   &codespec.StringAttribute{},
							Description:              new("region description"),
							ComputedOptionalRequired: codespec.Required,
							RequiresReplace:          true,
						},
						{
							TFSchemaName:             "vpc_region_name",
							TFModelName:              "VpcRegionName",
							String:                   &codespec.StringAttribute{},
							Description:              new("vpc region name description"),
							ComputedOptionalRequired: codespec.ComputedOptional,
							RequiresReplace:          true,
						},
						{
							TFSchemaName:             "enabled",
							TFModelName:              "Enabled",
							Bool:                     &codespec.BoolAttribute{},
							Description:              new("enabled description"),
							ComputedOptionalRequired: codespec.Optional,
							RequiresReplace:          true,
						},
						{
							TFSchemaName:             "id",
							TFModelName:              "Id",
							String:                   &codespec.StringAttribute{},
							Description:              new("id description"),
							ComputedOptionalRequired: codespec.Computed,
							ImmutableComputed:        true,
						},
					},
				},
			},
			goldenFileName: "plan-modifiers-requires-replace",
		},
		"Plan modifiers using create only": {
			inputModel: codespec.Resource{
				Name:        "test_name",
				PackageName: "testname",
				Schema: &codespec.Schema{
					Attributes: []codespec.Attribute{
						{
							TFSchemaName:             "string_attr",
							TFModelName:              "StringAttr",
							String:                   &codespec.StringAttribute{},
							Description:              new("string description"),
							ComputedOptionalRequired: codespec.Required,
							CreateOnly:               true,
						},
						{
							TFSchemaName:             "bool_attr",
							TFModelName:              "BoolAttr",
							Bool:                     &codespec.BoolAttribute{},
							Description:              new("bool description"),
							ComputedOptionalRequired: codespec.Optional,
							CreateOnly:               true,
						},
						{
							TFSchemaName:             "int_attr",
							TFModelName:              "IntAttr",
							Int64:                    &codespec.Int64Attribute{},
							Description:              new("int description"),
							ComputedOptionalRequired: codespec.ComputedOptional,
							CreateOnly:               true,
						},
						{
							TFSchemaName:             "float_attr",
							TFModelName:              "FloatAttr",
							Float64:                  &codespec.Float64Attribute{},
							Description:              new("float description"),
							ComputedOptionalRequired: codespec.Optional,
							CreateOnly:               true,
						},
						{
							TFSchemaName:             "number_attr",
							TFModelName:              "NumberAttr",
							Number:                   &codespec.NumberAttribute{},
							Description:              new("number description"),
							ComputedOptionalRequired: codespec.Optional,
							CreateOnly:               true,
						},
						{
							TFSchemaName: "simple_list_attr",
							TFModelName:  "SimpleListAttr",
							CustomType:   codespec.NewCustomListType(codespec.String),
							List: &codespec.ListAttribute{
								ElementType: codespec.String,
							},
							Description:              new("simple arr description"),
							ComputedOptionalRequired: codespec.Optional,
							CreateOnly:               true,
						},
						{
							TFSchemaName: "simple_set_attr",
							TFModelName:  "SimpleSetAttr",
							CustomType:   codespec.NewCustomSetType(codespec.Float64),
							Set: &codespec.SetAttribute{
								ElementType: codespec.Float64,
							},
							Description:              new("simple set description"),
							ComputedOptionalRequired: codespec.Optional,
							CreateOnly:               true,
						},
						{
							TFSchemaName: "simple_map_attr",
							TFModelName:  "SimpleMapAttr",
							CustomType:   codespec.NewCustomMapType(codespec.Bool),
							Map: &codespec.MapAttribute{
								ElementType: codespec.Bool,
							},
							Description:              new("simple map description"),
							ComputedOptionalRequired: codespec.Optional,
							CreateOnly:               true,
						},
						{
							TFSchemaName:             "nested_single_attr",
							TFModelName:              "NestedSingleAttr",
							Description:              new("nested single attribute"),
							ComputedOptionalRequired: codespec.Required,
							CustomType:               codespec.NewCustomObjectType("NestedSingleAttr"),
							SingleNested: &codespec.SingleNestedAttribute{
								NestedObject: codespec.NestedAttributeObject{
									Attributes: []codespec.Attribute{intAttr},
								},
							},
							CreateOnly: true,
						},
						{
							TFSchemaName:             "nested_list_attr",
							TFModelName:              "NestedListAttr",
							Description:              new("nested list attribute"),
							ComputedOptionalRequired: codespec.Optional,
							CustomType:               codespec.NewCustomNestedListType("NestedListAttr"),
							ListNested: &codespec.ListNestedAttribute{
								NestedObject: codespec.NestedAttributeObject{
									Attributes: []codespec.Attribute{intAttr},
								},
							},
							CreateOnly: true,
						},
						{
							TFSchemaName:             "set_nested_attribute",
							TFModelName:              "SetNestedAttribute",
							Description:              new("set nested attribute"),
							ComputedOptionalRequired: codespec.ComputedOptional,
							CustomType:               codespec.NewCustomNestedSetType("SetNestedAttribute"),
							SetNested: &codespec.SetNestedAttribute{
								NestedObject: codespec.NestedAttributeObject{
									Attributes: []codespec.Attribute{intAttr},
								},
							},
							CreateOnly: true,
						},
						{
							TFSchemaName:             "map_nested_attribute",
							TFModelName:              "MapNestedAttribute",
							Description:              new("map nested attribute"),
							ComputedOptionalRequired: codespec.ComputedOptional,
							CustomType:               codespec.NewCustomNestedMapType("MapNestedAttribute"),
							MapNested: &codespec.MapNestedAttribute{
								NestedObject: codespec.NestedAttributeObject{
									Attributes: []codespec.Attribute{intAttr},
								},
							},
							CreateOnly: true,
						},
					},
				},
			},
			goldenFileName: "plan-modifiers-create-only",
		},
	}

	for testName, tc := range schemaGenFromCodeSpecTestCases {
		t.Run(testName, func(t *testing.T) {
			result, err := schema.GenerateGoCode(&tc.inputModel)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			g := goldie.New(t, goldie.WithNameSuffix(".golden.go"))
			g.Assert(t, tc.goldenFileName, result)
		})
	}
}
