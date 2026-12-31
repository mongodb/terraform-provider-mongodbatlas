package searchindex

import (
	"context"
	"errors"
	"fmt"
	"log"
	"regexp"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/conversion"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/deletenotfound"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/retrystrategy"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/validate"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/config"
	"go.mongodb.org/atlas-sdk/v20250312029/admin"
)

const (
	vectorSearch                  = "vectorSearch"
	indexBuildDelayAndMinTimeout  = 1 * time.Minute
	indexDeleteDelayAndMinTimeout = 5 * time.Second
	ErrorImportFormat             = "import format error: to import a search index, use the format {project_id}/{cluster_name}/{index_id} (recommended) OR {project_id}--{cluster_name}--{index_id}"
)

var legacyImportIDRegex = regexp.MustCompile(`(?s)^([0-9a-fA-F]{24})--(.+)--([0-9a-fA-F]{24})$`)

func Resource() *schema.Resource {
	return &schema.Resource{
		CreateWithoutTimeout: resourceCreate,
		ReadContext:          resourceRead,
		UpdateWithoutTimeout: resourceUpdate,
		DeleteContext:        resourceDelete,
		Importer: &schema.ResourceImporter{
			StateContext: resourceImportState,
		},
		Schema: returnSearchIndexSchema(),
		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(3 * time.Hour),
			Update: schema.DefaultTimeout(3 * time.Hour),
			Delete: schema.DefaultTimeout(3 * time.Hour),
		},
	}
}

func returnSearchIndexSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"project_id": {
			Type:     schema.TypeString,
			Required: true,
			ForceNew: true,
		},
		"cluster_name": {
			Type:     schema.TypeString,
			Required: true,
			ForceNew: true,
		},
		"index_id": {
			Type:     schema.TypeString,
			Computed: true,
		},
		"analyzer": {
			Type:     schema.TypeString,
			Optional: true,
		},
		"analyzers": {
			Type:             schema.TypeString,
			Optional:         true,
			DiffSuppressFunc: diffSuppressJSON,
		},
		"collection_name": {
			Type:     schema.TypeString,
			Required: true,
		},
		"database": {
			Type:     schema.TypeString,
			Required: true,
		},
		"name": {
			Type:     schema.TypeString,
			Required: true,
		},
		"search_analyzer": {
			Type:     schema.TypeString,
			Optional: true,
		},
		"mappings_dynamic": {
			Type:          schema.TypeBool,
			Optional:      true,
			ConflictsWith: []string{"mappings_dynamic_config"},
		},
		"mappings_dynamic_config": {
			Type:             schema.TypeString,
			Optional:         true,
			DiffSuppressFunc: diffSuppressJSON,
			ConflictsWith:    []string{"mappings_dynamic"},
		},
		"mappings_fields": {
			Type:             schema.TypeString,
			Optional:         true,
			DiffSuppressFunc: diffSuppressJSON,
		},
		"synonyms": {
			Type:     schema.TypeSet,
			Optional: true,
			Elem: &schema.Resource{
				Schema: map[string]*schema.Schema{
					"analyzer": {
						Type:     schema.TypeString,
						Required: true,
					},
					"name": {
						Type:     schema.TypeString,
						Required: true,
					},
					"source_collection": {
						Type:     schema.TypeString,
						Required: true,
					},
				},
			},
		},
		"status": {
			Type:     schema.TypeString,
			Computed: true,
		},
		"wait_for_index_build_completion": {
			Type:     schema.TypeBool,
			Optional: true,
		},
		"type": {
			Type:     schema.TypeString,
			Optional: true,
		},
		"fields": {
			Type:             schema.TypeString,
			Optional:         true,
			DiffSuppressFunc: diffSuppressJSON,
		},
		"stored_source": {
			Type:             schema.TypeString,
			Optional:         true,
			DiffSuppressFunc: diffSuppressJSON,
		},
		"type_sets": {
			Type:     schema.TypeSet,
			Optional: true,
			Set:      hashTypeSetElement,
			Elem: &schema.Resource{
				Schema: map[string]*schema.Schema{
					"name": {
						Type:     schema.TypeString,
						Required: true,
					},
					"types": {
						Type:             schema.TypeString,
						Optional:         true,
						DiffSuppressFunc: diffSuppressJSON,
					},
				},
			},
		},
		"num_partitions": {
			Type:     schema.TypeInt,
			Optional: true,
		},
		"sort": {
			Type:             schema.TypeString,
			Optional:         true,
			DiffSuppressFunc: diffSuppressJSON, // Atlas ignores updates that only change the field order.
		},
		"nested_root": {
			Type:     schema.TypeString,
			Optional: true,
		},
		"queryable": {
			Type:     schema.TypeBool,
			Computed: true,
		},
		"latest_definition_version": definitionVersionSchema(),
		"synonym_mapping_status": {
			Type:     schema.TypeString,
			Computed: true,
		},
		"status_detail": statusDetailSchema(),
	}
}

