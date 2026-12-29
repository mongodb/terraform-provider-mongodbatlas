package searchindex

import (
	"context"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/common/conversion"
	"github.com/mongodb/terraform-provider-mongodbatlas/internal/config"
)

func DataSource() *schema.Resource {
	return &schema.Resource{
		ReadContext: dataSourceMongoDBAtlasSearchIndexRead,
		Schema:      returnSearchIndexDSSchema(),
	}
}

func returnSearchIndexDSSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"project_id": {
			Type:     schema.TypeString,
			Required: true,
		},
		"cluster_name": {
			Type:     schema.TypeString,
			Required: true,
		},
		"index_id": {
			Type:     schema.TypeString,
			Required: true,
		},
		"analyzer": {
			Type:     schema.TypeString,
			Computed: true,
		},
		"analyzers": {
			Type:     schema.TypeString,
			Computed: true,
		},
		"collection_name": {
			Type:     schema.TypeString,
			Computed: true,
		},
		"database": {
			Type:     schema.TypeString,
			Computed: true,
		},
		"name": {
			Type:     schema.TypeString,
			Computed: true,
		},
		"search_analyzer": {
			Type:     schema.TypeString,
			Computed: true,
		},
		"mappings_dynamic": {
			Type:     schema.TypeBool,
			Computed: true,
		},
		"mappings_dynamic_config": {
			Type:     schema.TypeString,
			Computed: true,
		},
		"mappings_fields": {
			Type:     schema.TypeString,
			Computed: true,
		},
		"synonyms": {
			Type:     schema.TypeSet,
			Computed: true,
			Elem: &schema.Resource{
				Schema: map[string]*schema.Schema{
					"analyzer": {
						Type:     schema.TypeString,
						Computed: true,
					},
					"name": {
						Type:     schema.TypeString,
						Computed: true,
					},
					"source_collection": {
						Type:     schema.TypeString,
						Computed: true,
					},
				},
			},
		},
		"status": {
			Type:     schema.TypeString,
			Computed: true,
		},
		"type": {
			Type:     schema.TypeString,
			Computed: true,
		},
		"fields": {
			Type:     schema.TypeString,
			Computed: true,
		},
		"stored_source": {
			Type:     schema.TypeString,
			Computed: true,
		},
		"type_sets": {
			Type:     schema.TypeSet,
			Computed: true,
			Elem: &schema.Resource{
				Schema: map[string]*schema.Schema{
					"name": {
						Type:     schema.TypeString,
						Computed: true,
					},
					"types": {
						Type:     schema.TypeString,
						Computed: true,
					},
				},
			},
		},
		"num_partitions": {
			Type:     schema.TypeInt,
			Computed: true,
		},
		"sort": {
			Type:     schema.TypeString,
			Computed: true,
		},
		"nested_root": {
			Type:     schema.TypeString,
			Computed: true,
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

func dataSourceMongoDBAtlasSearchIndexRead(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	projectID, projectIDOk := d.GetOk("project_id")
	clusterName, clusterNameOK := d.GetOk("cluster_name")
	indexID, indexIDOk := d.GetOk("index_id")

	if !projectIDOk || !clusterNameOK || !indexIDOk {
		return diag.Errorf("project_id, cluster_name and index_id must be configured")
	}

	connV2 := meta.(*config.MongoDBClient).AtlasV2
	searchIndex, _, err := connV2.AtlasSearchAPI.GetClusterSearchIndex(ctx, projectID.(string), clusterName.(string), indexID.(string)).Execute()
	if err != nil {
		return diag.Errorf("error getting search index information: %s", err)
	}

	if err := d.Set("type", searchIndex.Type); err != nil {
		return diag.Errorf("error setting `type` for search index (%s): %s", d.Id(), err)
	}

	if err := d.Set("index_id", indexID); err != nil {
		return diag.Errorf("error setting `index_id` for search index (%s): %s", d.Id(), err)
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
			return diag.Errorf("error setting `analyzer` for search index (%s): %s", d.Id(), err)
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
		var flattened []map[string]any
		for _, t := range typeSets {
			entry := map[string]any{"name": t.Name}
			if types := t.GetTypes(); len(types) > 0 {
				j, err := marshalSearchIndex(types)
				if err != nil {
					return diag.FromErr(err)
				}
				entry["types"] = j
			}
			flattened = append(flattened, entry)
		}
		if err := d.Set("type_sets", flattened); err != nil {
			return diag.Errorf("error setting `type_sets` for search index (%s): %s", d.Id(), err)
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

	d.SetId(conversion.EncodeStateID(map[string]string{
		"project_id":   projectID.(string),
		"cluster_name": clusterName.(string),
		"index_id":     indexID.(string),
	}))

	return nil
}
