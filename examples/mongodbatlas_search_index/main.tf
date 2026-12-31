# Text search index with dynamic mappings.
resource "mongodbatlas_search_index" "search" {
  project_id       = var.project_id
  cluster_name     = var.cluster_name
  database         = var.database
  collection_name  = var.collection_name
  name             = "search-index"
  type             = "search"
  mappings_dynamic = true
}

# Vector search index with embeddings you generate and store yourself.
resource "mongodbatlas_search_index" "vector" {
  project_id      = var.project_id
  cluster_name    = var.cluster_name
  database        = var.database
  collection_name = var.collection_name
  name            = "vector-index"
  type            = "vectorSearch"
  fields          = <<-EOF
[{
  "type": "vector",
  "path": "plot_embedding",
  "numDimensions": 1536,
  "similarity": "euclidean"
}]
EOF
}

# Vector search index with Automated Embedding: Atlas generates the embeddings
# from a text field using the specified Voyage model.
resource "mongodbatlas_search_index" "auto_embed" {
  project_id      = var.project_id
  cluster_name    = var.cluster_name
  database        = var.database
  collection_name = var.collection_name
  name            = "auto-embed-index"
  type            = "vectorSearch"
  fields          = <<-EOF
[{
  "type": "autoEmbed",
  "path": "plot",
  "model": "voyage-4-lite",
  "modality": "text"
},
{
  "type": "filter",
  "path": "genres"
}]
EOF
}

# Text search index with an Automated Embedding field: Atlas generates the
# embeddings from the source field's text using the specified Voyage model.
# The mapping key is the source field path.
resource "mongodbatlas_search_index" "auto_embed_search" {
  project_id       = var.project_id
  cluster_name     = var.cluster_name
  database         = var.database
  collection_name  = var.collection_name
  name             = "auto-embed-search-index"
  type             = "search"
  mappings_dynamic = false
  mappings_fields  = <<-EOF
{
  "plot": {
    "type": "autoEmbed",
    "model": "voyage-4-lite",
    "modality": "text"
  }
}
EOF
}

# Text search index sorted by one or more fields, to improve the performance of
# the queries that sort by those fields. The order of the fields in sort matters.
resource "mongodbatlas_search_index" "sorted" {
  project_id       = var.project_id
  cluster_name     = var.cluster_name
  database         = var.database
  collection_name  = var.collection_name
  name             = "sorted-index"
  type             = "search"
  mappings_dynamic = false
  mappings_fields  = <<-EOF
{
  "year": { "type": "number" },
  "released": { "type": "date" }
}
EOF
  sort             = <<-EOF
{
  "year": -1,
  "released": { "order": -1, "noData": "highest" }
}
EOF
}

# Vector search index with embeddings nested in an array of documents.
resource "mongodbatlas_search_index" "nested_vector" {
  project_id      = var.project_id
  cluster_name    = var.cluster_name
  database        = var.database
  collection_name = var.collection_name
  name            = "nested-vector-index"
  type            = "vectorSearch"
  nested_root     = "reviews"
  fields          = <<-EOF
[{
  "type": "vector",
  "path": "reviews.comments_embedding",
  "numDimensions": 1536,
  "similarity": "euclidean"
}]
EOF
}

output "search_index_id" {
  value = mongodbatlas_search_index.search.index_id
}

output "vector_index_id" {
  value = mongodbatlas_search_index.vector.index_id
}

output "auto_embed_index_id" {
  value = mongodbatlas_search_index.auto_embed.index_id
}

output "auto_embed_search_index_id" {
  value = mongodbatlas_search_index.auto_embed_search.index_id
}

output "sorted_index_id" {
  value = mongodbatlas_search_index.sorted.index_id
}

output "nested_vector_index_id" {
  value = mongodbatlas_search_index.nested_vector.index_id
}