// definitionVersionSchema, statusDetailSchema and statusDetailIndexSchema are computed-only, so they are shared with the data sources.
func definitionVersionSchema() *schema.Schema {
	return &schema.Schema{
		Type:     schema.TypeList,
		Computed: true,
		Elem: &schema.Resource{
			Schema: map[string]*schema.Schema{
				"version": {
					Type:     schema.TypeInt,
					Computed: true,
				},
				"created_at": {
					Type:     schema.TypeString,
					Computed: true,
				},
			},
		},
	}
}

func statusDetailSchema() *schema.Schema {
	return &schema.Schema{
		Type:     schema.TypeList,
		Computed: true,
		Elem: &schema.Resource{
			Schema: map[string]*schema.Schema{
				"hostname": {
					Type:     schema.TypeString,
					Computed: true,
				},
				"queryable": {
					Type:     schema.TypeBool,
					Computed: true,
				},
				"status": {
					Type:     schema.TypeString,
					Computed: true,
				},
				"main_index":   statusDetailIndexSchema(),
				"staged_index": statusDetailIndexSchema(),
			},
		},
	}
}

func statusDetailIndexSchema() *schema.Schema {
	return &schema.Schema{
		Type:     schema.TypeList,
		Computed: true,
		Elem: &schema.Resource{
			Schema: map[string]*schema.Schema{
				"definition": {
					Type:     schema.TypeList,
					Computed: true,
					Elem: &schema.Resource{
						Schema: map[string]*schema.Schema{
							"num_partitions": {
								Type:     schema.TypeInt,
								Computed: true,
							},
							"stored_source": {
								Type:     schema.TypeString,
								Computed: true,
							},
						},
					},
				},
				"definition_version": definitionVersionSchema(),
				"message": {
					Type:     schema.TypeString,
					Computed: true,
				},
				"queryable": {
					Type:     schema.TypeBool,
					Computed: true,
				},
				"status": {
					Type:     schema.TypeString,
					Computed: true,
				},
			},
		},
	}
}

// setStatusAttributes sets the read-only attributes that describe the build state of the index in the resource and the singular data source.
func setStatusAttributes(d *schema.ResourceData, searchIndex *admin.SearchIndexResponse) diag.Diagnostics {
	if err := d.Set("status", searchIndex.Status); err != nil {
		return diag.Errorf("error setting `status` for search index (%s): %s", d.Id(), err)
	}

	if err := d.Set("queryable", searchIndex.Queryable); err != nil {
		return diag.Errorf("error setting `queryable` for search index (%s): %s", d.Id(), err)
	}

	if err := d.Set("latest_definition_version", flattenDefinitionVersion(searchIndex.LatestDefinitionVersion)); err != nil {
		return diag.Errorf("error setting `latest_definition_version` for search index (%s): %s", d.Id(), err)
	}

	if err := d.Set("synonym_mapping_status", searchIndex.SynonymMappingStatus); err != nil {
		return diag.Errorf("error setting `synonym_mapping_status` for search index (%s): %s", d.Id(), err)
	}

	statusDetail, err := flattenStatusDetail(searchIndex.GetStatusDetail())
	if err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set("status_detail", statusDetail); err != nil {
		return diag.Errorf("error setting `status_detail` for search index (%s): %s", d.Id(), err)
	}
	return nil
}

