package searchindex

import (
	"bytes"
	"context"
	"encoding/json"
	"strconv"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/conversion"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/retrystrategy"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/schemafunc"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/validate"
	"go.mongodb.org/atlas-sdk/v20250312029/admin"
)

func flattenSearchIndexSynonyms(synonyms []admin.SearchSynonymMappingDefinition) []map[string]any {
	synonymsMap := make([]map[string]any, len(synonyms))
	for i, s := range synonyms {
		synonymsMap[i] = map[string]any{
			"name":              s.Name,
			"analyzer":          s.Analyzer,
			"source_collection": s.Source.Collection,
		}
	}
	return synonymsMap
}

func expandSearchIndexSynonyms(d *schema.ResourceData) []admin.SearchSynonymMappingDefinition {
	var synonymsList []admin.SearchSynonymMappingDefinition
	if vSynonyms, ok := d.GetOk("synonyms"); ok {
		for _, s := range vSynonyms.(*schema.Set).List() {
			synonym := s.(map[string]any)
			synonymsDoc := admin.SearchSynonymMappingDefinition{
				Name:     synonym["name"].(string),
				Analyzer: synonym["analyzer"].(string),
				Source: admin.SynonymSource{
					Collection: synonym["source_collection"].(string),
				},
			}
			synonymsList = append(synonymsList, synonymsDoc)
		}
	}
	return synonymsList
}

func marshalSearchIndex(fields any) (string, error) {
	respBytes, err := json.Marshal(fields)
	return string(respBytes), err
}

func unmarshalSearchIndexMappingFields(str string) (map[string]any, diag.Diagnostics) {
	fields := map[string]any{}
	if str == "" {
		return fields, nil
	}
	if err := json.Unmarshal([]byte(str), &fields); err != nil {
		return nil, diag.Errorf("cannot unmarshal search index attribute `mappings_fields` because it has an incorrect format")
	}
	return fields, nil
}

func unmarshalJSONArrayForAttr(str, attr string) ([]map[string]any, diag.Diagnostics) {
	arr := []map[string]any{}
	if str == "" {
		return arr, nil
	}
	if err := json.Unmarshal([]byte(str), &arr); err != nil {
		return nil, diag.Errorf("cannot unmarshal search index attribute `%s` because it has an incorrect format", attr)
	}
	return arr, nil
}

func unmarshalSearchIndexFields(str string) ([]map[string]any, diag.Diagnostics) {
	return unmarshalJSONArrayForAttr(str, "fields")
}

