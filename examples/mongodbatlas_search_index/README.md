# MongoDB Atlas Provider - Search Indexes on a Cluster

This example shows how to create different `mongodbatlas_search_index` types on a MongoDB Atlas cluster, six indexes on the same collection:

- A text `search` index with dynamic mappings.
- A `vector` index, for embeddings you generate and store yourself.
- An `autoEmbed` (Automated Embedding) vector index, where Atlas generates the embeddings from a text field using a Voyage model.
- A `search` index with an `autoEmbed` field, where Atlas generates embeddings from a text field for use in `$search` queries.
- A sorted `search` index, for queries that sort by the same fields. See [Sorted Index](https://www.mongodb.com/docs/search/indexes/sort/).
- A `vector` index with `nested_root`, for embeddings nested in an array of documents.

Variables required to be set:

- `atlas_client_id`: MongoDB Atlas Service Account Client ID.
- `atlas_client_secret`: MongoDB Atlas Service Account Client Secret.
- `project_id`: MongoDB Atlas project ID that holds the cluster.
- `cluster_name`: MongoDB Atlas cluster with the collection to index.
- `database`: Database that holds the collection to index.
- `collection_name`: Collection to index.

Adjust the field paths in `main.tf` to match your collection.

For the Automated Embedding (`autoEmbed`) index, see [Automated Embedding](https://www.mongodb.com/docs/vector-search/crud-embeddings/automated-embedding/) for supported models and requirements. For additional information on search index field types, see [Vector Search Types](https://www.mongodb.com/docs/atlas/atlas-vector-search/vector-search-type/).