func setMappingsAttributesFromDefinition(d *schema.ResourceData, mappings *admin.SearchMappings) diag.Diagnostics {
	if mappings == nil {
		return nil
	}

	switch v := mappings.GetDynamic().(type) {
	case bool:
		if err := d.Set("mappings_dynamic", v); err != nil {
			return diag.Errorf("error setting `mappings_dynamic` for search index (%s): %s", d.Id(), err)
		}
	case map[string]any:
		j, err := marshalSearchIndex(v)
		if err != nil {
			return diag.FromErr(err)
		}
		if err := d.Set("mappings_dynamic_config", j); err != nil {
			return diag.Errorf("error setting `mappings_dynamic_config` for search index (%s): %s", d.Id(), err)
		}
	default:
		log.Printf("[DEBUG] search_index: unexpected mappings.dynamic type: %T", v)
	}

	if fields := mappings.Fields; fields != nil && len(*fields) > 0 {
		searchIndexMappingFields, err := marshalSearchIndex(*fields)
		if err != nil {
			return diag.FromErr(err)
		}
		if err := d.Set("mappings_fields", searchIndexMappingFields); err != nil {
			return diag.Errorf("error setting `mappings_fields` for for search index (%s): %s", d.Id(), err)
		}
	}
	return nil
}

func resourceImportState(ctx context.Context, d *schema.ResourceData, meta any) ([]*schema.ResourceData, error) {
	projectID, clusterName, indexID, legacy, err := SplitImportID(d.Id())
	if err != nil {
		return nil, err
	}
	if legacy {
		log.Printf("[WARN] %s: %s", conversion.LegacyImportFormatWarningSummary, conversion.LegacyImportFormatWarningDetail("{project_id}--{cluster_name}--{index_id}", "{project_id}/{cluster_name}/{index_id}"))
	}

	connV2 := meta.(*config.MongoDBClient).AtlasV2
	_, _, err = connV2.AtlasSearchAPI.GetClusterSearchIndex(ctx, projectID, clusterName, indexID).Execute()
	if err != nil {
		return nil, fmt.Errorf("couldn't import search index (%s) in projectID (%s) and Cluster (%s), error: %s", indexID, projectID, clusterName, err)
	}

	if err := d.Set("project_id", projectID); err != nil {
		log.Printf("[WARN] Error setting project_id for (%s): %s", projectID, err)
	}

	if err := d.Set("cluster_name", clusterName); err != nil {
		log.Printf("[WARN] Error setting cluster_name for (%s): %s", clusterName, err)
	}

	if err := d.Set("index_id", indexID); err != nil {
		log.Printf("[WARN] Error setting index_id for (%s): %s", indexID, err)
	}

	d.SetId(conversion.EncodeStateID(map[string]string{
		"project_id":   projectID,
		"cluster_name": clusterName,
		"index_id":     indexID,
	}))

	return []*schema.ResourceData{d}, nil
}

// SplitImportID splits an import ID in the format {project_id}/{cluster_name}/{index_id},
// or in the legacy format {project_id}--{cluster_name}--{index_id}, where the cluster name can contain hyphens.
func SplitImportID(id string) (projectID, clusterName, indexID string, legacy bool, err error) {
	if ok, parts := conversion.ImportSplit(id, 3); ok {
		return parts[0], parts[1], parts[2], false, nil
	}
	parts := legacyImportIDRegex.FindStringSubmatch(id)
	if len(parts) != 4 {
		err = errors.New(ErrorImportFormat)
		return
	}
	return parts[1], parts[2], parts[3], true, nil
}

