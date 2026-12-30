package codespec_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/mongodb/terraform-provider-mongodbatlas/tools/codegen/codespec"
)

func TestConvertToProviderSpec_listItemRead(t *testing.T) {
	testCases := map[string]struct {
		expectedListItem    *codespec.ListItem
		expectedComputality map[string]codespec.ComputedOptionalRequired
	}{
		"test_list_item_read": {
			expectedListItem: &codespec.ListItem{ArrayProperty: "results", KeyProperty: "name", KeyAttribute: "item_id"},
			// results, links and totalCount are replaced by the item attributes; name is ignored in config
			expectedComputality: map[string]codespec.ComputedOptionalRequired{
				"group_id":     codespec.Required,
				"item_id":      codespec.Required,
				"requester_id": codespec.Required,
				"status":       codespec.Computed,
			},
		},
		"test_list_item_nested_array": {
			expectedListItem: &codespec.ListItem{ArrayProperty: "secrets", KeyProperty: "id", KeyAttribute: "secret_id"},
			// parent attributes (parent_id from the response, secrets) are not added, only the secret item attributes
			expectedComputality: map[string]codespec.ComputedOptionalRequired{
				"expires_after_hours": codespec.Optional,
				"expires_at":          codespec.Computed,
				"group_id":            codespec.Required,
				"parent_id":           codespec.Required,
				"secret_id":           codespec.Computed,
			},
		},
	}
	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			result, err := codespec.ToCodeSpecModel(testDataAPISpecPath, testDataConfigPath, &name, nil)
			require.NoError(t, err)
			require.Len(t, result.Resources, 1)
			res := result.Resources[0]
			assert.Equal(t, tc.expectedListItem, res.Operations.Read.ListItem)
			computability := map[string]codespec.ComputedOptionalRequired{}
			for i := range res.Schema.Attributes {
				attr := &res.Schema.Attributes[i]
				computability[attr.TFSchemaName] = attr.ComputedOptionalRequired
			}
			assert.Equal(t, tc.expectedComputality, computability)
		})
	}
}

func TestConvertToProviderSpec_listItemReadInvalid(t *testing.T) {
	testCases := map[string]string{
		"test_list_item_missing_array": "list_item array_property items not found in read response",
		"test_list_item_not_an_array":  "list_item array_property totalCount is not an array of objects",
	}
	for name, expectedErr := range testCases {
		t.Run(name, func(t *testing.T) {
			_, err := codespec.ToCodeSpecModel(testDataAPISpecPath, "testdata/config-list-item-invalid.yml", &name, nil)
			require.ErrorContains(t, err, expectedErr)
		})
	}
}

func TestConvertToProviderSpec_readQueryParams(t *testing.T) {
	testCases := map[string][]string{
		"test_list_item_read":          {"requesterId"}, // includeExtra has no matching attribute
		"test_list_item_nested_array":  nil,
		"test_resource_no_schema_opts": nil,
	}
	for name, expected := range testCases {
		t.Run(name, func(t *testing.T) {
			result, err := codespec.ToCodeSpecModel(testDataAPISpecPath, testDataConfigPath, &name, nil)
			require.NoError(t, err)
			require.Len(t, result.Resources, 1)
			assert.Equal(t, expected, result.Resources[0].Operations.Read.QueryParams)
		})
	}
}