func UnmarshalSearchIndexAnalyzersFields(str string) ([]admin.AtlasSearchAnalyzer, diag.Diagnostics) {
	fields := []admin.AtlasSearchAnalyzer{}
	if str == "" {
		return nil, nil // don't send analyzers field to Atlas if empty
	}
	dec := json.NewDecoder(bytes.NewReader([]byte(str)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&fields); err != nil {
		return nil, diag.Errorf("cannot unmarshal search index attribute `analyzers` because it has an incorrect format")
	}
	return fields, nil
}

func expandSearchIndexTypeSets(d *schema.ResourceData) ([]admin.SearchTypeSets, diag.Diagnostics) {
	var result []admin.SearchTypeSets

	v, ok := d.GetOk("type_sets")
	if !ok {
		return result, nil
	}

	for _, raw := range v.(*schema.Set).List() {
		item := raw.(map[string]any)

		ts := admin.SearchTypeSets{
			Name: item["name"].(string),
		}

		if s, ok := item["types"].(string); ok && s != "" {
			arr, diags := unmarshalJSONArrayForAttr(s, "type_sets.types")
			if diags != nil {
				return nil, diags
			}
			types := make([]any, len(arr))
			for idx, elem := range arr {
				types[idx] = elem
			}
			ts.Types = types
		}

		result = append(result, ts)
	}

	return result, nil
}

func MarshalStoredSource(obj any) (string, error) {
	if obj == nil {
		return "", nil
	}
	if b, ok := obj.(bool); ok {
		return strconv.FormatBool(b), nil
	}
	respBytes, err := json.Marshal(obj)
	return string(respBytes), err
}

func UnmarshalStoredSource(str string) (any, diag.Diagnostics) {
	switch str {
	case "":
		return any(nil), nil
	case "true":
		return true, nil
	case "false":
		return false, nil
	default:
		var obj any
		if err := json.Unmarshal([]byte(str), &obj); err != nil {
			return nil, diag.Errorf("cannot unmarshal search index attribute `stored_source` because it has an incorrect format")
		}
		return obj, nil
	}
}

func marshalSort(sort any) (string, error) {
	if sort == nil {
		return "", nil
	}
	return marshalSearchIndex(sort)
}

// UnmarshalSort returns raw JSON so Atlas receives the field order defined by the user, which it uses when the index is created.
func UnmarshalSort(str string) (any, diag.Diagnostics) {
	if str == "" {
		return nil, nil
	}
	var fields map[string]any
	if err := json.Unmarshal([]byte(str), &fields); err != nil {
		return nil, diag.Errorf("cannot unmarshal search index attribute `sort` because it has an incorrect format")
	}
	return json.RawMessage(str), nil
}

func flattenDefinitionVersion(version *admin.SearchIndexDefinitionVersion) []map[string]any {
	if version == nil {
		return nil
	}
	return []map[string]any{{
		"version":    version.GetVersion(),
		"created_at": conversion.TimePtrToStringPtr(version.CreatedAt),
	}}
}

func flattenStatusDetail(details []admin.VectorSearchHostStatusDetail) ([]map[string]any, error) {
	result := make([]map[string]any, len(details))
	for i := range details {
		mainIndex, err := flattenStatusDetailIndex(details[i].MainIndex)
		if err != nil {
			return nil, err
		}
		stagedIndex, err := flattenStatusDetailIndex(details[i].StagedIndex)
		if err != nil {
			return nil, err
		}
		result[i] = map[string]any{
			"hostname":     details[i].GetHostname(),
			"queryable":    details[i].GetQueryable(),
			"status":       details[i].GetStatus(),
			"main_index":   mainIndex,
			"staged_index": stagedIndex,
		}
	}
	return result, nil
}

func flattenStatusDetailIndex(index *admin.VectorSearchIndexStatusDetail) ([]map[string]any, error) {
	if index == nil {
		return nil, nil
	}
	var definition []map[string]any
	if index.Definition != nil {
		storedSource, err := MarshalStoredSource(index.Definition.GetStoredSource())
		if err != nil {
			return nil, err
		}
		definition = []map[string]any{{
			"num_partitions": index.Definition.GetNumPartitions(),
			"stored_source":  storedSource,
		}}
	}
	return []map[string]any{{
		"definition":         definition,
		"definition_version": flattenDefinitionVersion(index.DefinitionVersion),
		"message":            index.GetMessage(),
		"queryable":          index.GetQueryable(),
		"status":             index.GetStatus(),
	}}, nil
}

func diffSuppressJSON(k, old, newStr string, d *schema.ResourceData) bool {
	return schemafunc.EqualJSON(old, newStr, "vector search index")
}

// searchIndexPendingStates is used for all operations. Over-inclusion is safe; only reaching a target state matters (e.g., an index can be IN_PROGRESS when delete is called).
var searchIndexPendingStates = []string{"PENDING", "BUILDING", "IN_PROGRESS", "MIGRATING", "DELETING"}

func resourceSearchIndexRefreshFunc(ctx context.Context, clusterName, projectID, indexID string, connV2 *admin.APIClient) retry.StateRefreshFunc {
	return func() (any, string, error) {
		searchIndex, resp, err := connV2.AtlasSearchAPI.GetClusterSearchIndex(ctx, projectID, clusterName, indexID).Execute()
		if err != nil {
			if validate.StatusNotFound(resp) {
				return "", retrystrategy.RetryStrategyDeletedState, nil
			}
			return nil, "ERROR", err
		}
		return searchIndex, conversion.SafeValue(searchIndex.Status), nil
	}
}

func canonicalizeJSONString(s string) string {
	if s == "" {
		return ""
	}
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		return s
	}
	by, err := json.Marshal(v)
	if err != nil {
		return s
	}
	return string(by)
}

func hashTypeSetElement(v any) int {
	m := v.(map[string]any)
	name := ""
	if nv, ok := m["name"].(string); ok {
		name = nv
	}
	typesStr, _ := m["types"].(string)
	canon := canonicalizeJSONString(typesStr)
	return schema.HashString(name + "|" + canon)
}