func resourceDelete(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	ids := conversion.DecodeStateID(d.Id())
	projectID := ids["project_id"]
	clusterName := ids["cluster_name"]
	indexID := ids["index_id"]

	connV2 := meta.(*config.MongoDBClient).AtlasV2
	httpResp, err := connV2.AtlasSearchAPI.DeleteClusterSearchIndex(ctx, projectID, clusterName, indexID).Execute()
	if err != nil && !deletenotfound.IsNotFound(ctx, httpResp, err) {
		return diag.Errorf("error deleting search index (%s): %s", d.Get("name").(string), err)
	}

	stateConf := &retry.StateChangeConf{
		Pending:    searchIndexPendingStates,
		Target:     []string{retrystrategy.RetryStrategyDeletedState},
		Refresh:    resourceSearchIndexRefreshFunc(ctx, clusterName, projectID, indexID, connV2),
		Timeout:    d.Timeout(schema.TimeoutDelete),
		MinTimeout: indexDeleteDelayAndMinTimeout,
		Delay:      indexDeleteDelayAndMinTimeout,
	}
	if _, err = stateConf.WaitForStateContext(ctx); err != nil {
		return diag.Errorf("error waiting for search index (%s) to be deleted: %s", d.Get("name").(string), err)
	}
	return nil
}

func resourceUpdate(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	connV2 := meta.(*config.MongoDBClient).AtlasV2
	ids := conversion.DecodeStateID(d.Id())
	projectID := ids["project_id"]
	clusterName := ids["cluster_name"]
	indexID := ids["index_id"]
	indexName := d.Get("name").(string)

	if d.HasChange("name") || d.HasChange("type") || d.HasChange("database") || d.HasChange("collection_name") {
		return diag.Errorf("error updating search index (%s): attributes name, type, database and collection_name can't be updated", indexName)
	}

	searchRead, _, err := connV2.AtlasSearchAPI.GetClusterSearchIndex(ctx, projectID, clusterName, indexID).Execute()
	if err != nil {
		return diag.Errorf("error getting search index information: %s", err)
	}
	searchIndex := &admin.SearchIndexUpdateRequest{
		Definition: admin.SearchIndexUpdateRequestDefinition{
			Analyzer:       searchRead.LatestDefinition.Analyzer,
			Analyzers:      searchRead.LatestDefinition.Analyzers,
			Mappings:       searchRead.LatestDefinition.Mappings,
			SearchAnalyzer: searchRead.LatestDefinition.SearchAnalyzer,
			StoredSource:   searchRead.LatestDefinition.StoredSource,
			Synonyms:       searchRead.LatestDefinition.Synonyms,
			Fields:         searchRead.LatestDefinition.Fields,
			NumPartitions:  searchRead.LatestDefinition.NumPartitions,
			TypeSets:       searchRead.LatestDefinition.TypeSets,
			Sort:           searchRead.LatestDefinition.Sort,
			NestedRoot:     searchRead.LatestDefinition.NestedRoot,
		},
	}

	if d.HasChange("sort") {
		sort, err := UnmarshalSort(d.Get("sort").(string))
		if err != nil {
			return err
		}
		searchIndex.Definition.Sort = sort
	}

	if d.HasChange("nested_root") {
		searchIndex.Definition.NestedRoot = conversion.StringPtr(d.Get("nested_root").(string))
	}

	if d.HasChange("analyzer") {
		searchIndex.Definition.Analyzer = conversion.StringPtr(d.Get("analyzer").(string))
	}

	if d.HasChange("num_partitions") {
		searchIndex.Definition.NumPartitions = conversion.IntPtr(d.Get("num_partitions").(int))
	}

	if d.HasChange("search_analyzer") {
		searchIndex.Definition.SearchAnalyzer = conversion.StringPtr(d.Get("search_analyzer").(string))
	}

	if d.HasChange("analyzers") {
		analyzers, err := UnmarshalSearchIndexAnalyzersFields(d.Get("analyzers").(string))
		if err != nil {
			return err
		}
		searchIndex.Definition.Analyzers = &analyzers
	}

	if d.HasChange("mappings_dynamic_config") {
		cfg := d.Get("mappings_dynamic_config").(string)
		if cfg != "" {
			obj, diags := unmarshalSearchIndexMappingFields(cfg)
			if diags != nil {
				return diags
			}
			if searchIndex.Definition.Mappings == nil {
				searchIndex.Definition.Mappings = &admin.SearchMappings{}
			}
			searchIndex.Definition.Mappings.Dynamic = obj
		}
	}

	if d.HasChange("mappings_dynamic") {
		dynamic := d.Get("mappings_dynamic").(bool)
		if searchIndex.Definition.Mappings == nil {
			searchIndex.Definition.Mappings = &admin.SearchMappings{}
		}
		searchIndex.Definition.Mappings.Dynamic = &dynamic
	}

	if d.HasChange("mappings_fields") {
		mappingsFields, err := unmarshalSearchIndexMappingFields(d.Get("mappings_fields").(string))
		if err != nil {
			return err
		}
		if searchIndex.Definition.Mappings == nil {
			searchIndex.Definition.Mappings = &admin.SearchMappings{}
		}
		searchIndex.Definition.Mappings.Fields = &mappingsFields
	}

	if d.HasChange("fields") {
		fields, err := unmarshalSearchIndexFields(d.Get("fields").(string))
		if err != nil {
			return err
		}
		searchIndex.Definition.Fields = conversion.ToAnySlicePointer(&fields)
	}

	if d.HasChange("synonyms") {
		synonyms := expandSearchIndexSynonyms(d)
		searchIndex.Definition.Synonyms = &synonyms
	}

	if d.HasChange("type_sets") {
		typeSets, err := expandSearchIndexTypeSets(d)
		if err != nil {
			return err
		}
		if len(typeSets) > 0 {
			searchIndex.Definition.TypeSets = &typeSets
		} else {
			searchIndex.Definition.TypeSets = nil
		}
	}

	if d.HasChange("stored_source") {
		obj, err := UnmarshalStoredSource(d.Get("stored_source").(string))
		if err != nil {
			return err
		}
		searchIndex.Definition.StoredSource = obj
	}

	if _, _, err := connV2.AtlasSearchAPI.UpdateClusterSearchIndex(ctx, projectID, clusterName, indexID, searchIndex).Execute(); err != nil {
		return diag.Errorf("error updating search index (%s): %s", indexName, err)
	}

	if d.Get("wait_for_index_build_completion").(bool) {
		timeout := d.Timeout(schema.TimeoutUpdate)
		stateConf := &retry.StateChangeConf{
			Pending:    searchIndexPendingStates,
			Target:     []string{"READY", "STEADY"},
			Refresh:    resourceSearchIndexRefreshFunc(ctx, clusterName, projectID, indexID, connV2),
			Timeout:    timeout,
			MinTimeout: indexBuildDelayAndMinTimeout,
			Delay:      indexBuildDelayAndMinTimeout,
		}

		// Wait, catching any errors
		if _, err := stateConf.WaitForStateContext(ctx); err != nil {
			d.SetId(conversion.EncodeStateID(map[string]string{
				"project_id":   projectID,
				"cluster_name": clusterName,
				"index_id":     indexID,
			}))
			return diag.FromErr(fmt.Errorf("error updating index in cluster (%s). mongodbatlas_search_index resource was not deleted : %s", clusterName, err))
		}
	}

	return resourceRead(ctx, d, meta)
}

