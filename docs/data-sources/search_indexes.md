---
subcategory: "Atlas Search"
---

# Data Source: mongodbatlas_search_indexes

`mongodbatlas_search_indexes` describes all search indexes. This represents search indexes that have been created.


## Example Usage

```terraform
data "mongodbatlas_search_indexes" "test" {
  project_id = "<PROJECT_ID>"
  cluster_name = "<CLUSTER_NAME>"
  database ="<DATABASE_NAME>"
  collection_name = "<COLLECTION_NAME>"
}
```

## Argument Reference

* `project_id` - (Required) Unique identifier for the [project](https://www.mongodb.com/docs/atlas/organizations-projects/#std-label-projects) that contains the specified cluster, also known as `groupId` in the official documentation.
* `cluster_name` - (Required) Name of the cluster containing the collection with one or more Atlas Search indexes.
* `database` - (Required) Name of the database containing the collection with one or more Atlas Search indexes.
* `collection_name` - (Required) Name of the collection with one or more Atlas Search indexes.

## Attributes Reference
* `total_count` - Represents the total of the search indexes
* `results` - A list where each represents a search index.

### Results

* `index_id` - The unique identifier of the Atlas Search index.
* `name` - Name of the index.
* `type` - Type of the index. Can be `search` or `vectorSearch`.
* `status` - Current status of the index.
* `analyzer` - [Analyzer](https://www.mongodb.com/docs/atlas/reference/atlas-search/analyzers/#std-label-analyzers-ref) to use when creating the index.
* `analyzers` - [Custom analyzers](https://www.mongodb.com/docs/atlas/reference/atlas-search/analyzers/custom/#std-label-custom-analyzers) to use in this index (this is an array of objects).
* `collection_name` - (Required) Name of the collection the index is on.
* `database` - (Required) Name of the database the collection is in.
* `mappings_dynamic` - Flag indicating whether the index uses dynamic or static mappings. Mutually exclusive with `mappings_dynamic_config`.
* `mappings_dynamic_config` - JSON object for `mappings.dynamic` when Atlas returns an object (Please see the documentation for [dynamic and static mappings](https://www.mongodb.com/docs/atlas/atlas-search/index-definitions/#field-mapping-examples)). Mutually exclusive with `mappings_dynamic`.
* `mappings_fields` - Object containing one or more field specifications.
* `search_analyzer` - [Analyzer](https://www.mongodb.com/docs/atlas/reference/atlas-search/analyzers/#std-label-analyzers-ref) to use when searching the index.
* `synonyms` - 	Synonyms mapping definition to use in this index.
* `synonyms.#.name` - Name of the [synonym mapping definition](https://www.mongodb.com/docs/atlas/reference/atlas-search/synonyms/#std-label-synonyms-ref).
* `synonyms.#.source_collection` - Name of the source MongoDB collection for the synonyms.
* `synonyms.#.analyzer` - Name of the [analyzer](https://www.mongodb.com/docs/atlas/reference/atlas-search/analyzers/#std-label-analyzers-ref) to use with this synonym mapping.
* `fields` - JSON string containing the index field definitions for vector search indexes.
* `stored_source` - String that can be "true" (store all fields), "false" (default, don't store any field), or a JSON string that contains the list of fields to store (include) or not store (exclude) on Atlas Search. To learn more, see [Stored Source Fields](https://www.mongodb.com/docs/atlas/atlas-search/stored-source-definition/).
* `type_sets` - Set of type set definitions (when present). Each item includes:
  * `name` - Type set name.
  * `types` - JSON array string describing the types for the set.
* `num_partitions` - Number of index partitions.
* `sort` - JSON string with the fields used to pre-sort a `search` index. The fields are returned in alphabetical order, which can be different from the order used by the index.
* `nested_root` - Path to the array of documents that contains the vector fields of a `vectorSearch` index.
* `queryable` - Flag that indicates whether the index is queryable on the nodes currently receiving query traffic.
* `latest_definition_version` - Version of the latest index definition. It is a list with one element:
  * `version` - Version number associated with this index definition when it was created.
  * `created_at` - Time when this index definition was created, in RFC 3339 format.
* `synonym_mapping_status` - Status of the synonym mappings of the index. Empty if the index doesn't have synonyms defined.
* `status_detail` - Status of the index on each search host. Each item includes:
  * `hostname` - Hostname that corresponds to the status detail.
  * `queryable` - Flag that indicates whether the index is queryable on the host.
  * `status` - Status of the index on the host.
  * `main_index` - Status of the active index on the host. It is a list with one element, or empty if there is none:
    * `definition` - Index definition. It is a list with one element:
      * `num_partitions` - Number of index partitions.
      * `stored_source` - Stored source of the index definition, in the same format as the top-level `stored_source`.
    * `definition_version` - Version of the index definition, in the same format as `latest_definition_version`.
    * `message` - Message that describes an error, if any.
    * `queryable` - Flag that indicates whether this index is queryable on the host.
    * `status` - Status of this index on the host.
  * `staged_index` - Status of the index building in the background on the host, in the same format as `main_index`. Empty if there is none.

For more information see: [MongoDB Atlas API Reference.](https://www.mongodb.com/docs/atlas/atlas-search/) - [and MongoDB Atlas API - Search](https://www.mongodb.com/docs/atlas/reference/api/atlas-search/) Documentation for more information.