func resourceRead(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	ids := conversion.DecodeStateID(d.Id())
	projectID := ids["project_id"]
	clusterName := ids["cluster_name"]
	indexID := ids["index_id"]

	connV2 := meta.(*config.MongoDBClient).AtlasV2
	searchIndex, resp, err := connV2.AtlasSearchAPI.GetClusterSearchIndex(ctx, projectID, clusterName, indexID).Execute()
	if err != nil {
		// deleted in the backend case
		if validate.StatusNotFound(resp) && !d.IsNewResource() {
			d.SetId("")
			return nil
		}
		return diag.Errorf("error getting search index information: %s", err)
	}

	if err := d.Set("index_id", indexID); err != nil {
		return diag.Errorf("error setting `index_id` for search index (%s): %s", d.Id(), err)
	}

	if err := d.Set("type", searchIndex.Type); err != nil {
		return diag.Errorf("error setting `type` for search index (%s): %s", d.Id(), err)
	}

	if err := d.Set("analyzer", searchIndex.LatestDefinition.Analyzer); err != nil {
		return diag.Errorf("error setting `analyzer` for search index (%s): %s", d.Id(), err)
	}

	if analyzers := searchIndex.LatestDefinition.GetAnalyzers(); len(analyzers) > 0 {
		searchIndexMappingFields, err := marshalSearchIndex(analyzers)
		if err != nil {
			return diag.FromErr(err)
		}
		if err := d.Set("analyzers", searchIndexMappingFields); err != nil {
			return diag.Errorf("error setting `analyzers` for search index (%s): %s", d.Id(), err)
		}
	}

	if err := d.Set("collection_name", searchIndex.CollectionName); err != nil {
		return diag.Errorf("error setting `collectionName` for search index (%s): %s", d.Id(), err)
	}

	if err := d.Set("database", searchIndex.Database); err != nil {
		return diag.Errorf("error setting `database` for search index (%s): %s", d.Id(), err)
	}

	if err := d.Set("name", searchIndex.Name); err != nil {
		return diag.Errorf("error setting `name` for search index (%s): %s", d.Id(), err)
	}

	if diags := setStatusAttributes(d, searchIndex); diags != nil {
		return diags
	}

	if err := d.Set("search_analyzer", searchIndex.LatestDefinition.SearchAnalyzer); err != nil {
		return diag.Errorf("error setting `searchAnalyzer` for search index (%s): %s", d.Id(), err)
	}

	if err := d.Set("synonyms", flattenSearchIndexSynonyms(searchIndex.LatestDefinition.GetSynonyms())); err != nil {
		return diag.Errorf("error setting `synonyms` for search index (%s): %s", d.Id(), err)
	}

	if searchIndex.LatestDefinition.Mappings != nil {
		if diags := setMappingsAttributesFromDefinition(d, searchIndex.LatestDefinition.Mappings); diags != nil {
			return diags
		}
	}

	if fields := searchIndex.LatestDefinition.GetFields(); len(fields) > 0 {
		fieldsMarshaled, err := marshalSearchIndex(fields)
		if err != nil {
			return diag.FromErr(err)
		}
		if err := d.Set("fields", fieldsMarshaled); err != nil {
			return diag.Errorf("error setting `fields` for for search index (%s): %s", d.Id(), err)
		}
	}

	if typeSets := searchIndex.LatestDefinition.GetTypeSets(); len(typeSets) > 0 {
		var flattenedTypeSets []map[string]any
		for _, typeSet := range typeSets {
			entry := map[string]any{"name": typeSet.Name}
			if types := typeSet.GetTypes(); len(types) > 0 {
				j, err := marshalSearchIndex(types)
				if err != nil {
					return diag.FromErr(err)
				}
				entry["types"] = j
			}
			flattenedTypeSets = append(flattenedTypeSets, entry)
		}
		if err := d.Set("type_sets", flattenedTypeSets); err != nil {
			return diag.Errorf("error setting `type_sets` for for search index (%s): %s", d.Id(), err)
		}
	}

	storedSource := searchIndex.LatestDefinition.GetStoredSource()
	strStoredSource, errStoredSource := MarshalStoredSource(storedSource)
	if errStoredSource != nil {
		return diag.FromErr(errStoredSource)
	}
	if err := d.Set("stored_source", strStoredSource); err != nil {
		return diag.Errorf("error setting `stored_source` for search index (%s): %s", d.Id(), err)
	}

	if err := d.Set("num_partitions", searchIndex.LatestDefinition.NumPartitions); err != nil {
		return diag.Errorf("error setting `num_partitions` for search index (%s): %s", d.Id(), err)
	}

	sort, err := marshalSort(searchIndex.LatestDefinition.GetSort())
	if err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set("sort", sort); err != nil {
		return diag.Errorf("error setting `sort` for search index (%s): %s", d.Id(), err)
	}

	if err := d.Set("nested_root", searchIndex.LatestDefinition.NestedRoot); err != nil {
		return diag.Errorf("error setting `nested_root` for search index (%s): %s", d.Id(), err)
	}

	return nil
}

func resourceCreate(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	connV2 := meta.(*config.MongoDBClient).AtlasV2
	projectID := d.Get("project_id").(string)
	clusterName := d.Get("cluster_name").(string)
	indexType := d.Get("type").(string)
	searchIndexRequest := &admin.SearchIndexCreateRequest{
		Type:           conversion.StringPtr(indexType),
		CollectionName: d.Get("collection_name").(string),
		Database:       d.Get("database").(string),
		Name:           d.Get("name").(string),
		Definition: &admin.BaseSearchIndexCreateRequestDefinition{
			Analyzer:       conversion.StringPtr(d.Get("analyzer").(string)),
			SearchAnalyzer: conversion.StringPtr(d.Get("search_analyzer").(string)),
			NumPartitions:  conversion.IntPtr(d.Get("num_partitions").(int)),
		},
	}

	if indexType == vectorSearch {
		fields, err := unmarshalSearchIndexFields(d.Get("fields").(string))
		if err != nil {
			return err
		}
		searchIndexRequest.Definition.Fields = conversion.ToAnySlicePointer(&fields)
	} else {
		analyzers, err := UnmarshalSearchIndexAnalyzersFields(d.Get("analyzers").(string))
		if err != nil {
			return err
		}
		searchIndexRequest.Definition.Analyzers = &analyzers
		mappingsFields, err := unmarshalSearchIndexMappingFields(d.Get("mappings_fields").(string))
		if err != nil {
			return err
		}

		if v, ok := d.GetOk("mappings_dynamic_config"); ok && v.(string) != "" {
			obj, diags := unmarshalSearchIndexMappingFields(v.(string))
			if diags != nil {
				return diags
			}
			searchIndexRequest.Definition.Mappings = &admin.SearchMappings{
				Dynamic: obj,
				Fields:  &mappingsFields,
			}
		} else {
			dynamic := d.Get("mappings_dynamic").(bool)
			searchIndexRequest.Definition.Mappings = &admin.SearchMappings{
				Dynamic: &dynamic,
				Fields:  &mappingsFields,
			}
		}
		synonyms := expandSearchIndexSynonyms(d)
		searchIndexRequest.Definition.Synonyms = &synonyms

		typeSets, diags := expandSearchIndexTypeSets(d)
		if diags != nil {
			return diags
		}
		if len(typeSets) > 0 {
			searchIndexRequest.Definition.TypeSets = &typeSets
		}
	}

	// Sent for any index type so Atlas returns an error if the type doesn't support them.
	searchIndexRequest.Definition.NestedRoot = conversion.StringPtr(d.Get("nested_root").(string))
	sort, diags := UnmarshalSort(d.Get("sort").(string))
	if diags != nil {
		return diags
	}
	searchIndexRequest.Definition.Sort = sort

	objStoredSource, errStoredSource := UnmarshalStoredSource(d.Get("stored_source").(string))
	if errStoredSource != nil {
		return errStoredSource
	}
	searchIndexRequest.Definition.StoredSource = objStoredSource

	dbSearchIndexRes, _, err := connV2.AtlasSearchAPI.CreateClusterSearchIndex(ctx, projectID, clusterName, searchIndexRequest).Execute()
	if err != nil {
		return diag.Errorf("error creating index: %s", err)
	}
	indexID := conversion.SafeValue(dbSearchIndexRes.IndexID)
	if d.Get("wait_for_index_build_completion").(bool) {
		timeout := d.Timeout(schema.TimeoutCreate)
		stateConf := &retry.StateChangeConf{
			Pending:    searchIndexPendingStates,
			Target:     []string{"READY", "STEADY"},
			Refresh:    resourceSearchIndexRefreshFunc(ctx, clusterName, projectID, indexID, connV2),
			Timeout:    timeout,
			MinTimeout: indexBuildDelayAndMinTimeout,
			Delay:      indexBuildDelayAndMinTimeout,
		}

		// Wait, catching any errors
		_, err = stateConf.WaitForStateContext(ctx)
		if err != nil {
			d.SetId(conversion.EncodeStateID(map[string]string{
				"project_id":   projectID,
				"cluster_name": clusterName,
				"index_id":     indexID,
			}))
			resourceDelete(ctx, d, meta)
			d.SetId("")
			return diag.FromErr(fmt.Errorf("error creating index in cluster (%s): %s", clusterName, err))
		}
	}
	d.SetId(conversion.EncodeStateID(map[string]string{
		"project_id":   projectID,
		"cluster_name": clusterName,
		"index_id":     indexID,
	}))

	return resourceRead(ctx, d, meta)
}
